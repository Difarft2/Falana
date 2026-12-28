package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestWave2A_CBS6LayerProtectionSeedRelationshipAndEvolution(t *testing.T) {
	h := newTestHarness(t, false, "")
	cookie := h.unlock(t)

	// 1. Seed FALA-CBS-001 v1.0 baseline idempotently
	seed1 := h.do(http.MethodPost, "/api/v1/personality/seed-cbs-baseline", `{}`, cookie, nil)
	if seed1.Code != http.StatusCreated {
		t.Fatalf("expected 201 seeding CBS baseline, got %d (body=%s)", seed1.Code, seed1.Body.String())
	}
	var seedResp1 SeedCBSBaselineResponse
	_ = json.Unmarshal(seed1.Body.Bytes(), &seedResp1)
	if !seedResp1.Created || !seedResp1.Version.IsActive || len(seedResp1.Version.Expressions) != 9 || len(seedResp1.Version.AdaptiveModes) != 7 {
		t.Fatalf("unexpected seeded CBS baseline: %+v", seedResp1)
	}

	// Second seed call must be idempotent (created: false)
	seed2 := h.do(http.MethodPost, "/api/v1/personality/seed-cbs-baseline", `{}`, cookie, nil)
	if seed2.Code != http.StatusOK {
		t.Fatalf("expected 200 on idempotent second seed, got %d", seed2.Code)
	}
	var seedResp2 SeedCBSBaselineResponse
	_ = json.Unmarshal(seed2.Body.Bytes(), &seedResp2)
	if seedResp2.Created || seedResp2.Version.ID != seedResp1.Version.ID {
		t.Fatalf("expected idempotent seed response, got %+v", seedResp2)
	}

	// 2. Layer 1 Core Identity protection: unconfirmed edit MUST be rejected (403)
	unconfirmed := h.do(http.MethodPost, "/api/v1/personality/versions", `{
		"version_label": "v1.1-bad-core-edit",
		"core_identity_markdown": "Hijacked identity",
		"content_markdown": "Custom character",
		"activate": true
	}`, cookie, nil)
	if unconfirmed.Code != http.StatusForbidden {
		t.Fatalf("expected 403 rejecting unconfirmed Layer 1 edit, got %d (body=%s)", unconfirmed.Code, unconfirmed.Body.String())
	}

	// AI/Agent header attempting Layer 1 edit MUST be rejected even with confirm flag
	agentAttempt := h.do(http.MethodPost, "/api/v1/personality/versions", `{
		"version_label": "v1.1-agent-attempt",
		"core_identity_markdown": "Hijacked by agent",
		"confirm_core_identity_change": true,
		"content_markdown": "Custom character",
		"activate": true
	}`, cookie, map[string]string{"X-Fala-Actor-Type": "agent"})
	if agentAttempt.Code != http.StatusForbidden {
		t.Fatalf("expected 403 rejecting agent Layer 1 edit, got %d", agentAttempt.Code)
	}

	// Explicit Owner confirmation succeeds
	confirmed := h.do(http.MethodPost, "/api/v1/personality/versions", `{
		"version_label": "v1.1-owner-confirmed",
		"core_identity_markdown": "# Layer 1 — Owner Verified Core Identity\nFalana / Fala",
		"confirm_core_identity_change": true,
		"content_markdown": "# Layer 2 — Updated Character",
		"activate": true
	}`, cookie, nil)
	if confirmed.Code != http.StatusCreated {
		t.Fatalf("expected 201 for Owner-confirmed Layer 1 edit, got %d (body=%s)", confirmed.Code, confirmed.Body.String())
	}

	// 3. Layer 4 Relationship Context GET & PATCH
	relGet := h.do(http.MethodGet, "/api/v1/personality/relationship", "", cookie, nil)
	if relGet.Code != http.StatusOK {
		t.Fatalf("expected 200 getting relationship context, got %d", relGet.Code)
	}
	relPatch := h.do(http.MethodPatch, "/api/v1/personality/relationship", `{
		"familiarity_level": "trusted_companion",
		"boundaries": ["Hormati waktu deep work", "Jangan ganggu saat tidur"],
		"conversational_habits": ["Suka diskusi arsitektur sistem"],
		"shared_experiences": ["Membangun FALA Wave 2A bersama"]
	}`, cookie, nil)
	if relPatch.Code != http.StatusOK {
		t.Fatalf("expected 200 patching relationship context, got %d (body=%s)", relPatch.Code, relPatch.Body.String())
	}
	var relResp RelationshipContextResponse
	_ = json.Unmarshal(relPatch.Body.Bytes(), &relResp)
	if relResp.FamiliarityLevel != "trusted_companion" || len(relResp.Boundaries) != 2 {
		t.Fatalf("unexpected relationship response: %+v", relResp)
	}

	// 4. Layer 6 Evolution Proposal MUST reject core_identity (400)
	badEvo := h.do(http.MethodPost, "/api/v1/personality/evolutions", `{
		"target_layer": "core_identity",
		"proposed_change": "Change name",
		"rationale": "Test rejection",
		"source": "ai_proposed"
	}`, cookie, nil)
	if badEvo.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting core_identity evolution proposal, got %d", badEvo.Code)
	}

	// Valid non-core evolution proposal -> approve -> double approve returns 409
	goodEvo := h.do(http.MethodPost, "/api/v1/personality/evolutions", `{
		"target_layer": "adaptive_behavior",
		"proposed_change": "Gunakan format poin singkat saat mode teknis aktif",
		"rationale": "Owner lebih cepat memindai langkah debugging",
		"source": "ai_proposed"
	}`, cookie, nil)
	if goodEvo.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating evolution proposal, got %d (body=%s)", goodEvo.Code, goodEvo.Body.String())
	}
	var evoResp EvolutionProposalResponse
	_ = json.Unmarshal(goodEvo.Body.Bytes(), &evoResp)

	approveEvo := h.do(http.MethodPost, "/api/v1/personality/evolutions/"+evoResp.ID+"/approve", `{}`, cookie, nil)
	if approveEvo.Code != http.StatusOK {
		t.Fatalf("expected 200 approving evolution, got %d", approveEvo.Code)
	}
	approveAgain := h.do(http.MethodPost, "/api/v1/personality/evolutions/"+evoResp.ID+"/approve", `{}`, cookie, nil)
	if approveAgain.Code != http.StatusConflict {
		t.Fatalf("expected 409 on double-approve evolution, got %d", approveAgain.Code)
	}
}

