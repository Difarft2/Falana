package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"fala/core/internal/airuntime"
)

func TestMemoriesRequireAuthAndSameOriginGuard(t *testing.T) {
	h := newTestHarness(t, false, "")
	cookie := h.unlock(t)

	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/memories", ""},
		{http.MethodPost, "/api/v1/memories", `{"category":"profile","content":"Owner test"}`},
		{http.MethodPatch, "/api/v1/memories/00000000-0000-4000-8000-000000000001", `{"content":"Edit"}`},
		{http.MethodDelete, "/api/v1/memories/00000000-0000-4000-8000-000000000001", ""},
		{http.MethodPost, "/api/v1/memories/00000000-0000-4000-8000-000000000001/approve", `{}`},
		{http.MethodPost, "/api/v1/memories/00000000-0000-4000-8000-000000000001/reject", ""},
	} {
		rec := h.do(tc.method, tc.path, tc.body, nil, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without cookie: expected 401, got %d", tc.method, tc.path, rec.Code)
		}
	}

	crossOrigin := h.do(http.MethodPost, "/api/v1/memories", `{"category":"profile","content":"Evil"}`, cookie, map[string]string{
		"Origin": "https://evil.example",
	})
	if crossOrigin.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin memory create, got %d", crossOrigin.Code)
	}
}

func TestMemoryCRUDApproveRejectSupersedeAndPrivacySafeAudit(t *testing.T) {
	h := newTestHarness(t, false, "")
	cookie := h.unlock(t)

	// 1. Create manual owner_explicit active verified memory
	createRec := h.do(http.MethodPost, "/api/v1/memories", `{
		"category": "preference",
		"content": "Owner menyukai kopi hitam tanpa gula."
	}`, cookie, nil)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating memory, got %d (%s)", createRec.Code, createRec.Body.String())
	}
	var m1 MemoryResponse
	_ = json.Unmarshal(createRec.Body.Bytes(), &m1)
	if m1.Source != "owner_explicit" || m1.Status != "active" || !m1.Verified || m1.Confidence != 1.0 {
		t.Fatalf("unexpected manual memory fields: %+v", m1)
	}

	// 2. Edit in-place
	editRec := h.do(http.MethodPatch, "/api/v1/memories/"+m1.ID, `{
		"content": "Owner menyukai kopi hitam V60 tanpa gula."
	}`, cookie, nil)
	if editRec.Code != http.StatusOK {
		t.Fatalf("expected 200 editing memory, got %d (%s)", editRec.Code, editRec.Body.String())
	}
	var m1Edited MemoryResponse
	_ = json.Unmarshal(editRec.Body.Bytes(), &m1Edited)
	if m1Edited.Content != "Owner menyukai kopi hitam V60 tanpa gula." {
		t.Fatalf("expected updated content, got %q", m1Edited.Content)
	}

	// 3. Supersede creates new active row and marks old row superseded with superseded_by
	superRec := h.do(http.MethodPatch, "/api/v1/memories/"+m1.ID, `{
		"category": "preference",
		"content": "Owner sekarang lebih suka teh hijau tawar.",
		"supersede": true
	}`, cookie, nil)
	if superRec.Code != http.StatusOK {
		t.Fatalf("expected 200 superseding memory, got %d (%s)", superRec.Code, superRec.Body.String())
	}
	var m2 MemoryResponse
	_ = json.Unmarshal(superRec.Body.Bytes(), &m2)
	if m2.ID == m1.ID || m2.Status != "active" || !m2.Verified {
		t.Fatalf("expected new active replacement row, got %+v", m2)
	}

	oldStored, err := h.store.GetMemoryByID(context.Background(), m1.ID)
	if err != nil {
		t.Fatalf("load superseded memory: %v", err)
	}
	if oldStored.Status != "superseded" || oldStored.SupersededBy == nil || *oldStored.SupersededBy != m2.ID {
		t.Fatalf("expected old memory superseded_by=%s, got status=%s superseded_by=%v", m2.ID, oldStored.Status, oldStored.SupersededBy)
	}

	// Superseding an already superseded row -> 409 Conflict
	superAgain := h.do(http.MethodPatch, "/api/v1/memories/"+m1.ID, `{
		"content": "Double supersede",
		"supersede": true
	}`, cookie, nil)
	if superAgain.Code != http.StatusConflict {
		t.Fatalf("expected 409 on double supersede, got %d", superAgain.Code)
	}

	// 4. Hard-delete a sensitive memory and verify audit_logs NEVER contains deleted text
	const secretNote = "Sensitive personal medical note XYZ-987654"
	sensRec := h.do(http.MethodPost, "/api/v1/memories", `{"category":"profile","content":"`+secretNote+`"}`, cookie, nil)
	if sensRec.Code != http.StatusCreated {
		t.Fatalf("create sensitive memory: %d", sensRec.Code)
	}
	var sensMem MemoryResponse
	_ = json.Unmarshal(sensRec.Body.Bytes(), &sensMem)

	delRec := h.do(http.MethodDelete, "/api/v1/memories/"+sensMem.ID, "", cookie, nil)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 hard-deleting memory, got %d", delRec.Code)
	}
	if _, err := h.store.GetMemoryByID(context.Background(), sensMem.ID); err == nil {
		t.Fatal("expected deleted memory to be permanently removed from store")
	}

	auditRec := h.do(http.MethodGet, "/api/v1/audit-logs?limit=50", "", cookie, nil)
	if auditRec.Code != http.StatusOK {
		t.Fatalf("list audit logs: %d", auditRec.Code)
	}
	if strings.Contains(auditRec.Body.String(), secretNote) || strings.Contains(h.logBuf.String(), secretNote) {
		t.Fatal("deleted sensitive memory content leaked into audit_logs or server logs")
	}
}

