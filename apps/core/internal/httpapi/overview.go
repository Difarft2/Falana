package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"fala/core/internal/personality"
	"fala/core/internal/store"
)

const (
	overviewRecentAuditLimit = 10
	maxEmergencyReasonRunes  = 240
)

// OverviewResponse is returned by GET /api/v1/overview.
type OverviewResponse struct {
	Metrics struct {
		ActiveConversations  int64 `json:"active_conversations"`
		PendingMemories      int64 `json:"pending_memories"`
		ActiveMemories       int64 `json:"active_memories"`
		EnabledProviders     int64 `json:"enabled_providers"`
		TotalMessages        int64 `json:"total_messages"`
		TotalTokensUsed      int64 `json:"total_tokens_used"`
		ActiveAgents         int64 `json:"active_agents"`
		QueuedOrRunningTasks int64 `json:"queued_or_running_tasks"`
		PendingApprovals     int64 `json:"pending_approvals"`
		PendingEvolutions    int64 `json:"pending_evolutions"`
	} `json:"metrics"`
	ActiveActivity      *ActivityContextResponse  `json:"active_activity"`
	InitiativePolicy    *InitiativePolicyResponse `json:"initiative_policy"`
	EmergencyStopActive bool                      `json:"emergency_stop_active"`
	EmergencyStopReason string                    `json:"emergency_stop_reason"`
	RecentAuditLogs     []AuditLogItem            `json:"recent_audit_logs"`
	Dependencies        struct {
		Postgres  DependencyStatus `json:"postgres"`
		AIRuntime DependencyStatus `json:"ai_runtime"`
	} `json:"dependencies"`
	Timestamp string `json:"timestamp"`
}

// EmergencyStopRequest is accepted by POST /api/v1/system/emergency-stop.
type EmergencyStopRequest struct {
	Active *bool   `json:"active"`
	Reason *string `json:"reason"`
}

// EmergencyStopResponse is returned by POST /api/v1/system/emergency-stop.
type EmergencyStopResponse struct {
	EmergencyStopActive bool   `json:"emergency_stop_active"`
	EmergencyStopReason string `json:"emergency_stop_reason"`
	PausedAgents        int64  `json:"paused_agents"`
	UpdatedAt           string `json:"updated_at"`
}

// OverviewHandler serves GET /api/v1/overview and POST /api/v1/system/emergency-stop.
type OverviewHandler struct {
	store       store.Store
	loader      *personality.Loader
	dbChecker   DatabaseChecker
	aiChecker   AIRuntimeChecker
	audit       *AuditWriter
	healthLimit time.Duration
	now         func() time.Time
	log         *slog.Logger
}

// NewOverviewHandler constructs an OverviewHandler.
func NewOverviewHandler(
	st store.Store,
	loader *personality.Loader,
	dbChecker DatabaseChecker,
	aiChecker AIRuntimeChecker,
	audit *AuditWriter,
	healthTimeout time.Duration,
	log *slog.Logger,
) *OverviewHandler {
	if healthTimeout <= 0 {
		healthTimeout = 3 * time.Second
	}
	return &OverviewHandler{
		store:       st,
		loader:      loader,
		dbChecker:   dbChecker,
		aiChecker:   aiChecker,
		audit:       audit,
		healthLimit: healthTimeout,
		now:         func() time.Time { return time.Now().UTC() },
		log:         log,
	}
}