func TestWave2A_CompanionActivitiesContextEventsAndInitiativeEngine(t *testing.T) {
	h := newTestHarness(t, false, "")
	cookie := h.unlock(t)

	// 1. Create, update, and verify Activity Context
	actCreate := h.do(http.MethodPost, "/api/v1/companion/activities", `{
		"activity_type": "programming",
		"title": "Menyelesaikan Wave 2A Go Core",
		"notes": "Fokus testing CBS & Control Plane",
		"milestones": ["Migration 000003", "Initiative Engine"]
	}`, cookie, nil)
	if actCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating activity, got %d (body=%s)", actCreate.Code, actCreate.Body.String())
	}
	var actResp ActivityContextResponse
	_ = json.Unmarshal(actCreate.Body.Bytes(), &actResp)

	// 2. Create normalized §8.2 context events (verified + unknown)
	ceVerified := h.do(http.MethodPost, "/api/v1/companion/context-events", `{
		"source": "dashboard",
		"event_type": "focus_session_started",
		"subject": "Owner started coding Wave 2A",
		"reliability": "verified",
		"permission_scope": "companion.activity.read",
		"data": {"duration_target_min": 90}
	}`, cookie, nil)
	if ceVerified.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating verified context event, got %d (body=%s)", ceVerified.Code, ceVerified.Body.String())
	}

	ceUnknown := h.do(http.MethodPost, "/api/v1/companion/context-events", `{
		"source": "device",
		"event_type": "idle_guess",
		"subject": "Maybe away",
		"reliability": "unknown",
		"permission_scope": "device.presence.read"
	}`, cookie, nil)
	if ceUnknown.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating unknown context event, got %d", ceUnknown.Code)
	}
	var unknownEvent ContextEventResponse
	_ = json.Unmarshal(ceUnknown.Body.Bytes(), &unknownEvent)

	// 3. Prompt preview includes Activity Context & Verified event, excludes Unknown event
	previewRec := h.do(http.MethodPost, "/api/v1/ai/prompt-preview", `{"sample_message":"gimana progres?"}`, cookie, nil)
	if previewRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on prompt preview, got %d", previewRec.Code)
	}
	var preview PromptPreviewResponse
	_ = json.Unmarshal(previewRec.Body.Bytes(), &preview)
	if !strings.Contains(preview.SystemPrompt, "Menyelesaikan Wave 2A Go Core") ||
		!strings.Contains(preview.SystemPrompt, "Owner started coding Wave 2A") ||
		strings.Contains(preview.SystemPrompt, "Maybe away") {
		t.Fatalf("unexpected companion prompt assembly:\n%s", preview.SystemPrompt)
	}

	// 4. Initiative Engine evaluations over HTTP
	// (a) Normal during daytime (14:00 WIB = 07:00 UTC) -> deliver
	evalDeliver := h.do(http.MethodPost, "/api/v1/companion/initiative/evaluate", `{
		"priority": "normal",
		"dedup_key": "checkin-1",
		"candidate_message": "Sudah 1 jam coding, mau istirahat minum air?",
		"now": "2026-12-26T07:00:00Z"
	}`, cookie, nil)
	if evalDeliver.Code != http.StatusOK {
		t.Fatalf("expected 200 on initiative evaluate, got %d (body=%s)", evalDeliver.Code, evalDeliver.Body.String())
	}
	var resDeliver EvaluateInitiativeResponse
	_ = json.Unmarshal(evalDeliver.Body.Bytes(), &resDeliver)
	if resDeliver.Decision != "deliver" {
		t.Fatalf("expected deliver, got %+v", resDeliver)
	}

	// (b) Duplicate dedup_key -> suppress
	evalDup := h.do(http.MethodPost, "/api/v1/companion/initiative/evaluate", `{
		"priority": "normal",
		"dedup_key": "checkin-1",
		"candidate_message": "Duplicate",
		"now": "2026-12-26T09:00:00Z"
	}`, cookie, nil)
	var resDup EvaluateInitiativeResponse
	_ = json.Unmarshal(evalDup.Body.Bytes(), &resDup)
	if resDup.Decision != "suppress" || resDup.Stage != 10 {
		t.Fatalf("expected stage 10 suppress for dedup, got %+v", resDup)
	}

	// (c) Within cooldown (20m after 07:00Z) -> defer
	evalCool := h.do(http.MethodPost, "/api/v1/companion/initiative/evaluate", `{
		"priority": "normal",
		"dedup_key": "checkin-2",
		"candidate_message": "Too soon",
		"now": "2026-12-26T07:20:00Z"
	}`, cookie, nil)
	var resCool EvaluateInitiativeResponse
	_ = json.Unmarshal(evalCool.Body.Bytes(), &resCool)
	if resCool.Decision != "defer" || resCool.Stage != 11 {
		t.Fatalf("expected stage 11 defer for cooldown, got %+v", resCool)
	}

	// (d) Quiet hours (23:30 WIB = 16:30 UTC) -> defer
	evalQuiet := h.do(http.MethodPost, "/api/v1/companion/initiative/evaluate", `{
		"priority": "normal",
		"dedup_key": "late-1",
		"candidate_message": "Late night ping",
		"now": "2026-12-26T16:30:00Z"
	}`, cookie, nil)
	var resQuiet EvaluateInitiativeResponse
	_ = json.Unmarshal(evalQuiet.Body.Bytes(), &resQuiet)
	if resQuiet.Decision != "defer" || resQuiet.Stage != 9 {
		t.Fatalf("expected stage 9 defer for quiet hours, got %+v", resQuiet)
	}

	// (e) Unknown source_context_id reliability -> suppress
	evalUnknown := h.do(http.MethodPost, "/api/v1/companion/initiative/evaluate", `{
		"source_context_id": "`+unknownEvent.ID+`",
		"priority": "normal",
		"candidate_message": "Guessing activity",
		"now": "2026-12-26T09:00:00Z"
	}`, cookie, nil)
	var resUnknown EvaluateInitiativeResponse
	_ = json.Unmarshal(evalUnknown.Body.Bytes(), &resUnknown)
	if resUnknown.Decision != "suppress" || resUnknown.Stage != 4 {
		t.Fatalf("expected stage 4 suppress for unknown source reliability, got %+v", resUnknown)
	}

	// Pause & delete activity cleanly
	patchAct := h.do(http.MethodPatch, "/api/v1/companion/activities/"+actResp.ID, `{"status":"completed"}`, cookie, nil)
	if patchAct.Code != http.StatusOK {
		t.Fatalf("expected 200 completing activity, got %d", patchAct.Code)
	}
	delAct := h.do(http.MethodDelete, "/api/v1/companion/activities/"+actResp.ID, "", cookie, nil)
	if delAct.Code != http.StatusNoContent {
		t.Fatalf("expected 204 deleting activity, got %d", delAct.Code)
	}
}