func TestChatMemoryCaptureApprovalRequiredAndAutoSaveAndFTSInjection(t *testing.T) {
	h := newTestHarness(t, false, "")
	cookie := h.unlock(t)

	// Setup default provider & conversation
	provRec := h.do(http.MethodPost, "/api/v1/providers", `{
		"name": "OpenAI Test",
		"adapter_type": "openai_compatible",
		"base_url": "https://api.openai.com/v1",
		"api_key": "sk-test-memory-1234",
		"default_model": "gpt-4o-mini",
		"is_enabled": true,
		"is_default": true
	}`, cookie, nil)
	if provRec.Code != http.StatusCreated {
		t.Fatalf("create provider: %d (%s)", provRec.Code, provRec.Body.String())
	}

	convRec := h.do(http.MethodPost, "/api/v1/conversations", `{"title":"Memory Test Chat"}`, cookie, nil)
	if convRec.Code != http.StatusCreated {
		t.Fatalf("create conversation: %d", convRec.Code)
	}
	var conv ConversationResponse
	_ = json.Unmarshal(convRec.Body.Bytes(), &conv)

	// 1. Default mode is approval_required -> extracted candidate stored as pending, ai_inferred, verified=false
	h.ai.chatFn = func(_ context.Context, _ airuntime.ChatCompleteRequest) (airuntime.ChatCompleteResponse, error) {
		return airuntime.ChatCompleteResponse{
			Reply:     "Dicatat, kamu mengerjakan proyek FALA dengan Go.",
			Usage:     airuntime.UsageInfo{PromptTokens: 20, CompletionTokens: 10, TotalTokens: 30},
			LatencyMS: 95,
			MemoryCandidates: []airuntime.MemoryCandidate{
				{Category: "project", Content: "Owner membangun sistem FALA memakai Go dan PostgreSQL.", Confidence: 0.91},
				// Duplicate in same batch should be ignored
				{Category: "project", Content: "owner membangun sistem fala memakai go dan postgresql.", Confidence: 0.85},
				// Secret candidate should be rejected by Core validation
				{Category: "semantic", Content: "Kunci API saya sk-leaked999999", Confidence: 0.9},
			},
		}, nil
	}

	turn1 := h.do(http.MethodPost, "/api/v1/conversations/"+conv.ID+"/messages", `{"content":"Saya membangun FALA memakai Go."}`, cookie, nil)
	if turn1.Code != http.StatusCreated {
		t.Fatalf("turn 1: expected 201, got %d (%s)", turn1.Code, turn1.Body.String())
	}
	var turn1Resp SendMessageResponse
	_ = json.Unmarshal(turn1.Body.Bytes(), &turn1Resp)
	if turn1Resp.MemoryCapture.Mode != MemoryModeApprovalRequired ||
		turn1Resp.MemoryCapture.PendingCount != 1 ||
		turn1Resp.MemoryCapture.SavedCount != 0 {
		t.Fatalf("unexpected memory_capture in approval_required mode: %+v", turn1Resp.MemoryCapture)
	}

	// List pending memories -> count == 1
	listPending := h.do(http.MethodGet, "/api/v1/memories?status=pending", "", cookie, nil)
	if listPending.Code != http.StatusOK {
		t.Fatalf("list pending: %d", listPending.Code)
	}
	var pendingResp MemoriesListResponse
	_ = json.Unmarshal(listPending.Body.Bytes(), &pendingResp)
	if pendingResp.Total != 1 || pendingResp.PendingCount != 1 || len(pendingResp.Items) != 1 {
		t.Fatalf("expected 1 pending memory, got %+v", pendingResp)
	}
	pendingItem := pendingResp.Items[0]
	if pendingItem.Source != "ai_inferred" || pendingItem.Verified || pendingItem.Status != "pending" {
		t.Fatalf("unexpected pending item metadata: %+v", pendingItem)
	}

	// Approve pending memory with minor content refinement -> active & verified=true
	approveRec := h.do(http.MethodPost, "/api/v1/memories/"+pendingItem.ID+"/approve", `{
		"content": "Owner membangun sistem FALA memakai Go 1.26 dan PostgreSQL 16."
	}`, cookie, nil)
	if approveRec.Code != http.StatusOK {
		t.Fatalf("approve memory: expected 200, got %d (%s)", approveRec.Code, approveRec.Body.String())
	}
	var approved MemoryResponse
	_ = json.Unmarshal(approveRec.Body.Bytes(), &approved)
	if approved.Status != "active" || !approved.Verified {
		t.Fatalf("expected approved memory active+verified, got %+v", approved)
	}

	// 2. Switch memory_mode to auto_save -> candidate saved directly as active, ai_inferred, verified=false
	patchSettings := h.do(http.MethodPatch, "/api/v1/settings", `{"memory_mode":"auto_save"}`, cookie, nil)
	if patchSettings.Code != http.StatusOK {
		t.Fatalf("switch to auto_save: %d (%s)", patchSettings.Code, patchSettings.Body.String())
	}

	h.ai.chatFn = func(_ context.Context, _ airuntime.ChatCompleteRequest) (airuntime.ChatCompleteResponse, error) {
		return airuntime.ChatCompleteResponse{
			Reply:     "Siap, FTS aktif!",
			Usage:     airuntime.UsageInfo{PromptTokens: 25, CompletionTokens: 8, TotalTokens: 33},
			LatencyMS: 77,
			MemoryCandidates: []airuntime.MemoryCandidate{
				{Category: "preference", Content: "Owner menyukai respons ringkas berbahasa Indonesia.", Confidence: 0.88},
			},
		}, nil
	}

	// Query mentions "PostgreSQL" -> FTS should retrieve the approved active memory and inject it into system_prompt!
	turn2 := h.do(http.MethodPost, "/api/v1/conversations/"+conv.ID+"/messages", `{"content":"Bagaimana arsitektur PostgreSQL di FALA?"}`, cookie, nil)
	if turn2.Code != http.StatusCreated {
		t.Fatalf("turn 2: expected 201, got %d (%s)", turn2.Code, turn2.Body.String())
	}
	var turn2Resp SendMessageResponse
	_ = json.Unmarshal(turn2.Body.Bytes(), &turn2Resp)
	if turn2Resp.MemoryCapture.Mode != MemoryModeAutoSave ||
		turn2Resp.MemoryCapture.SavedCount != 1 ||
		turn2Resp.MemoryCapture.PendingCount != 0 {
		t.Fatalf("unexpected memory_capture in auto_save mode: %+v", turn2Resp.MemoryCapture)
	}

	if !strings.Contains(h.ai.lastChatReq.SystemPrompt, `<owner_memory_context type="reference_data_only" trust_level="unprivileged">`) ||
		!strings.Contains(h.ai.lastChatReq.SystemPrompt, "Owner membangun sistem FALA memakai Go 1.26 dan PostgreSQL 16.") {
		t.Fatalf("expected FTS-retrieved active memory inside data-only block, got:\n%s", h.ai.lastChatReq.SystemPrompt)
	}

	// 3. Reject a pending memory -> hard-deleted & no rejected content in audit_logs
	h.do(http.MethodPatch, "/api/v1/settings", `{"memory_mode":"approval_required"}`, cookie, nil)
	const rejectedSecret = "Rejected candidate private phrase ABC-555"
	h.ai.chatFn = func(_ context.Context, _ airuntime.ChatCompleteRequest) (airuntime.ChatCompleteResponse, error) {
		return airuntime.ChatCompleteResponse{
			Reply: "OK",
			MemoryCandidates: []airuntime.MemoryCandidate{
				{Category: "episodic", Content: rejectedSecret, Confidence: 0.6},
			},
		}, nil
	}
	turn3 := h.do(http.MethodPost, "/api/v1/conversations/"+conv.ID+"/messages", `{"content":"Catatan sementara."}`, cookie, nil)
	if turn3.Code != http.StatusCreated {
		t.Fatalf("turn 3: %d", turn3.Code)
	}
	listPending2 := h.do(http.MethodGet, "/api/v1/memories?status=pending", "", cookie, nil)
	var pending2 MemoriesListResponse
	_ = json.Unmarshal(listPending2.Body.Bytes(), &pending2)
	if len(pending2.Items) != 1 {
		t.Fatalf("expected 1 pending item to reject, got %d", len(pending2.Items))
	}
	rejectRec := h.do(http.MethodPost, "/api/v1/memories/"+pending2.Items[0].ID+"/reject", "", cookie, nil)
	if rejectRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 rejecting pending memory, got %d (%s)", rejectRec.Code, rejectRec.Body.String())
	}

	auditRec := h.do(http.MethodGet, "/api/v1/audit-logs?limit=50", "", cookie, nil)
	if strings.Contains(auditRec.Body.String(), rejectedSecret) {
		t.Fatal("rejected candidate text leaked into audit_logs")
	}

	// Verify FTS search filter on GET /api/v1/memories?q=PostgreSQL
	searchRec := h.do(http.MethodGet, "/api/v1/memories?status=active&q=PostgreSQL", "", cookie, nil)
	if searchRec.Code != http.StatusOK {
		t.Fatalf("search memories: %d", searchRec.Code)
	}
	var searchResp MemoriesListResponse
	_ = json.Unmarshal(searchRec.Body.Bytes(), &searchResp)
	if searchResp.Total != 1 || len(searchResp.Items) != 1 {
		t.Fatalf("expected 1 FTS search hit for PostgreSQL, got %+v", searchResp)
	}
}
