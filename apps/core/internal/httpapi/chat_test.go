package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fala/core/internal/airuntime"
	"fala/core/internal/prompt"
)

func TestPhase3EndpointsRequireAuthAndSameOrigin(t *testing.T) {
	h := newTestHarness(t, false, "")
	uid := "00000000-0000-4000-8000-000000000001"

	unauthRoutes := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/v1/providers/" + uid + "/test", ""},
		{http.MethodGet, "/api/v1/conversations", ""},
		{http.MethodPost, "/api/v1/conversations", `{"title":"Hi"}`},
		{http.MethodPatch, "/api/v1/conversations/" + uid, `{"title":"Updated"}`},
		{http.MethodDelete, "/api/v1/conversations/" + uid, ""},
		{http.MethodGet, "/api/v1/conversations/" + uid + "/messages", ""},
		{http.MethodPost, "/api/v1/conversations/" + uid + "/messages", `{"content":"hello"}`},
	}

	for _, tc := range unauthRoutes {
		rec := h.do(tc.method, tc.path, tc.body, nil, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("unauthenticated %s %s: expected 401, got %d", tc.method, tc.path, rec.Code)
		}
	}

	cookie := h.unlock(t)
	crossOriginHeaders := map[string]string{"Origin": "https://evil.example"}
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/v1/providers/" + uid + "/test", ""},
		{http.MethodPost, "/api/v1/conversations", `{"title":"Hi"}`},
		{http.MethodPatch, "/api/v1/conversations/" + uid, `{"title":"New"}`},
		{http.MethodDelete, "/api/v1/conversations/" + uid, ""},
		{http.MethodPost, "/api/v1/conversations/" + uid + "/messages", `{"content":"hi"}`},
	} {
		rec := h.do(tc.method, tc.path, tc.body, cookie, crossOriginHeaders)
		if rec.Code != http.StatusForbidden {
			t.Errorf("cross-origin %s %s: expected 403, got %d", tc.method, tc.path, rec.Code)
		}
	}
}

func TestProviderTestEndpointDecryptsTransientlyAndAuditsWithoutSecret(t *testing.T) {
	h := newTestHarness(t, false, "")
	cookie := h.unlock(t)

	rawKey := "sk-live-provider-test-secret-4242"
	createRec := h.do(http.MethodPost, "/api/v1/providers", fmt.Sprintf(`{
		"name": "Test Target",
		"adapter_type": "gemini_native",
		"base_url": "https://generativelanguage.googleapis.com",
		"api_key": %q,
		"default_model": "gemini-2.5-flash",
		"is_enabled": true,
		"is_default": true
	}`, rawKey), cookie, nil)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create provider: expected 201, got %d (%s)", createRec.Code, createRec.Body.String())
	}
	var prov ProviderResponse
	_ = json.Unmarshal(createRec.Body.Bytes(), &prov)

	// 1. Successful probe
	testRec := h.do(http.MethodPost, "/api/v1/providers/"+prov.ID+"/test", "", cookie, nil)
	if testRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on provider test, got %d (%s)", testRec.Code, testRec.Body.String())
	}
	var probeResp airuntime.ProviderTestResponse
	if err := json.Unmarshal(testRec.Body.Bytes(), &probeResp); err != nil {
		t.Fatalf("decode probe response: %v", err)
	}
	if !probeResp.OK || probeResp.LatencyMS != 25 || probeResp.Error != nil {
		t.Fatalf("unexpected probe response: %+v", probeResp)
	}
	if h.ai.lastTestReq == nil || h.ai.lastTestReq.APIKey != rawKey || h.ai.lastTestReq.AdapterType != "gemini_native" {
		t.Fatalf("expected decrypted key and adapter forwarded to AI runtime, got %+v", h.ai.lastTestReq)
	}

	// 2. Circuit breaker open -> 503
	h.ai.testFn = func(_ context.Context, _ airuntime.ProviderTestRequest) (airuntime.ProviderTestResponse, error) {
		return airuntime.ProviderTestResponse{}, airuntime.ErrCircuitOpen
	}
	cbRec := h.do(http.MethodPost, "/api/v1/providers/"+prov.ID+"/test", "", cookie, nil)
	if cbRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when circuit open, got %d", cbRec.Code)
	}

	// 3. Timeout -> 504
	h.ai.testFn = func(_ context.Context, _ airuntime.ProviderTestRequest) (airuntime.ProviderTestResponse, error) {
		return airuntime.ProviderTestResponse{}, airuntime.ErrTimeout
	}
	toRec := h.do(http.MethodPost, "/api/v1/providers/"+prov.ID+"/test", "", cookie, nil)
	if toRec.Code != http.StatusGatewayTimeout {
		t.Fatalf("expected 504 on timeout, got %d", toRec.Code)
	}

	// Verify audit logs recorded provider.tested and NEVER leaked rawKey
	auditRec := h.do(http.MethodGet, "/api/v1/audit-logs?event_type=provider.tested", "", cookie, nil)
	if auditRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on audit logs, got %d", auditRec.Code)
	}
	if strings.Contains(auditRec.Body.String(), rawKey) || strings.Contains(h.logBuf.String(), rawKey) {
		t.Fatal("raw API key leaked into audit logs or server logs during provider test")
	}
	var auditResp AuditLogsResponse
	_ = json.Unmarshal(auditRec.Body.Bytes(), &auditResp)
	if auditResp.Total != 3 {
		t.Fatalf("expected 3 provider.tested audit logs, got %d", auditResp.Total)
	}
}

