package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"fala/core/internal/personality"
	"fala/core/internal/store"
)

var agentSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,63}$`)

// ControlPlaneHandler serves Wave 2A Control Plane CRUD & governance endpoints:
// /api/v1/agents, /api/v1/tasks, /api/v1/tools, /api/v1/platforms, /api/v1/approvals.
type ControlPlaneHandler struct {
	store  store.Store
	loader *personality.Loader
	audit  *AuditWriter
	now    func() time.Time
	log    *slog.Logger
}

// NewControlPlaneHandler constructs a ControlPlaneHandler.
func NewControlPlaneHandler(
	st store.Store,
	loader *personality.Loader,
	audit *AuditWriter,
	log *slog.Logger,
) *ControlPlaneHandler {
	return &ControlPlaneHandler{
		store:  st,
		loader: loader,
		audit:  audit,
		now:    func() time.Time { return time.Now().UTC() },
		log:    log,
	}
}

// ---------- 1. Agents ----------

type AgentResponse struct {
	ID               string   `json:"id"`
	Slug             string   `json:"slug"`
	Name             string   `json:"name"`
	Kind             string   `json:"kind"`
	ParentAgentID    *string  `json:"parent_agent_id"`
	Purpose          string   `json:"purpose"`
	Status           string   `json:"status"`
	AllowedScopes    []string `json:"allowed_scopes"`
	TokenQuota       int32    `json:"token_quota"`
	TokensUsed       int32    `json:"tokens_used"`
	TimeQuotaSeconds int32    `json:"time_quota_seconds"`
	CreatedAt        string   `json:"created_at"`
	UpdatedAt        string   `json:"updated_at"`
}

type CreateAgentRequest struct {
	Slug             string   `json:"slug"`
	Name             string   `json:"name"`
	Kind             string   `json:"kind"`
	ParentAgentID    *string  `json:"parent_agent_id"`
	Purpose          string   `json:"purpose"`
	Status           string   `json:"status"`
	AllowedScopes    []string `json:"allowed_scopes"`
	TokenQuota       *int32   `json:"token_quota"`
	TimeQuotaSeconds *int32   `json:"time_quota_seconds"`
}

type UpdateAgentRequest struct {
	Name             *string   `json:"name"`
	Purpose          *string   `json:"purpose"`
	AllowedScopes    *[]string `json:"allowed_scopes"`
	TokenQuota       *int32    `json:"token_quota"`
	TokensUsed       *int32    `json:"tokens_used"`
	TimeQuotaSeconds *int32    `json:"time_quota_seconds"`
}

type AgentStateRequest struct {
	Status string `json:"status"`
}

func (h *ControlPlaneHandler) ListAgents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := h.store.ListAgents(ctx)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to list agents")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to list agents")
		return
	}
	items := make([]AgentResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toAgentResponse(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *ControlPlaneHandler) CreateAgent(w http.ResponseWriter, r *http.Request) {
	var req CreateAgentRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if !agentSlugPattern.MatchString(slug) {
		writeError(w, http.StatusBadRequest, "validation_error", "slug must match ^[a-z0-9][a-z0-9_-]{1,63}$")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > 120 {
		writeError(w, http.StatusBadRequest, "validation_error", "name is required and must be at most 120 characters")
		return
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind == "" {
		kind = "dynamic"
	}
	if kind != "permanent" && kind != "dynamic" {
		writeError(w, http.StatusBadRequest, "validation_error", "kind must be permanent or dynamic")
		return
	}
	purpose := strings.TrimSpace(req.Purpose)
	if purpose == "" || utf8.RuneCountInString(purpose) > 600 {
		writeError(w, http.StatusBadRequest, "validation_error", "purpose is required and must be at most 600 characters")
		return
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status == "" {
		status = "registered"
	}
	if !isValidAgentStatus(status) {
		writeError(w, http.StatusBadRequest, "validation_error", "invalid agent status")
		return
	}

	ctx := r.Context()
	if status == "running" {
		if settings, err := loadEffectiveSettings(ctx, h.store, h.loader); err == nil && settings.EmergencyStopActive {
			writeError(w, http.StatusServiceUnavailable, "emergency_stop_active", "emergency stop is active; agents cannot enter running state")
			return
		}
	}

	var parentID *string
	if req.ParentAgentID != nil && strings.TrimSpace(*req.ParentAgentID) != "" {
		trimmed := strings.TrimSpace(*req.ParentAgentID)
		if _, err := store.ParseUUID(trimmed); err != nil {
			writeError(w, http.StatusBadRequest, "validation_error", "parent_agent_id must be a valid UUID")
			return
		}
		parentID = &trimmed
	}

	scopes, errMsg := validateStringSlice(req.AllowedScopes, "allowed_scopes")
	if errMsg != "" {
		writeError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}
	scopesJSON, _ := json.Marshal(scopes)

	tokenQuota := int32(100000)
	if req.TokenQuota != nil {
		if *req.TokenQuota < 100 || *req.TokenQuota > 10000000 {
			writeError(w, http.StatusBadRequest, "validation_error", "token_quota must be between 100 and 10000000")
			return
		}
		tokenQuota = *req.TokenQuota
	}
	timeQuota := int32(300)
	if req.TimeQuotaSeconds != nil {
		if *req.TimeQuotaSeconds < 10 || *req.TimeQuotaSeconds > 86400 {
			writeError(w, http.StatusBadRequest, "validation_error", "time_quota_seconds must be between 10 and 86400")
			return
		}
		timeQuota = *req.TimeQuotaSeconds
	}

	created, err := h.store.CreateAgent(ctx, store.CreateAgentInput{
		Slug:              slug,
		Name:              name,
		Kind:              kind,
		ParentAgentID:     parentID,
		Purpose:           purpose,
		Status:            status,
		AllowedScopesJSON: scopesJSON,
		TokenQuota:        tokenQuota,
		TokensUsed:        0,
		TimeQuotaSeconds:  timeQuota,
		Now:               h.now().UTC(),
	})
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "conflict", "an agent with that slug already exists")
			return
		}
		h.log.ErrorContext(ctx, "failed to create agent")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to create agent")
		return
	}

	h.audit.Record(ctx, "agent.created", "owner", "agent", created.ID, "success", map[string]any{
		"slug":   created.Slug,
		"kind":   created.Kind,
		"status": created.Status,
	})
	writeJSON(w, http.StatusCreated, toAgentResponse(created))
}

func (h *ControlPlaneHandler) UpdateAgent(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "agent id must be a valid UUID")
		return
	}
	var req UpdateAgentRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	ctx := r.Context()
	existing, err := h.store.GetAgentByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "agent not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load agent")
		return
	}

	name := existing.Name
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
		if name == "" || utf8.RuneCountInString(name) > 120 {
			writeError(w, http.StatusBadRequest, "validation_error", "name must be between 1 and 120 characters")
			return
		}
	}
	purpose := existing.Purpose
	if req.Purpose != nil {
		purpose = strings.TrimSpace(*req.Purpose)
		if purpose == "" || utf8.RuneCountInString(purpose) > 600 {
			writeError(w, http.StatusBadRequest, "validation_error", "purpose must be between 1 and 600 characters")
			return
		}
	}
	scopesJSON := existing.AllowedScopesJSON
	if req.AllowedScopes != nil {
		cleaned, errMsg := validateStringSlice(*req.AllowedScopes, "allowed_scopes")
		if errMsg != "" {
			writeError(w, http.StatusBadRequest, "validation_error", errMsg)
			return
		}
		scopesJSON, _ = json.Marshal(cleaned)
	}
	tokenQuota := existing.TokenQuota
	if req.TokenQuota != nil {
		if *req.TokenQuota < 100 || *req.TokenQuota > 10000000 {
			writeError(w, http.StatusBadRequest, "validation_error", "token_quota out of range")
			return
		}
		tokenQuota = *req.TokenQuota
	}
	tokensUsed := existing.TokensUsed
	if req.TokensUsed != nil {
		if *req.TokensUsed < 0 {
			writeError(w, http.StatusBadRequest, "validation_error", "tokens_used must be non-negative")
			return
		}
		tokensUsed = *req.TokensUsed
	}
	timeQuota := existing.TimeQuotaSeconds
	if req.TimeQuotaSeconds != nil {
		if *req.TimeQuotaSeconds < 10 || *req.TimeQuotaSeconds > 86400 {
			writeError(w, http.StatusBadRequest, "validation_error", "time_quota_seconds out of range")
			return
		}
		timeQuota = *req.TimeQuotaSeconds
	}

	updated, err := h.store.UpdateAgent(ctx, store.UpdateAgentInput{
		ID:                existing.ID,
		Name:              name,
		Purpose:           purpose,
		AllowedScopesJSON: scopesJSON,
		TokenQuota:        tokenQuota,
		TokensUsed:        tokensUsed,
		TimeQuotaSeconds:  timeQuota,
		Now:               h.now().UTC(),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update agent")
		return
	}

	h.audit.Record(ctx, "agent.updated", "owner", "agent", updated.ID, "success", map[string]any{
		"slug":        updated.Slug,
		"token_quota": updated.TokenQuota,
	})
	writeJSON(w, http.StatusOK, toAgentResponse(updated))
}

func (h *ControlPlaneHandler) TransitionAgentState(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "agent id must be a valid UUID")
		return
	}
	var req AgentStateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	targetStatus := strings.ToLower(strings.TrimSpace(req.Status))
	if !isValidAgentStatus(targetStatus) {
		writeError(w, http.StatusBadRequest, "validation_error", "status must be registered, enabled, running, paused, completed, or archived")
		return
	}

	ctx := r.Context()
	if targetStatus == "running" {
		if settings, err := loadEffectiveSettings(ctx, h.store, h.loader); err == nil && settings.EmergencyStopActive {
			writeError(w, http.StatusServiceUnavailable, "emergency_stop_active", "emergency stop is active; cannot transition agent to running")
			return
		}
	}

	updated, err := h.store.UpdateAgentStatus(ctx, id, targetStatus, h.now().UTC())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "agent not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update agent state")
		return
	}

	h.audit.Record(ctx, "agent.state.changed", "owner", "agent", updated.ID, "success", map[string]any{
		"slug":   updated.Slug,
		"status": updated.Status,
	})
	writeJSON(w, http.StatusOK, toAgentResponse(updated))
}

func (h *ControlPlaneHandler) DeleteAgent(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "agent id must be a valid UUID")
		return
	}

	ctx := r.Context()
	if err := h.store.DeleteAgent(ctx, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "agent not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to delete agent")
		return
	}

	h.audit.Record(ctx, "agent.deleted", "owner", "agent", id, "success", nil)
	w.WriteHeader(http.StatusNoContent)
}

// ---------- 2. Background Tasks & Scheduler ----------

type BackgroundTaskResponse struct {
	ID             string          `json:"id"`
	Title          string          `json:"title"`
	TaskType       string          `json:"task_type"`
	Status         string          `json:"status"`
	ScheduleCron   *string         `json:"schedule_cron"`
	NextRunAt      *string         `json:"next_run_at"`
	RetryCount     int32           `json:"retry_count"`
	MaxRetries     int32           `json:"max_retries"`
	IdempotencyKey *string         `json:"idempotency_key"`
	OwnerAgentID   *string         `json:"owner_agent_id"`
	Payload        json.RawMessage `json:"payload"`
	Result         json.RawMessage `json:"result"`
	CreatedAt      string          `json:"created_at"`
	UpdatedAt      string          `json:"updated_at"`
}

type CreateTaskRequest struct {
	Title          string          `json:"title"`
	TaskType       string          `json:"task_type"`
	ScheduleCron   *string         `json:"schedule_cron"`
	NextRunAt      *string         `json:"next_run_at"`
	MaxRetries     *int32          `json:"max_retries"`
	IdempotencyKey *string         `json:"idempotency_key"`
	OwnerAgentID   *string         `json:"owner_agent_id"`
	Payload        json.RawMessage `json:"payload"`
}

type UpdateTaskRequest struct {
	Title        *string         `json:"title"`
	TaskType     *string         `json:"task_type"`
	Status       *string         `json:"status"`
	ScheduleCron OptionalString  `json:"schedule_cron"`
	NextRunAt    OptionalString  `json:"next_run_at"`
	MaxRetries   *int32          `json:"max_retries"`
	Payload      json.RawMessage `json:"payload"`
	Result       json.RawMessage `json:"result"`
}

func (h *ControlPlaneHandler) ListTasks(w http.ResponseWriter, r *http.Request) {
	statusFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	if statusFilter != "" && !isValidTaskStatus(statusFilter) {
		writeError(w, http.StatusBadRequest, "validation_error", "invalid task status filter")
		return
	}
	limit, offset, ok := parsePagination(w, r)
	if !ok {
		return
	}

	ctx := r.Context()
	rows, err := h.store.ListBackgroundTasks(ctx, statusFilter, int32(limit), int32(offset))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to list tasks")
		return
	}
	items := make([]BackgroundTaskResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toBackgroundTaskResponse(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"limit":  limit,
		"offset": offset,
	})
}

func (h *ControlPlaneHandler) CreateTask(w http.ResponseWriter, r *http.Request) {
	var req CreateTaskRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || utf8.RuneCountInString(title) > 160 {
		writeError(w, http.StatusBadRequest, "validation_error", "title is required and must be at most 160 characters")
		return
	}
	taskType := strings.TrimSpace(req.TaskType)
	if taskType == "" || utf8.RuneCountInString(taskType) > 64 {
		writeError(w, http.StatusBadRequest, "validation_error", "task_type is required and must be at most 64 characters")
		return
	}

	var scheduleCron *string
	if req.ScheduleCron != nil && strings.TrimSpace(*req.ScheduleCron) != "" {
		s := strings.TrimSpace(*req.ScheduleCron)
		if len(s) > 64 {
			writeError(w, http.StatusBadRequest, "validation_error", "schedule_cron must be at most 64 characters")
			return
		}
		scheduleCron = &s
	}

	var nextRun *time.Time
	if req.NextRunAt != nil && strings.TrimSpace(*req.NextRunAt) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*req.NextRunAt))
		if err != nil {
			writeError(w, http.StatusBadRequest, "validation_error", "next_run_at must be a valid RFC3339 timestamp")
			return
		}
		utc := parsed.UTC()
		nextRun = &utc
	}

	maxRetries := int32(3)
	if req.MaxRetries != nil {
		if *req.MaxRetries < 0 || *req.MaxRetries > 20 {
			writeError(w, http.StatusBadRequest, "validation_error", "max_retries must be between 0 and 20")
			return
		}
		maxRetries = *req.MaxRetries
	}

	var idemKey *string
	if req.IdempotencyKey != nil && strings.TrimSpace(*req.IdempotencyKey) != "" {
		k := strings.TrimSpace(*req.IdempotencyKey)
		if len(k) > 128 {
			writeError(w, http.StatusBadRequest, "validation_error", "idempotency_key must be at most 128 characters")
			return
		}
		idemKey = &k
	}

	var ownerAgentID *string
	if req.OwnerAgentID != nil && strings.TrimSpace(*req.OwnerAgentID) != "" {
		trimmed := strings.TrimSpace(*req.OwnerAgentID)
		if _, err := store.ParseUUID(trimmed); err != nil {
			writeError(w, http.StatusBadRequest, "validation_error", "owner_agent_id must be a valid UUID")
			return
		}
		ownerAgentID = &trimmed
	}

	payloadJSON := []byte("{}")
	if len(req.Payload) > 0 {
		if !isJSONObject(req.Payload) {
			writeError(w, http.StatusBadRequest, "validation_error", "payload must be a JSON object")
			return
		}
		payloadJSON = req.Payload
	}

	ctx := r.Context()
	created, err := h.store.CreateBackgroundTask(ctx, store.CreateBackgroundTaskInput{
		Title:          title,
		TaskType:       taskType,
		Status:         "queued",
		ScheduleCron:   scheduleCron,
		NextRunAt:      nextRun,
		RetryCount:     0,
		MaxRetries:     maxRetries,
		IdempotencyKey: idemKey,
		OwnerAgentID:   ownerAgentID,
		PayloadJSON:    payloadJSON,
		ResultJSON:     []byte("{}"),
		Now:            h.now().UTC(),
	})
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "conflict", "a task with that idempotency_key already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to create task")
		return
	}

	h.audit.Record(ctx, "task.created", "owner", "background_task", created.ID, "success", map[string]any{
		"task_type": created.TaskType,
		"status":    created.Status,
	})
	writeJSON(w, http.StatusCreated, toBackgroundTaskResponse(created))
}

func (h *ControlPlaneHandler) UpdateTask(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "task id must be a valid UUID")
		return
	}
	var req UpdateTaskRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	ctx := r.Context()
	existing, err := h.store.GetBackgroundTaskByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "task not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load task")
		return
	}

	title := existing.Title
	if req.Title != nil {
		title = strings.TrimSpace(*req.Title)
		if title == "" || utf8.RuneCountInString(title) > 160 {
			writeError(w, http.StatusBadRequest, "validation_error", "title must be between 1 and 160 characters")
			return
		}
	}
	taskType := existing.TaskType
	if req.TaskType != nil {
		taskType = strings.TrimSpace(*req.TaskType)
		if taskType == "" || utf8.RuneCountInString(taskType) > 64 {
			writeError(w, http.StatusBadRequest, "validation_error", "invalid task_type")
			return
		}
	}
	status := existing.Status
	if req.Status != nil {
		status = strings.ToLower(strings.TrimSpace(*req.Status))
		if !isValidTaskStatus(status) {
			writeError(w, http.StatusBadRequest, "validation_error", "invalid status")
			return
		}
	}
	scheduleCron := existing.ScheduleCron
	if req.ScheduleCron.Set {
		if req.ScheduleCron.Value == nil || strings.TrimSpace(*req.ScheduleCron.Value) == "" {
			scheduleCron = nil
		} else {
			s := strings.TrimSpace(*req.ScheduleCron.Value)
			scheduleCron = &s
		}
	}
	nextRun := existing.NextRunAt
	if req.NextRunAt.Set {
		if req.NextRunAt.Value == nil || strings.TrimSpace(*req.NextRunAt.Value) == "" {
			nextRun = nil
		} else {
			parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*req.NextRunAt.Value))
			if err != nil {
				writeError(w, http.StatusBadRequest, "validation_error", "next_run_at must be a valid RFC3339 timestamp")
				return
			}
			utc := parsed.UTC()
			nextRun = &utc
		}
	}
	maxRetries := existing.MaxRetries
	if req.MaxRetries != nil {
		if *req.MaxRetries < 0 || *req.MaxRetries > 20 {
			writeError(w, http.StatusBadRequest, "validation_error", "max_retries must be between 0 and 20")
			return
		}
		maxRetries = *req.MaxRetries
	}
	payloadJSON := existing.PayloadJSON
	if len(req.Payload) > 0 {
		if !isJSONObject(req.Payload) {
			writeError(w, http.StatusBadRequest, "validation_error", "payload must be a JSON object")
			return
		}
		payloadJSON = req.Payload
	}
	resultJSON := existing.ResultJSON
	if len(req.Result) > 0 {
		if !isJSONObject(req.Result) {
			writeError(w, http.StatusBadRequest, "validation_error", "result must be a JSON object")
			return
		}
		resultJSON = req.Result
	}

	updated, err := h.store.UpdateBackgroundTask(ctx, store.UpdateBackgroundTaskInput{
		ID:           existing.ID,
		Title:        title,
		TaskType:     taskType,
		Status:       status,
		ScheduleCron: scheduleCron,
		NextRunAt:    nextRun,
		RetryCount:   existing.RetryCount,
		MaxRetries:   maxRetries,
		OwnerAgentID: existing.OwnerAgentID,
		PayloadJSON:  payloadJSON,
		ResultJSON:   resultJSON,
		Now:          h.now().UTC(),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update task")
		return
	}

	h.audit.Record(ctx, "task.updated", "owner", "background_task", updated.ID, "success", map[string]any{
		"status": updated.Status,
	})
	writeJSON(w, http.StatusOK, toBackgroundTaskResponse(updated))
}

func (h *ControlPlaneHandler) RetryTask(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "task id must be a valid UUID")
		return
	}
	ctx := r.Context()
	existing, err := h.store.GetBackgroundTaskByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "task not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load task")
		return
	}

	if existing.RetryCount >= existing.MaxRetries {
		writeError(w, http.StatusConflict, "max_retries_exceeded", "task has reached its max_retries budget")
		return
	}

	updated, err := h.store.UpdateBackgroundTask(ctx, store.UpdateBackgroundTaskInput{
		ID:           existing.ID,
		Title:        existing.Title,
		TaskType:     existing.TaskType,
		Status:       "queued",
		ScheduleCron: existing.ScheduleCron,
		NextRunAt:    existing.NextRunAt,
		RetryCount:   existing.RetryCount + 1,
		MaxRetries:   existing.MaxRetries,
		OwnerAgentID: existing.OwnerAgentID,
		PayloadJSON:  existing.PayloadJSON,
		ResultJSON:   existing.ResultJSON,
		Now:          h.now().UTC(),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to retry task")
		return
	}

	h.audit.Record(ctx, "task.retried", "owner", "background_task", updated.ID, "success", map[string]any{
		"retry_count": updated.RetryCount,
	})
	writeJSON(w, http.StatusOK, toBackgroundTaskResponse(updated))
}

func (h *ControlPlaneHandler) CancelTask(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "task id must be a valid UUID")
		return
	}
	ctx := r.Context()
	existing, err := h.store.GetBackgroundTaskByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "task not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load task")
		return
	}

	updated, err := h.store.UpdateBackgroundTask(ctx, store.UpdateBackgroundTaskInput{
		ID:           existing.ID,
		Title:        existing.Title,
		TaskType:     existing.TaskType,
		Status:       "cancelled",
		ScheduleCron: existing.ScheduleCron,
		NextRunAt:    existing.NextRunAt,
		RetryCount:   existing.RetryCount,
		MaxRetries:   existing.MaxRetries,
		OwnerAgentID: existing.OwnerAgentID,
		PayloadJSON:  existing.PayloadJSON,
		ResultJSON:   existing.ResultJSON,
		Now:          h.now().UTC(),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to cancel task")
		return
	}

	h.audit.Record(ctx, "task.cancelled", "owner", "background_task", updated.ID, "success", nil)
	writeJSON(w, http.StatusOK, toBackgroundTaskResponse(updated))
}

// ---------- 3. Tools, Skills, Plugins & MCP ----------

type ToolIntegrationResponse struct {
	ID                  string   `json:"id"`
	Name                string   `json:"name"`
	Kind                string   `json:"kind"`
	VersionPin          string   `json:"version_pin"`
	CompatibilityStatus string   `json:"compatibility_status"`
	RiskClass           string   `json:"risk_class"`
	PermissionScopes    []string `json:"permission_scopes"`
	IsEnabled           bool     `json:"is_enabled"`
	RevokedAt           *string  `json:"revoked_at"`
	CreatedAt           string   `json:"created_at"`
	UpdatedAt           string   `json:"updated_at"`
}

type CreateToolRequest struct {
	Name                string   `json:"name"`
	Kind                string   `json:"kind"`
	VersionPin          string   `json:"version_pin"`
	CompatibilityStatus string   `json:"compatibility_status"`
	RiskClass           string   `json:"risk_class"`
	PermissionScopes    []string `json:"permission_scopes"`
	IsEnabled           bool     `json:"is_enabled"`
}

type UpdateToolRequest struct {
	Name                *string   `json:"name"`
	Kind                *string   `json:"kind"`
	VersionPin          *string   `json:"version_pin"`
	CompatibilityStatus *string   `json:"compatibility_status"`
	RiskClass           *string   `json:"risk_class"`
	PermissionScopes    *[]string `json:"permission_scopes"`
	IsEnabled           *bool     `json:"is_enabled"`
}

func (h *ControlPlaneHandler) ListTools(w http.ResponseWriter, r *http.Request) {
	kindFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind")))
	if kindFilter != "" && !isValidToolKind(kindFilter) {
		writeError(w, http.StatusBadRequest, "validation_error", "kind must be tool, skill, plugin, or mcp")
		return
	}
	ctx := r.Context()
	rows, err := h.store.ListToolIntegrations(ctx, kindFilter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to list tool integrations")
		return
	}
	items := make([]ToolIntegrationResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toToolIntegrationResponse(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *ControlPlaneHandler) CreateTool(w http.ResponseWriter, r *http.Request) {
	var req CreateToolRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > 120 {
		writeError(w, http.StatusBadRequest, "validation_error", "name is required and must be at most 120 characters")
		return
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if !isValidToolKind(kind) {
		writeError(w, http.StatusBadRequest, "validation_error", "kind must be tool, skill, plugin, or mcp")
		return
	}
	versionPin := strings.TrimSpace(req.VersionPin)
	if versionPin == "" || utf8.RuneCountInString(versionPin) > 64 {
		writeError(w, http.StatusBadRequest, "validation_error", "version_pin is required and must be at most 64 characters")
		return
	}
	compat := strings.ToLower(strings.TrimSpace(req.CompatibilityStatus))
	if compat == "" {
		compat = "compatible"
	}
	if compat != "compatible" && compat != "needs_review" && compat != "incompatible" {
		writeError(w, http.StatusBadRequest, "validation_error", "invalid compatibility_status")
		return
	}
	risk := strings.ToLower(strings.TrimSpace(req.RiskClass))
	if !isValidRiskClass(risk) {
		writeError(w, http.StatusBadRequest, "validation_error", "risk_class must be low, medium, high, or critical")
		return
	}
	scopes, errMsg := validateStringSlice(req.PermissionScopes, "permission_scopes")
	if errMsg != "" {
		writeError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}
	scopesJSON, _ := json.Marshal(scopes)

	ctx := r.Context()
	created, err := h.store.CreateToolIntegration(ctx, store.CreateToolIntegrationInput{
		Name:                 name,
		Kind:                 kind,
		VersionPin:           versionPin,
		CompatibilityStatus:  compat,
		RiskClass:            risk,
		PermissionScopesJSON: scopesJSON,
		IsEnabled:            req.IsEnabled,
		RevokedAt:            nil,
		Now:                  h.now().UTC(),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to register tool integration")
		return
	}

	h.audit.Record(ctx, "tool.registered", "owner", "tool_integration", created.ID, "success", map[string]any{
		"name":       created.Name,
		"kind":       created.Kind,
		"risk_class": created.RiskClass,
		"is_enabled": created.IsEnabled,
	})
	writeJSON(w, http.StatusCreated, toToolIntegrationResponse(created))
}

func (h *ControlPlaneHandler) UpdateTool(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "tool id must be a valid UUID")
		return
	}
	var req UpdateToolRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	ctx := r.Context()
	existing, err := h.store.GetToolIntegrationByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "tool integration not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load tool integration")
		return
	}

	name := existing.Name
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
		if name == "" || utf8.RuneCountInString(name) > 120 {
			writeError(w, http.StatusBadRequest, "validation_error", "invalid name")
			return
		}
	}
	kind := existing.Kind
	if req.Kind != nil {
		kind = strings.ToLower(strings.TrimSpace(*req.Kind))
		if !isValidToolKind(kind) {
			writeError(w, http.StatusBadRequest, "validation_error", "invalid kind")
			return
		}
	}
	versionPin := existing.VersionPin
	if req.VersionPin != nil {
		versionPin = strings.TrimSpace(*req.VersionPin)
		if versionPin == "" || utf8.RuneCountInString(versionPin) > 64 {
			writeError(w, http.StatusBadRequest, "validation_error", "invalid version_pin")
			return
		}
	}
	compat := existing.CompatibilityStatus
	if req.CompatibilityStatus != nil {
		compat = strings.ToLower(strings.TrimSpace(*req.CompatibilityStatus))
		if compat != "compatible" && compat != "needs_review" && compat != "incompatible" {
			writeError(w, http.StatusBadRequest, "validation_error", "invalid compatibility_status")
			return
		}
	}
	risk := existing.RiskClass
	if req.RiskClass != nil {
		risk = strings.ToLower(strings.TrimSpace(*req.RiskClass))
		if !isValidRiskClass(risk) {
			writeError(w, http.StatusBadRequest, "validation_error", "invalid risk_class")
			return
		}
	}
	scopesJSON := existing.PermissionScopesJSON
	if req.PermissionScopes != nil {
		cleaned, errMsg := validateStringSlice(*req.PermissionScopes, "permission_scopes")
		if errMsg != "" {
			writeError(w, http.StatusBadRequest, "validation_error", errMsg)
			return
		}
		scopesJSON, _ = json.Marshal(cleaned)
	}
	isEnabled := existing.IsEnabled
	revokedAt := existing.RevokedAt
	if req.IsEnabled != nil {
		isEnabled = *req.IsEnabled
		if isEnabled {
			revokedAt = nil
		}
	}

	updated, err := h.store.UpdateToolIntegration(ctx, store.UpdateToolIntegrationInput{
		ID:                   existing.ID,
		Name:                 name,
		Kind:                 kind,
		VersionPin:           versionPin,
		CompatibilityStatus:  compat,
		RiskClass:            risk,
		PermissionScopesJSON: scopesJSON,
		IsEnabled:            isEnabled,
		RevokedAt:            revokedAt,
		Now:                  h.now().UTC(),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update tool integration")
		return
	}

	h.audit.Record(ctx, "tool.updated", "owner", "tool_integration", updated.ID, "success", map[string]any{
		"name":       updated.Name,
		"is_enabled": updated.IsEnabled,
	})
	writeJSON(w, http.StatusOK, toToolIntegrationResponse(updated))
}

func (h *ControlPlaneHandler) RevokeTool(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "tool id must be a valid UUID")
		return
	}

	ctx := r.Context()
	revoked, err := h.store.RevokeToolIntegration(ctx, id, h.now().UTC())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "tool integration not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to revoke tool integration")
		return
	}

	h.audit.Record(ctx, "tool.revoked", "owner", "tool_integration", revoked.ID, "success", map[string]any{
		"name": revoked.Name,
		"kind": revoked.Kind,
	})
	writeJSON(w, http.StatusOK, toToolIntegrationResponse(revoked))
}

// ---------- 4. Platforms & Smart Home ----------

type PlatformChannelResponse struct {
	ID                    string          `json:"id"`
	Platform              string          `json:"platform"`
	DisplayName           string          `json:"display_name"`
	Status                string          `json:"status"`
	OwnerIdentityMapped   bool            `json:"owner_identity_mapped"`
	SafetyConfirmRequired bool            `json:"safety_confirm_required"`
	RateLimitRPM          int32           `json:"rate_limit_rpm"`
	Config                json.RawMessage `json:"config"`
	UpdatedAt             string          `json:"updated_at"`
}

type UpdatePlatformRequest struct {
	DisplayName           *string         `json:"display_name"`
	Status                *string         `json:"status"`
	OwnerIdentityMapped   *bool           `json:"owner_identity_mapped"`
	SafetyConfirmRequired *bool           `json:"safety_confirm_required"`
	RateLimitRPM          *int32          `json:"rate_limit_rpm"`
	Config                json.RawMessage `json:"config"`
}

func (h *ControlPlaneHandler) ListPlatforms(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := h.store.ListPlatformChannels(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to list platform channels")
		return
	}
	if len(rows) == 0 {
		_ = h.store.EnsureWave2ADefaults(ctx, h.now().UTC())
		rows, err = h.store.ListPlatformChannels(ctx)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "unable to list platform channels")
			return
		}
	}

	items := make([]PlatformChannelResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toPlatformChannelResponse(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *ControlPlaneHandler) UpdatePlatform(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "platform id must be a valid UUID")
		return
	}
	var req UpdatePlatformRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	ctx := r.Context()
	existing, err := h.store.GetPlatformChannelByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "platform channel not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load platform channel")
		return
	}

	displayName := existing.DisplayName
	if req.DisplayName != nil {
		displayName = strings.TrimSpace(*req.DisplayName)
		if displayName == "" || utf8.RuneCountInString(displayName) > 120 {
			writeError(w, http.StatusBadRequest, "validation_error", "display_name must be between 1 and 120 characters")
			return
		}
	}
	status := existing.Status
	if req.Status != nil {
		status = strings.ToLower(strings.TrimSpace(*req.Status))
		if status != "active" && status != "configured" && status != "disabled" && status != "not_connected" {
			writeError(w, http.StatusBadRequest, "validation_error", "status must be active, configured, disabled, or not_connected")
			return
		}
	}
	ownerMapped := existing.OwnerIdentityMapped
	if req.OwnerIdentityMapped != nil {
		ownerMapped = *req.OwnerIdentityMapped
	}
	safetyConfirm := existing.SafetyConfirmRequired
	if req.SafetyConfirmRequired != nil {
		safetyConfirm = *req.SafetyConfirmRequired
	}
	rateLimit := existing.RateLimitRPM
	if req.RateLimitRPM != nil {
		if *req.RateLimitRPM < 1 || *req.RateLimitRPM > 1000 {
			writeError(w, http.StatusBadRequest, "validation_error", "rate_limit_rpm must be between 1 and 1000")
			return
		}
		rateLimit = *req.RateLimitRPM
	}
	configJSON := existing.ConfigJSON
	if len(req.Config) > 0 {
		if !isJSONObject(req.Config) {
			writeError(w, http.StatusBadRequest, "validation_error", "config must be a JSON object")
			return
		}
		if containsSecretKeyInJSON(req.Config) {
			writeError(w, http.StatusBadRequest, "secret_not_allowed_in_config", "raw secrets, tokens, passwords, or API keys are forbidden in plain platform config")
			return
		}
		configJSON = req.Config
	}

	updated, err := h.store.UpdatePlatformChannel(ctx, store.UpdatePlatformChannelInput{
		ID:                    existing.ID,
		DisplayName:           displayName,
		Status:                status,
		OwnerIdentityMapped:   ownerMapped,
		SafetyConfirmRequired: safetyConfirm,
		RateLimitRPM:          rateLimit,
		ConfigJSON:            configJSON,
		Now:                   h.now().UTC(),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update platform channel")
		return
	}

	h.audit.Record(ctx, "platform.updated", "owner", "platform_channel", updated.ID, "success", map[string]any{
		"platform":                updated.Platform,
		"status":                  updated.Status,
		"safety_confirm_required": updated.SafetyConfirmRequired,
		"rate_limit_rpm":          updated.RateLimitRPM,
	})
	writeJSON(w, http.StatusOK, toPlatformChannelResponse(updated))
}

// ---------- 5. Approval Center ----------

type ApprovalRequestResponse struct {
	ID            string  `json:"id"`
	RequesterType string  `json:"requester_type"`
	RequesterName string  `json:"requester_name"`
	ActionSummary string  `json:"action_summary"`
	Target        string  `json:"target"`
	RiskClass     string  `json:"risk_class"`
	Reason        string  `json:"reason"`
	Status        string  `json:"status"`
	DecidedAt     *string `json:"decided_at"`
	CreatedAt     string  `json:"created_at"`
}

type CreateApprovalRequest struct {
	RequesterType string `json:"requester_type"`
	RequesterName string `json:"requester_name"`
	ActionSummary string `json:"action_summary"`
	Target        string `json:"target"`
	RiskClass     string `json:"risk_class"`
	Reason        string `json:"reason"`
}

func (h *ControlPlaneHandler) ListApprovals(w http.ResponseWriter, r *http.Request) {
	statusFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	if statusFilter != "" && statusFilter != "pending" && statusFilter != "approved" && statusFilter != "denied" {
		writeError(w, http.StatusBadRequest, "validation_error", "status must be pending, approved, or denied")
		return
	}
	limit, offset, ok := parsePagination(w, r)
	if !ok {
		return
	}

	ctx := r.Context()
	rows, err := h.store.ListApprovalRequests(ctx, statusFilter, int32(limit), int32(offset))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to list approval requests")
		return
	}
	items := make([]ApprovalRequestResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toApprovalRequestResponse(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"limit":  limit,
		"offset": offset,
	})
}

func (h *ControlPlaneHandler) CreateApproval(w http.ResponseWriter, r *http.Request) {
	var req CreateApprovalRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}
	reqType := strings.TrimSpace(req.RequesterType)
	reqName := strings.TrimSpace(req.RequesterName)
	actionSummary := strings.TrimSpace(req.ActionSummary)
	target := strings.TrimSpace(req.Target)
	risk := strings.ToLower(strings.TrimSpace(req.RiskClass))
	reason := strings.TrimSpace(req.Reason)

	if reqType == "" || utf8.RuneCountInString(reqType) > 64 {
		writeError(w, http.StatusBadRequest, "validation_error", "requester_type is required")
		return
	}
	if reqName == "" || utf8.RuneCountInString(reqName) > 120 {
		writeError(w, http.StatusBadRequest, "validation_error", "requester_name is required")
		return
	}
	if actionSummary == "" || utf8.RuneCountInString(actionSummary) > 300 {
		writeError(w, http.StatusBadRequest, "validation_error", "action_summary is required")
		return
	}
	if target == "" || utf8.RuneCountInString(target) > 240 {
		writeError(w, http.StatusBadRequest, "validation_error", "target is required")
		return
	}
	if !isValidRiskClass(risk) {
		writeError(w, http.StatusBadRequest, "validation_error", "risk_class must be low, medium, high, or critical")
		return
	}
	if utf8.RuneCountInString(reason) > 600 {
		writeError(w, http.StatusBadRequest, "validation_error", "reason must be at most 600 characters")
		return
	}

	ctx := r.Context()
	created, err := h.store.CreateApprovalRequest(ctx, store.CreateApprovalRequestInput{
		RequesterType: reqType,
		RequesterName: reqName,
		ActionSummary: actionSummary,
		Target:        target,
		RiskClass:     risk,
		Reason:        reason,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to create approval request")
		return
	}

	h.audit.Record(ctx, "approval.requested", "owner", "approval_request", created.ID, "success", map[string]any{
		"requester_type": created.RequesterType,
		"risk_class":     created.RiskClass,
	})
	writeJSON(w, http.StatusCreated, toApprovalRequestResponse(created))
}

func (h *ControlPlaneHandler) ApproveRequest(w http.ResponseWriter, r *http.Request) {
	h.decideApproval(w, r, "approved")
}

func (h *ControlPlaneHandler) DenyRequest(w http.ResponseWriter, r *http.Request) {
	h.decideApproval(w, r, "denied")
}

func (h *ControlPlaneHandler) decideApproval(w http.ResponseWriter, r *http.Request, decision string) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "approval id must be a valid UUID")
		return
	}

	ctx := r.Context()
	updated, err := h.store.DecideApprovalRequest(ctx, id, decision, h.now().UTC())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			if existing, getErr := h.store.GetApprovalRequestByID(ctx, id); getErr == nil && existing.Status != "pending" {
				writeError(w, http.StatusConflict, "already_decided", "approval request has already been decided")
				return
			}
			writeError(w, http.StatusNotFound, "not_found", "approval request not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to decide approval request")
		return
	}

	h.audit.Record(ctx, "approval."+decision, "owner", "approval_request", updated.ID, "success", map[string]any{
		"risk_class": updated.RiskClass,
		"status":     updated.Status,
	})
	writeJSON(w, http.StatusOK, toApprovalRequestResponse(updated))
}

// Validation & mapping helpers

func isValidAgentStatus(s string) bool {
	switch s {
	case "registered", "enabled", "running", "paused", "completed", "archived":
		return true
	default:
		return false
	}
}

func isValidTaskStatus(s string) bool {
	switch s {
	case "queued", "running", "completed", "failed", "cancelled":
		return true
	default:
		return false
	}
}

func isValidToolKind(s string) bool {
	switch s {
	case "tool", "skill", "plugin", "mcp":
		return true
	default:
		return false
	}
}

func isValidRiskClass(s string) bool {
	switch s {
	case "low", "medium", "high", "critical":
		return true
	default:
		return false
	}
}

func containsSecretKeyInJSON(raw json.RawMessage) bool {
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return false
	}
	return hasForbiddenSecretKey(obj)
}

func hasForbiddenSecretKey(obj map[string]any) bool {
	for k, v := range obj {
		lower := strings.ToLower(strings.TrimSpace(k))
		if strings.Contains(lower, "secret") ||
			strings.Contains(lower, "token") ||
			strings.Contains(lower, "password") ||
			strings.Contains(lower, "api_key") ||
			strings.Contains(lower, "apikey") ||
			strings.Contains(lower, "private_key") {
			return true
		}
		if nested, ok := v.(map[string]any); ok {
			if hasForbiddenSecretKey(nested) {
				return true
			}
		}
		if strVal, ok := v.(string); ok && containsLikelySecret(strVal) {
			return true
		}
	}
	return false
}

func toAgentResponse(a store.Agent) AgentResponse {
	return AgentResponse{
		ID:               a.ID,
		Slug:             a.Slug,
		Name:             a.Name,
		Kind:             a.Kind,
		ParentAgentID:    a.ParentAgentID,
		Purpose:          a.Purpose,
		Status:           a.Status,
		AllowedScopes:    parseJSONStringSlice(a.AllowedScopesJSON),
		TokenQuota:       a.TokenQuota,
		TokensUsed:       a.TokensUsed,
		TimeQuotaSeconds: a.TimeQuotaSeconds,
		CreatedAt:        a.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:        a.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func toBackgroundTaskResponse(t store.BackgroundTask) BackgroundTaskResponse {
	var nextRun *string
	if t.NextRunAt != nil {
		s := t.NextRunAt.UTC().Format(time.RFC3339)
		nextRun = &s
	}
	payload := t.PayloadJSON
	if len(payload) == 0 || !json.Valid(payload) {
		payload = []byte("{}")
	}
	result := t.ResultJSON
	if len(result) == 0 || !json.Valid(result) {
		result = []byte("{}")
	}
	return BackgroundTaskResponse{
		ID:             t.ID,
		Title:          t.Title,
		TaskType:       t.TaskType,
		Status:         t.Status,
		ScheduleCron:   t.ScheduleCron,
		NextRunAt:      nextRun,
		RetryCount:     t.RetryCount,
		MaxRetries:     t.MaxRetries,
		IdempotencyKey: t.IdempotencyKey,
		OwnerAgentID:   t.OwnerAgentID,
		Payload:        json.RawMessage(payload),
		Result:         json.RawMessage(result),
		CreatedAt:      t.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:      t.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func toToolIntegrationResponse(t store.ToolIntegration) ToolIntegrationResponse {
	var revoked *string
	if t.RevokedAt != nil {
		s := t.RevokedAt.UTC().Format(time.RFC3339)
		revoked = &s
	}
	return ToolIntegrationResponse{
		ID:                  t.ID,
		Name:                t.Name,
		Kind:                t.Kind,
		VersionPin:          t.VersionPin,
		CompatibilityStatus: t.CompatibilityStatus,
		RiskClass:           t.RiskClass,
		PermissionScopes:    parseJSONStringSlice(t.PermissionScopesJSON),
		IsEnabled:           t.IsEnabled,
		RevokedAt:           revoked,
		CreatedAt:           t.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:           t.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func toPlatformChannelResponse(p store.PlatformChannel) PlatformChannelResponse {
	cfg := p.ConfigJSON
	if len(cfg) == 0 || !json.Valid(cfg) {
		cfg = []byte("{}")
	}
	return PlatformChannelResponse{
		ID:                    p.ID,
		Platform:              p.Platform,
		DisplayName:           p.DisplayName,
		Status:                p.Status,
		OwnerIdentityMapped:   p.OwnerIdentityMapped,
		SafetyConfirmRequired: p.SafetyConfirmRequired,
		RateLimitRPM:          p.RateLimitRPM,
		Config:                json.RawMessage(cfg),
		UpdatedAt:             p.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func toApprovalRequestResponse(a store.ApprovalRequest) ApprovalRequestResponse {
	var decided *string
	if a.DecidedAt != nil {
		s := a.DecidedAt.UTC().Format(time.RFC3339)
		decided = &s
	}
	return ApprovalRequestResponse{
		ID:            a.ID,
		RequesterType: a.RequesterType,
		RequesterName: a.RequesterName,
		ActionSummary: a.ActionSummary,
		Target:        a.Target,
		RiskClass:     a.RiskClass,
		Reason:        a.Reason,
		Status:        a.Status,
		DecidedAt:     decided,
		CreatedAt:     a.CreatedAt.UTC().Format(time.RFC3339),
	}
}