func TestWave2A_ControlPlaneCRUDAuthSameOriginAndUnifiedEmergencyStop(t *testing.T) {
	h := newTestHarness(t, false, "")
	cookie := h.unlock(t)

	// 1. Auth boundary (401) & SameOriginGuard (403) on new Wave 2A routes
	for _, path := range []string{
		"/api/v1/agents",
		"/api/v1/tasks",
		"/api/v1/tools",
		"/api/v1/platforms",
		"/api/v1/approvals",
		"/api/v1/companion/activities",
		"/api/v1/personality/relationship",
	} {
		unauth := h.do(http.MethodGet, path, "", nil, nil)
		if unauth.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 unauthenticated GET %s, got %d", path, unauth.Code)
		}
	}
	crossOrigin := h.do(http.MethodPost, "/api/v1/agents", `{"slug":"evil","name":"Evil","kind":"dynamic","purpose":"bad"}`, cookie, map[string]string{
		"Origin": "https://attacker.example",
	})
	if crossOrigin.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on cross-origin POST /api/v1/agents, got %d", crossOrigin.Code)
	}

	// 2. Agents CRUD + state transition to running
	agentCreate := h.do(http.MethodPost, "/api/v1/agents", `{
		"slug": "research-helper",
		"name": "Research Helper",
		"kind": "dynamic",
		"purpose": "Merangkum dokumentasi teknis FALA",
		"allowed_scopes": ["memory.read", "web.summary"],
		"token_quota": 50000,
		"time_quota_seconds": 180
	}`, cookie, nil)
	if agentCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating agent, got %d (body=%s)", agentCreate.Code, agentCreate.Body.String())
	}
	var agent AgentResponse
	_ = json.Unmarshal(agentCreate.Body.Bytes(), &agent)

	startAgent := h.do(http.MethodPost, "/api/v1/agents/"+agent.ID+"/state", `{"status":"running"}`, cookie, nil)
	if startAgent.Code != http.StatusOK {
		t.Fatalf("expected 200 starting agent, got %d", startAgent.Code)
	}

	// 3. Background Tasks CRUD + retry + cancel
	taskCreate := h.do(http.MethodPost, "/api/v1/tasks", `{
		"title": "Sinkronisasi ringkasan harian",
		"task_type": "daily_digest",
		"schedule_cron": "0 8 * * *",
		"max_retries": 2,
		"owner_agent_id": "`+agent.ID+`"
	}`, cookie, nil)
	if taskCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating task, got %d (body=%s)", taskCreate.Code, taskCreate.Body.String())
	}
	var task BackgroundTaskResponse
	_ = json.Unmarshal(taskCreate.Body.Bytes(), &task)

	retryRec := h.do(http.MethodPost, "/api/v1/tasks/"+task.ID+"/retry", `{}`, cookie, nil)
	if retryRec.Code != http.StatusOK {
		t.Fatalf("expected 200 retrying task, got %d", retryRec.Code)
	}
	cancelRec := h.do(http.MethodPost, "/api/v1/tasks/"+task.ID+"/cancel", `{}`, cookie, nil)
	if cancelRec.Code != http.StatusOK {
		t.Fatalf("expected 200 cancelling task, got %d", cancelRec.Code)
	}

	// 4. Tools CRUD + instant Revoke
	toolCreate := h.do(http.MethodPost, "/api/v1/tools", `{
		"name": "Local Docs Reader",
		"kind": "mcp",
		"version_pin": "1.2.0",
		"risk_class": "medium",
		"permission_scopes": ["docs.read"],
		"is_enabled": true
	}`, cookie, nil)
	if toolCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating tool, got %d (body=%s)", toolCreate.Code, toolCreate.Body.String())
	}
	var tool ToolIntegrationResponse
	_ = json.Unmarshal(toolCreate.Body.Bytes(), &tool)

	revokeTool := h.do(http.MethodPost, "/api/v1/tools/"+tool.ID+"/revoke", `{}`, cookie, nil)
	if revokeTool.Code != http.StatusOK {
		t.Fatalf("expected 200 revoking tool, got %d", revokeTool.Code)
	}
	var revokedTool ToolIntegrationResponse
	_ = json.Unmarshal(revokeTool.Body.Bytes(), &revokedTool)
	if revokedTool.IsEnabled || revokedTool.RevokedAt == nil {
		t.Fatalf("expected tool disabled with revoked_at timestamp, got %+v", revokedTool)
	}

	// 5. Platforms list + reject raw secret in config + valid update
	platList := h.do(http.MethodGet, "/api/v1/platforms", "", cookie, nil)
	if platList.Code != http.StatusOK {
		t.Fatalf("expected 200 listing platforms, got %d", platList.Code)
	}
	var platResp struct {
		Items []PlatformChannelResponse `json:"items"`
	}
	_ = json.Unmarshal(platList.Body.Bytes(), &platResp)
	if len(platResp.Items) != 5 {
		t.Fatalf("expected 5 default platform channels, got %d", len(platResp.Items))
	}
	var telegramID string
	for _, p := range platResp.Items {
		if p.Platform == "telegram" {
			telegramID = p.ID
		}
	}
	badSecretPlat := h.do(http.MethodPatch, "/api/v1/platforms/"+telegramID, `{"config":{"bot_token":"12345:secret"}}`, cookie, nil)
	if badSecretPlat.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting raw secret in platform config, got %d", badSecretPlat.Code)
	}
	okPlat := h.do(http.MethodPatch, "/api/v1/platforms/"+telegramID, `{"rate_limit_rpm":45,"safety_confirm_required":true}`, cookie, nil)
	if okPlat.Code != http.StatusOK {
		t.Fatalf("expected 200 updating platform policy, got %d", okPlat.Code)
	}

	// 6. Approvals create + approve
	apCreate := h.do(http.MethodPost, "/api/v1/approvals", `{
		"requester_type": "agent",
		"requester_name": "Research Helper",
		"action_summary": "Export ringkasan ke berkas lokal",
		"target": "docs/summary.md",
		"risk_class": "high",
		"reason": "Butuh izin Owner sebelum menulis"
	}`, cookie, nil)
	if apCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating approval request, got %d", apCreate.Code)
	}
	var ap ApprovalRequestResponse
	_ = json.Unmarshal(apCreate.Body.Bytes(), &ap)

	// Overview reflects live Wave 2A counts before emergency stop
	ovBefore := h.do(http.MethodGet, "/api/v1/overview", "", cookie, nil)
	if ovBefore.Code != http.StatusOK {
		t.Fatalf("expected 200 on overview, got %d", ovBefore.Code)
	}
	var ovData OverviewResponse
	_ = json.Unmarshal(ovBefore.Body.Bytes(), &ovData)
	if ovData.Metrics.ActiveAgents != 1 || ovData.Metrics.PendingApprovals != 1 {
		t.Fatalf("expected 1 active agent and 1 pending approval in overview, got %+v", ovData.Metrics)
	}

	approveRec := h.do(http.MethodPost, "/api/v1/approvals/"+ap.ID+"/approve", `{}`, cookie, nil)
	if approveRec.Code != http.StatusOK {
		t.Fatalf("expected 200 approving request, got %d", approveRec.Code)
	}

	// 7. Unified Emergency Stop: simultaneously pauses running agents, suppresses initiative, blocks agent running & chat (503)
	esOn := h.do(http.MethodPost, "/api/v1/system/emergency-stop", `{"active":true,"reason":"Audit darurat"}`, cookie, nil)
	if esOn.Code != http.StatusOK {
		t.Fatalf("expected 200 activating emergency stop, got %d (body=%s)", esOn.Code, esOn.Body.String())
	}
	var esResp EmergencyStopResponse
	_ = json.Unmarshal(esOn.Body.Bytes(), &esResp)
	if !esResp.EmergencyStopActive || esResp.PausedAgents != 1 {
		t.Fatalf("expected emergency stop active with 1 paused agent, got %+v", esResp)
	}

	// Verify agent is now paused
	agentAfter, _ := h.store.GetAgentByID(t.Context(), agent.ID)
	if agentAfter.Status != "paused" {
		t.Fatalf("expected running agent to be paused by emergency stop, got %q", agentAfter.Status)
	}

	// Attempt to restart agent while emergency stop is active -> 503
	restartBlocked := h.do(http.MethodPost, "/api/v1/agents/"+agent.ID+"/state", `{"status":"running"}`, cookie, nil)
	if restartBlocked.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 blocking agent start under emergency stop, got %d", restartBlocked.Code)
	}

	// Initiative evaluate while emergency stop is active -> stage 1 suppress
	initBlocked := h.do(http.MethodPost, "/api/v1/companion/initiative/evaluate", `{
		"priority": "critical",
		"candidate_message": "Alert",
		"now": "2026-12-26T08:00:00Z"
	}`, cookie, nil)
	var initRes EvaluateInitiativeResponse
	_ = json.Unmarshal(initBlocked.Body.Bytes(), &initRes)
	if initRes.Decision != "suppress" || initRes.Stage != 1 {
		t.Fatalf("expected stage 1 suppress during emergency stop, got %+v", initRes)
	}

	// Chat completion while emergency stop is active -> 503
	convCreate := h.do(http.MethodPost, "/api/v1/conversations", `{"title":"Emergency Check"}`, cookie, nil)
	var conv ConversationResponse
	_ = json.Unmarshal(convCreate.Body.Bytes(), &conv)
	chatBlocked := h.do(http.MethodPost, "/api/v1/conversations/"+conv.ID+"/messages", `{"content":"halo"}`, cookie, nil)
	if chatBlocked.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 blocking chat during emergency stop, got %d", chatBlocked.Code)
	}
}