func TestConversationCRUDAndChatOverrideContextWindowAndErrors(t *testing.T) {
	specPath := filepath.Join(t.TempDir(), "OWNER_PERSONALITY.md")
	specText := "# Owner Custom Personality Spec\nUse owner-defined conventions."
	if err := os.WriteFile(specPath, []byte(specText), 0o600); err != nil {
		t.Fatalf("write spec: %v", err)
	}

	h := newTestHarness(t, false, specPath)
	cookie := h.unlock(t)

	// Create 3 providers: default enabled (P1), secondary enabled (P2), disabled (P3)
	createProv := func(name, adapter, key, model string, enabled, isDefault bool) ProviderResponse {
		rec := h.do(http.MethodPost, "/api/v1/providers", fmt.Sprintf(`{
			"name": %q,
			"adapter_type": %q,
			"base_url": "https://api.example.com/v1",
			"api_key": %q,
			"default_model": %q,
			"is_enabled": %t,
			"is_default": %t
		}`, name, adapter, key, model, enabled, isDefault), cookie, nil)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create provider %s failed: %d %s", name, rec.Code, rec.Body.String())
		}
		var out ProviderResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}

	pDefault := createProv("Default OpenAI", "openai_compatible", "sk-default-key-1111", "gpt-default", true, true)
	pConv := createProv("Conv Gemini", "gemini_native", "AIzaConvKey2222", "gemini-default", true, false)
	pDisabled := createProv("Disabled Prov", "openai_compatible", "sk-disabled-key-3333", "gpt-off", false, false)

	// Create conversation without overrides -> uses default provider
	convRec := h.do(http.MethodPost, "/api/v1/conversations", `{"title":"Daily Notes"}`, cookie, nil)
	if convRec.Code != http.StatusCreated {
		t.Fatalf("create conversation: expected 201, got %d (%s)", convRec.Code, convRec.Body.String())
	}
	var conv ConversationResponse
	_ = json.Unmarshal(convRec.Body.Bytes(), &conv)

	// Send turn 1 -> resolves default provider + default model + loaded Owner personality
	msg1Rec := h.do(http.MethodPost, "/api/v1/conversations/"+conv.ID+"/messages", `{"content":"First message"}`, cookie, nil)
	if msg1Rec.Code != http.StatusCreated {
		t.Fatalf("send turn 1: expected 201, got %d (%s)", msg1Rec.Code, msg1Rec.Body.String())
	}
	var msg1 SendMessageResponse
	_ = json.Unmarshal(msg1Rec.Body.Bytes(), &msg1)
	if msg1.OwnerMessage.Role != "user" || msg1.OwnerMessage.Content != "First message" {
		t.Fatalf("unexpected owner message: %+v", msg1.OwnerMessage)
	}
	if msg1.AssistantMessage.Role != "assistant" || *msg1.AssistantMessage.ProviderID != pDefault.ID || *msg1.AssistantMessage.ModelUsed != "gpt-default" {
		t.Fatalf("expected default provider/model on turn 1, got %+v", msg1.AssistantMessage)
	}
	if !strings.HasPrefix(h.ai.lastChatReq.SystemPrompt, prompt.LockedCoreGuardrailsBlock) ||
		!strings.Contains(h.ai.lastChatReq.SystemPrompt, specText) {
		t.Fatalf("expected locked core guardrails followed by loaded owner spec as system prompt, got %q", h.ai.lastChatReq.SystemPrompt)
	}
	if !h.ai.lastChatReq.ExtractMemoryCandidates {
		t.Fatal("expected extract_memory_candidates=true in TASK-004")
	}

	// Update conversation with override_provider_id = pConv and override_model = "gemini-conv-custom"
	patchConv := h.do(http.MethodPatch, "/api/v1/conversations/"+conv.ID, fmt.Sprintf(`{
		"override_provider_id": %q,
		"override_model": "gemini-conv-custom"
	}`, pConv.ID), cookie, nil)
	if patchConv.Code != http.StatusOK {
		t.Fatalf("patch conversation: expected 200, got %d (%s)", patchConv.Code, patchConv.Body.String())
	}

	// Send turn 2 without request overrides -> resolves conversation override
	msg2Rec := h.do(http.MethodPost, "/api/v1/conversations/"+conv.ID+"/messages", `{"content":"Second message"}`, cookie, nil)
	if msg2Rec.Code != http.StatusCreated {
		t.Fatalf("send turn 2: expected 201, got %d (%s)", msg2Rec.Code, msg2Rec.Body.String())
	}
	var msg2 SendMessageResponse
	_ = json.Unmarshal(msg2Rec.Body.Bytes(), &msg2)
	if *msg2.AssistantMessage.ProviderID != pConv.ID || *msg2.AssistantMessage.ModelUsed != "gemini-conv-custom" {
		t.Fatalf("expected conversation override provider/model, got prov=%v model=%v", msg2.AssistantMessage.ProviderID, msg2.AssistantMessage.ModelUsed)
	}

	// Set context_window_messages = 2 and send turn 3 with explicit request override -> request wins AND context truncated to 2
	_ = h.do(http.MethodPatch, "/api/v1/settings", `{"context_window_messages":2}`, cookie, nil)
	msg3Rec := h.do(http.MethodPost, "/api/v1/conversations/"+conv.ID+"/messages", fmt.Sprintf(`{
		"content": "Third message",
		"provider_id": %q,
		"model": "gpt-request-override"
	}`, pDefault.ID), cookie, nil)
	if msg3Rec.Code != http.StatusCreated {
		t.Fatalf("send turn 3: expected 201, got %d (%s)", msg3Rec.Code, msg3Rec.Body.String())
	}
	var msg3 SendMessageResponse
	_ = json.Unmarshal(msg3Rec.Body.Bytes(), &msg3)
	if *msg3.AssistantMessage.ProviderID != pDefault.ID || *msg3.AssistantMessage.ModelUsed != "gpt-request-override" {
		t.Fatalf("expected request override to win, got %+v", msg3.AssistantMessage)
	}
	if len(h.ai.lastChatReq.Messages) != 2 {
		t.Fatalf("expected context_window_messages=2 truncation, got %d messages: %+v", len(h.ai.lastChatReq.Messages), h.ai.lastChatReq.Messages)
	}
	if h.ai.lastChatReq.Messages[0].Role != "assistant" || h.ai.lastChatReq.Messages[1].Role != "owner" || h.ai.lastChatReq.Messages[1].Content != "Third message" {
		t.Fatalf("unexpected truncated chronological context: %+v", h.ai.lastChatReq.Messages)
	}

	// Requesting a disabled provider fails with 422 BEFORE saving owner message
	disabledRec := h.do(http.MethodPost, "/api/v1/conversations/"+conv.ID+"/messages", fmt.Sprintf(`{
		"content": "Should fail disabled",
		"provider_id": %q
	}`, pDisabled.ID), cookie, nil)
	if disabledRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for disabled provider, got %d", disabledRec.Code)
	}

	// Upstream failure (502) and timeout (504) MUST preserve the saved Owner message and never leak API key
	h.ai.chatFn = func(_ context.Context, _ airuntime.ChatCompleteRequest) (airuntime.ChatCompleteResponse, error) {
		return airuntime.ChatCompleteResponse{}, fmt.Errorf("%w: bad upstream", airuntime.ErrUpstream)
	}
	failRec := h.do(http.MethodPost, "/api/v1/conversations/"+conv.ID+"/messages", `{"content":"Saved despite 502"}`, cookie, nil)
	if failRec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 on upstream failure, got %d", failRec.Code)
	}
	if strings.Contains(failRec.Body.String(), "AIzaConvKey2222") {
		t.Fatal("provider API key leaked in 502 response")
	}

	h.ai.chatFn = func(_ context.Context, _ airuntime.ChatCompleteRequest) (airuntime.ChatCompleteResponse, error) {
		return airuntime.ChatCompleteResponse{}, airuntime.ErrTimeout
	}
	timeoutRec := h.do(http.MethodPost, "/api/v1/conversations/"+conv.ID+"/messages", `{"content":"Saved despite 504"}`, cookie, nil)
	if timeoutRec.Code != http.StatusGatewayTimeout {
		t.Fatalf("expected 504 on timeout, got %d", timeoutRec.Code)
	}

	// Verify GET /conversations/{id}/messages contains all 6 prior + 2 saved owner messages = 8 total
	listMsgs := h.do(http.MethodGet, "/api/v1/conversations/"+conv.ID+"/messages?limit=50", "", cookie, nil)
	if listMsgs.Code != http.StatusOK {
		t.Fatalf("list messages: expected 200, got %d", listMsgs.Code)
	}
	var msgsResp MessagesListResponse
	_ = json.Unmarshal(listMsgs.Body.Bytes(), &msgsResp)
	if msgsResp.Total != 8 || msgsResp.Items[6].Content != "Saved despite 502" || msgsResp.Items[7].Content != "Saved despite 504" {
		t.Fatalf("expected 8 persisted messages including owner messages from failed completions, got total=%d", msgsResp.Total)
	}

	// Archive conversation, verify filtering active vs archived, clear overrides with null, then delete
	archRec := h.do(http.MethodPatch, "/api/v1/conversations/"+conv.ID, `{"archived":true,"override_provider_id":null,"override_model":null}`, cookie, nil)
	if archRec.Code != http.StatusOK {
		t.Fatalf("archive conversation: expected 200, got %d (%s)", archRec.Code, archRec.Body.String())
	}
	var archivedConv ConversationResponse
	_ = json.Unmarshal(archRec.Body.Bytes(), &archivedConv)
	if archivedConv.ArchivedAt == nil || archivedConv.OverrideProviderID != nil || archivedConv.OverrideModel != nil {
		t.Fatalf("expected archived conversation with cleared overrides, got %+v", archivedConv)
	}

	activeList := h.do(http.MethodGet, "/api/v1/conversations?archived=false", "", cookie, nil)
	var activeResp ConversationsListResponse
	_ = json.Unmarshal(activeList.Body.Bytes(), &activeResp)
	if activeResp.Total != 0 {
		t.Fatalf("expected 0 active conversations, got %d", activeResp.Total)
	}

	archivedList := h.do(http.MethodGet, "/api/v1/conversations?archived=true", "", cookie, nil)
	var archListResp ConversationsListResponse
	_ = json.Unmarshal(archivedList.Body.Bytes(), &archListResp)
	if archListResp.Total != 1 {
		t.Fatalf("expected 1 archived conversation, got %d", archListResp.Total)
	}

	delRec := h.do(http.MethodDelete, "/api/v1/conversations/"+conv.ID, "", cookie, nil)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("delete conversation: expected 204, got %d", delRec.Code)
	}

	// Audit log contains conversation.deleted
	auditRec := h.do(http.MethodGet, "/api/v1/audit-logs?event_type=conversation.deleted", "", cookie, nil)
	var delAudit AuditLogsResponse
	_ = json.Unmarshal(auditRec.Body.Bytes(), &delAudit)
	if delAudit.Total != 1 {
		t.Fatalf("expected 1 conversation.deleted audit entry, got %d", delAudit.Total)
	}
}