// Get handles GET /api/v1/overview.
func (h *OverviewHandler) Get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	metrics, err := h.store.GetOverviewMetrics(ctx)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to load overview metrics")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load overview")
		return
	}

	settings, err := loadEffectiveSettings(ctx, h.store, h.loader)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to load settings for overview")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load overview")
		return
	}

	auditRows, _, err := h.store.ListAuditLogs(ctx, "", overviewRecentAuditLimit, 0)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to load recent audit logs for overview")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load overview")
		return
	}

	recentAudits := make([]AuditLogItem, 0, len(auditRows))
	for _, row := range auditRows {
		meta := row.MetadataJSON
		if len(meta) == 0 || !json.Valid(meta) {
			meta = []byte("{}")
		}
		recentAudits = append(recentAudits, AuditLogItem{
			ID:         row.ID,
			EventType:  row.EventType,
			Actor:      row.Actor,
			TargetType: row.TargetType,
			TargetID:   row.TargetID,
			Status:     row.Status,
			Metadata:   json.RawMessage(meta),
			CreatedAt:  row.CreatedAt.UTC().Format(time.RFC3339),
		})
	}

	var activeActResp *ActivityContextResponse
	if act, actErr := h.store.GetActiveActivityContext(ctx); actErr == nil {
		dto := toActivityContextResponse(act)
		activeActResp = &dto
	} else if !errors.Is(actErr, store.ErrNotFound) {
		h.log.WarnContext(ctx, "failed to load active activity for overview")
	}

	var policyResp *InitiativePolicyResponse
	if pol, polErr := h.store.GetInitiativePolicy(ctx, store.DefaultInitiativePolicyID); polErr == nil {
		dto := toInitiativePolicyResponse(pol)
		policyResp = &dto
	} else if errors.Is(polErr, store.ErrNotFound) {
		_ = h.store.EnsureWave2ADefaults(ctx, h.now().UTC())
		if pol2, err2 := h.store.GetInitiativePolicy(ctx, store.DefaultInitiativePolicyID); err2 == nil {
			dto := toInitiativePolicyResponse(pol2)
			policyResp = &dto
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, h.healthLimit)
	defer cancel()

	var (
		wg       sync.WaitGroup
		pgStatus DependencyStatus
		aiStatus DependencyStatus
	)

	wg.Add(2)
	go func() {
		defer wg.Done()
		if h.dbChecker == nil {
			pgStatus.Status = "ok"
			return
		}
		start := time.Now()
		pingErr := h.dbChecker.Ping(probeCtx)
		pgStatus.LatencyMS = time.Since(start).Milliseconds()
		if pingErr != nil {
			pgStatus.Status = "error"
			pgStatus.Error = "unreachable"
			return
		}
		pgStatus.Status = "ok"
	}()

	go func() {
		defer wg.Done()
		if h.aiChecker == nil {
			aiStatus.Status = "unconfigured"
			return
		}
		start := time.Now()
		res, healthErr := h.aiChecker.Health(probeCtx)
		aiStatus.LatencyMS = time.Since(start).Milliseconds()
		if healthErr != nil {
			aiStatus.Status = "error"
			aiStatus.Error = classifyAIError(healthErr)
			return
		}
		aiStatus.Status = "ok"
		aiStatus.Service = res.Service
		aiStatus.Version = res.Version
	}()
	wg.Wait()

	var resp OverviewResponse
	resp.Metrics.ActiveConversations = metrics.ActiveConversations
	resp.Metrics.PendingMemories = metrics.PendingMemories
	resp.Metrics.ActiveMemories = metrics.ActiveMemories
	resp.Metrics.EnabledProviders = metrics.EnabledProviders
	resp.Metrics.TotalMessages = metrics.TotalMessages
	resp.Metrics.TotalTokensUsed = metrics.TotalTokensUsed
	resp.Metrics.ActiveAgents = metrics.ActiveAgents
	resp.Metrics.QueuedOrRunningTasks = metrics.QueuedOrRunningTasks
	resp.Metrics.PendingApprovals = metrics.PendingApprovals
	resp.Metrics.PendingEvolutions = metrics.PendingEvolutions
	resp.ActiveActivity = activeActResp
	resp.InitiativePolicy = policyResp
	resp.EmergencyStopActive = settings.EmergencyStopActive
	resp.EmergencyStopReason = settings.EmergencyStopReason
	resp.RecentAuditLogs = recentAudits
	resp.Dependencies.Postgres = pgStatus
	resp.Dependencies.AIRuntime = aiStatus
	resp.Timestamp = h.now().UTC().Format(time.RFC3339)

	writeJSON(w, http.StatusOK, resp)
}

// EmergencyStop handles POST /api/v1/system/emergency-stop.
// When active=true, it simultaneously blocks chat completions (503), suppresses proactive initiative,
// and transitions any running agents to paused.
func (h *OverviewHandler) EmergencyStop(w http.ResponseWriter, r *http.Request) {
	var req EmergencyStopRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}
	if req.Active == nil {
		writeError(w, http.StatusBadRequest, "validation_error", "active boolean is required")
		return
	}

	active := *req.Active
	reason := ""
	if req.Reason != nil {
		reason = strings.TrimSpace(*req.Reason)
		if utf8.RuneCountInString(reason) > maxEmergencyReasonRunes {
			writeError(w, http.StatusBadRequest, "validation_error", "reason must be at most 240 characters")
			return
		}
	}
	if !active && req.Reason == nil {
		reason = ""
	}

	ctx := r.Context()
	now := h.now().UTC()

	activeJSON, _ := json.Marshal(active)
	reasonJSON, _ := json.Marshal(reason)

	if _, err := h.store.UpsertSystemSetting(ctx, SettingKeyEmergencyStopActive, activeJSON, now); err != nil {
		h.log.ErrorContext(ctx, "failed to persist emergency_stop_active")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update emergency stop state")
		return
	}
	if _, err := h.store.UpsertSystemSetting(ctx, SettingKeyEmergencyStopReason, reasonJSON, now); err != nil {
		h.log.ErrorContext(ctx, "failed to persist emergency_stop_reason")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update emergency stop state")
		return
	}

	var pausedAgents int64
	if active {
		n, pauseErr := h.store.PauseRunningAgents(ctx, now)
		if pauseErr != nil {
			h.log.ErrorContext(ctx, "failed to pause running agents during emergency stop")
			writeError(w, http.StatusInternalServerError, "internal_error", "emergency stop saved, but failed to pause running agents")
			return
		}
		pausedAgents = n
	}

	eventType := "system.emergency_stop.reset"
	if active {
		eventType = "system.emergency_stop.activated"
	}
	h.audit.Record(ctx, eventType, "owner", "system", "emergency_stop", "success", map[string]any{
		"active":        active,
		"reason":        reason,
		"paused_agents": pausedAgents,
	})

	writeJSON(w, http.StatusOK, EmergencyStopResponse{
		EmergencyStopActive: active,
		EmergencyStopReason: reason,
		PausedAgents:        pausedAgents,
		UpdatedAt:           now.Format(time.RFC3339),
	})
}