func TestChatNeutralPromptWhenPersonalityUnconfiguredAndNoDefaultProvider(t *testing.T) {
	h := newTestHarness(t, false, "")
	cookie := h.unlock(t)

	convRec := h.do(http.MethodPost, "/api/v1/conversations", `{"title":"No Provider Yet"}`, cookie, nil)
	var conv ConversationResponse
	_ = json.Unmarshal(convRec.Body.Bytes(), &conv)

	// No default provider -> 422
	noProvRec := h.do(http.MethodPost, "/api/v1/conversations/"+conv.ID+"/messages", `{"content":"Hello"}`, cookie, nil)
	if noProvRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 when no default provider configured, got %d", noProvRec.Code)
	}

	// Add default provider -> sends NeutralSystemPrompt (no invented Fala traits)
	_ = h.do(http.MethodPost, "/api/v1/providers", `{
		"name": "Primary",
		"adapter_type": "openai_compatible",
		"base_url": "https://api.example.com/v1",
		"api_key": "sk-neutral-test-key-1234",
		"default_model": "gpt-4o-mini",
		"is_default": true
	}`, cookie, nil)

	okRec := h.do(http.MethodPost, "/api/v1/conversations/"+conv.ID+"/messages", `{"content":"Hello"}`, cookie, nil)
	if okRec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d (%s)", okRec.Code, okRec.Body.String())
	}
	if !strings.HasPrefix(h.ai.lastChatReq.SystemPrompt, prompt.LockedCoreGuardrailsBlock) ||
		!strings.Contains(h.ai.lastChatReq.SystemPrompt, prompt.NeutralSystemPrompt) {
		t.Fatalf("expected locked core guardrails followed by NeutralSystemPrompt when personality unconfigured, got %q", h.ai.lastChatReq.SystemPrompt)
	}
}
