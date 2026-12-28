package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"fala/core/internal/companion"
	"fala/core/internal/personality"
	"fala/core/internal/store"
)

const (
	maxActivityTitleRunes      = 160
	maxActivityNotesRunes      = 1000
	maxContextEventTypeRunes   = 80
	maxContextSubjectRunes     = 240
	maxContextScopeRunes       = 120
	maxInitiativeDedupRunes    = 120
	maxInitiativeMessageRunes  = 1000
	initiativeDedupWindowHours = 24
)

// ActivityContextResponse is the external DTO for activity_contexts (§6.2).
type ActivityContextResponse struct {
	ID             string   `json:"id"`
	ActivityType   string   `json:"activity_type"`
	Title          string   `json:"title"`
	Status         string   `json:"status"`
	ConversationID *string  `json:"conversation_id"`
	Notes          string   `json:"notes"`
	Milestones     []string `json:"milestones"`
	StartedAt      string   `json:"started_at"`
	EndedAt        *string  `json:"ended_at"`
	UpdatedAt      string   `json:"updated_at"`
}

// CreateActivityContextRequest is accepted by POST /api/v1/companion/activities.
type CreateActivityContextRequest struct {
	ActivityType   string   `json:"activity_type"`
	Title          string   `json:"title"`
	Status         string   `json:"status"`
	ConversationID *string  `json:"conversation_id"`
	Notes          string   `json:"notes"`
	Milestones     []string `json:"milestones"`
}

// UpdateActivityContextRequest is accepted by PATCH /api/v1/companion/activities/{id}.
type UpdateActivityContextRequest struct {
	ActivityType   *string        `json:"activity_type"`
	Title          *string        `json:"title"`
	Status         *string        `json:"status"`
	ConversationID OptionalString `json:"conversation_id"`
	Notes          *string        `json:"notes"`
	Milestones     *[]string      `json:"milestones"`
}

// ContextEventResponse is the external DTO for normalized context_events (§8.2).
type ContextEventResponse struct {
	ID              string          `json:"id"`
	Source          string          `json:"source"`
	EventType       string          `json:"event_type"`
	Subject         string          `json:"subject"`
	Reliability     string          `json:"reliability"`
	PermissionScope string          `json:"permission_scope"`
	Data            json.RawMessage `json:"data"`
	CreatedAt       string          `json:"created_at"`
}

// CreateContextEventRequest is accepted by POST /api/v1/companion/context-events.
type CreateContextEventRequest struct {
	Source          string          `json:"source"`
	EventType       string          `json:"event_type"`
	Subject         string          `json:"subject"`
	Reliability     string          `json:"reliability"`
	PermissionScope string          `json:"permission_scope"`
	Data            json.RawMessage `json:"data"`
}

// InitiativePolicyResponse is the external DTO for initiative_policies ('default').
type InitiativePolicyResponse struct {
	ID                 string  `json:"id"`
	ProactiveEnabled   bool    `json:"proactive_enabled"`
	Level              string  `json:"level"`
	OwnerAvailability  string  `json:"owner_availability"`
	QuietHoursEnabled  bool    `json:"quiet_hours_enabled"`
	QuietHoursStart    string  `json:"quiet_hours_start"`
	QuietHoursEnd      string  `json:"quiet_hours_end"`
	Timezone           string  `json:"timezone"`
	MinIntervalMinutes int32   `json:"min_interval_minutes"`
	MaxPerDay          int32   `json:"max_per_day"`
	MuteUntil          *string `json:"mute_until"`
	UpdatedAt          string  `json:"updated_at"`
}

// PatchInitiativePolicyRequest is accepted by PATCH /api/v1/companion/initiative/policy.
type PatchInitiativePolicyRequest struct {
	ProactiveEnabled   *bool          `json:"proactive_enabled"`
	Level              *string        `json:"level"`
	OwnerAvailability  *string        `json:"owner_availability"`
	QuietHoursEnabled  *bool          `json:"quiet_hours_enabled"`
	QuietHoursStart    *string        `json:"quiet_hours_start"`
	QuietHoursEnd      *string        `json:"quiet_hours_end"`
	Timezone           *string        `json:"timezone"`
	MinIntervalMinutes *int32         `json:"min_interval_minutes"`
	MaxPerDay          *int32         `json:"max_per_day"`
	MuteUntil          OptionalString `json:"mute_until"`
}

// InitiativeEventResponse is the external DTO for initiative_events.
type InitiativeEventResponse struct {
	ID               string  `json:"id"`
	SourceContextID  *string `json:"source_context_id"`
	Priority         string  `json:"priority"`
	Decision         string  `json:"decision"`
	Reason           string  `json:"reason"`
	DedupKey         string  `json:"dedup_key"`
	CandidateMessage string  `json:"candidate_message"`
	CreatedAt        string  `json:"created_at"`
}

// EvaluateInitiativeRequest is accepted by POST /api/v1/companion/initiative/evaluate.
type EvaluateInitiativeRequest struct {
	SourceContextID  *string `json:"source_context_id"`
	Priority         string  `json:"priority"`
	DedupKey         string  `json:"dedup_key"`
	CandidateMessage string  `json:"candidate_message"`
	Now              *string `json:"now"`
}

// EvaluateInitiativeResponse is returned by POST /api/v1/companion/initiative/evaluate.
type EvaluateInitiativeResponse struct {
	Decision string                  `json:"decision"`
	Stage    int                     `json:"stage"`
	Reason   string                  `json:"reason"`
	Event    InitiativeEventResponse `json:"event"`
}

// CompanionHandler serves /api/v1/companion/* endpoints.
type CompanionHandler struct {
	store  store.Store
	loader *personality.Loader
	audit  *AuditWriter
	now    func() time.Time
	log    *slog.Logger
}

// NewCompanionHandler constructs a CompanionHandler.
func NewCompanionHandler(
	st store.Store,
	loader *personality.Loader,
	audit *AuditWriter,
	log *slog.Logger,
) *CompanionHandler {
	return &CompanionHandler{
		store:  st,
		loader: loader,
		audit:  audit,
		now:    func() time.Time { return time.Now().UTC() },
		log:    log,
	}
}

// ListActivities handles GET /api/v1/companion/activities.
func (h *CompanionHandler) ListActivities(w http.ResponseWriter, r *http.Request) {
	statusFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	if statusFilter != "" && !isValidActivityStatus(statusFilter) {
		writeError(w, http.StatusBadRequest, "validation_error", "status must be active, paused, completed, or cancelled")
		return
	}
	limit, offset, ok := parsePagination(w, r)
	if !ok {
		return
	}

	ctx := r.Context()
	rows, err := h.store.ListActivityContexts(ctx, statusFilter, int32(limit), int32(offset))
	if err != nil {
		h.log.ErrorContext(ctx, "failed to list activity contexts")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to list activities")
		return
	}

	items := make([]ActivityContextResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toActivityContextResponse(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"limit":  limit,
		"offset": offset,
	})
}

// CreateActivity handles POST /api/v1/companion/activities.
func (h *CompanionHandler) CreateActivity(w http.ResponseWriter, r *http.Request) {
	var req CreateActivityContextRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	actType := strings.ToLower(strings.TrimSpace(req.ActivityType))
	if !isValidActivityType(actType) {
		writeError(w, http.StatusBadRequest, "validation_error", "activity_type must be working, studying, programming, researching, gaming, planning, organizing, or casual")
		return
	}

	title := strings.TrimSpace(req.Title)
	if title == "" || utf8.RuneCountInString(title) > maxActivityTitleRunes {
		writeError(w, http.StatusBadRequest, "validation_error", "title is required and must be at most 160 characters")
		return
	}

	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status == "" {
		status = "active"
	}
	if !isValidActivityStatus(status) {
		writeError(w, http.StatusBadRequest, "validation_error", "status must be active, paused, completed, or cancelled")
		return
	}

	notes := strings.TrimSpace(req.Notes)
	if utf8.RuneCountInString(notes) > maxActivityNotesRunes {
		writeError(w, http.StatusBadRequest, "validation_error", "notes must be at most 1000 characters")
		return
	}

	var convID *string
	if req.ConversationID != nil && strings.TrimSpace(*req.ConversationID) != "" {
		trimmed := strings.TrimSpace(*req.ConversationID)
		if _, err := store.ParseUUID(trimmed); err != nil {
			writeError(w, http.StatusBadRequest, "validation_error", "conversation_id must be a valid UUID")
			return
		}
		convID = &trimmed
	}

	milestones, errMsg := validateStringSlice(req.Milestones, "milestones")
	if errMsg != "" {
		writeError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}
	milestonesJSON, _ := json.Marshal(milestones)

	now := h.now().UTC()
	var endedAt *time.Time
	if status == "completed" || status == "cancelled" {
		endedAt = &now
	}

	ctx := r.Context()
	created, err := h.store.CreateActivityContext(ctx, store.CreateActivityContextInput{
		ActivityType:   actType,
		Title:          title,
		Status:         status,
		ConversationID: convID,
		Notes:          notes,
		MilestonesJSON: milestonesJSON,
		StartedAt:      now,
		EndedAt:        endedAt,
		Now:            now,
	})
	if err != nil {
		h.log.ErrorContext(ctx, "failed to create activity context")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to create activity context")
		return
	}

	h.audit.Record(ctx, "companion.activity.created", "owner", "activity_context", created.ID, "success", map[string]any{
		"activity_type": created.ActivityType,
		"status":        created.Status,
	})

	writeJSON(w, http.StatusCreated, toActivityContextResponse(created))
}

// UpdateActivity handles PATCH /api/v1/companion/activities/{id}.
func (h *CompanionHandler) UpdateActivity(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "activity id must be a valid UUID")
		return
	}

	var req UpdateActivityContextRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	ctx := r.Context()
	existing, err := h.store.GetActivityContextByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "activity context not found")
			return
		}
		h.log.ErrorContext(ctx, "failed to fetch activity context")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update activity context")
		return
	}

	actType := existing.ActivityType
	if req.ActivityType != nil {
		actType = strings.ToLower(strings.TrimSpace(*req.ActivityType))
		if !isValidActivityType(actType) {
			writeError(w, http.StatusBadRequest, "validation_error", "invalid activity_type")
			return
		}
	}

	title := existing.Title
	if req.Title != nil {
		title = strings.TrimSpace(*req.Title)
		if title == "" || utf8.RuneCountInString(title) > maxActivityTitleRunes {
			writeError(w, http.StatusBadRequest, "validation_error", "title must be between 1 and 160 characters")
			return
		}
	}

	status := existing.Status
	if req.Status != nil {
		status = strings.ToLower(strings.TrimSpace(*req.Status))
		if !isValidActivityStatus(status) {
			writeError(w, http.StatusBadRequest, "validation_error", "invalid status")
			return
		}
	}

	notes := existing.Notes
	if req.Notes != nil {
		notes = strings.TrimSpace(*req.Notes)
		if utf8.RuneCountInString(notes) > maxActivityNotesRunes {
			writeError(w, http.StatusBadRequest, "validation_error", "notes must be at most 1000 characters")
			return
		}
	}

	convID := existing.ConversationID
	if req.ConversationID.Set {
		if req.ConversationID.Value == nil || strings.TrimSpace(*req.ConversationID.Value) == "" {
			convID = nil
		} else {
			trimmed := strings.TrimSpace(*req.ConversationID.Value)
			if _, err := store.ParseUUID(trimmed); err != nil {
				writeError(w, http.StatusBadRequest, "validation_error", "conversation_id must be a valid UUID")
				return
			}
			convID = &trimmed
		}
	}

	milestonesJSON := existing.MilestonesJSON
	if req.Milestones != nil {
		cleaned, errMsg := validateStringSlice(*req.Milestones, "milestones")
		if errMsg != "" {
			writeError(w, http.StatusBadRequest, "validation_error", errMsg)
			return
		}
		milestonesJSON, _ = json.Marshal(cleaned)
	}

	now := h.now().UTC()
	endedAt := existing.EndedAt
	if status == "completed" || status == "cancelled" {
		if endedAt == nil {
			endedAt = &now
		}
	} else {
		endedAt = nil
	}

	updated, err := h.store.UpdateActivityContext(ctx, store.UpdateActivityContextInput{
		ID:             existing.ID,
		ActivityType:   actType,
		Title:          title,
		Status:         status,
		ConversationID: convID,
		Notes:          notes,
		MilestonesJSON: milestonesJSON,
		EndedAt:        endedAt,
		Now:            now,
	})
	if err != nil {
		h.log.ErrorContext(ctx, "failed to update activity context")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update activity context")
		return
	}

	h.audit.Record(ctx, "companion.activity.updated", "owner", "activity_context", updated.ID, "success", map[string]any{
		"activity_type": updated.ActivityType,
		"status":        updated.Status,
	})

	writeJSON(w, http.StatusOK, toActivityContextResponse(updated))
}

// DeleteActivity handles DELETE /api/v1/companion/activities/{id}.
func (h *CompanionHandler) DeleteActivity(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "activity id must be a valid UUID")
		return
	}

	ctx := r.Context()
	if err := h.store.DeleteActivityContext(ctx, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "activity context not found")
			return
		}
		h.log.ErrorContext(ctx, "failed to delete activity context")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to delete activity context")
		return
	}

	h.audit.Record(ctx, "companion.activity.deleted", "owner", "activity_context", id, "success", nil)
	w.WriteHeader(http.StatusNoContent)
}

// ListContextEvents handles GET /api/v1/companion/context-events.
func (h *CompanionHandler) ListContextEvents(w http.ResponseWriter, r *http.Request) {
	sourceFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("source")))
	if sourceFilter != "" && !isValidContextSource(sourceFilter) {
		writeError(w, http.StatusBadRequest, "validation_error", "invalid source filter")
		return
	}
	reliabilityFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("reliability")))
	if reliabilityFilter != "" && !isValidContextReliability(reliabilityFilter) {
		writeError(w, http.StatusBadRequest, "validation_error", "reliability must be verified, inferred, or unknown")
		return
	}
	limit, offset, ok := parsePagination(w, r)
	if !ok {
		return
	}

	ctx := r.Context()
	rows, err := h.store.ListContextEvents(ctx, sourceFilter, reliabilityFilter, int32(limit), int32(offset))
	if err != nil {
		h.log.ErrorContext(ctx, "failed to list context events")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to list context events")
		return
	}

	items := make([]ContextEventResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toContextEventResponse(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"limit":  limit,
		"offset": offset,
	})
}

// CreateContextEvent handles POST /api/v1/companion/context-events (strict §8.2 normalization).
func (h *CompanionHandler) CreateContextEvent(w http.ResponseWriter, r *http.Request) {
	var req CreateContextEventRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	source := strings.ToLower(strings.TrimSpace(req.Source))
	if !isValidContextSource(source) {
		writeError(w, http.StatusBadRequest, "validation_error", "source must be conversation, memory, task_engine, calendar, dashboard, device, network, or platform")
		return
	}

	eventType := strings.TrimSpace(req.EventType)
	if eventType == "" || utf8.RuneCountInString(eventType) > maxContextEventTypeRunes {
		writeError(w, http.StatusBadRequest, "validation_error", "event_type is required and must be at most 80 characters")
		return
	}

	subject := strings.TrimSpace(req.Subject)
	if subject == "" || utf8.RuneCountInString(subject) > maxContextSubjectRunes {
		writeError(w, http.StatusBadRequest, "validation_error", "subject is required and must be at most 240 characters")
		return
	}

	reliability := strings.ToLower(strings.TrimSpace(req.Reliability))
	if !isValidContextReliability(reliability) {
		writeError(w, http.StatusBadRequest, "validation_error", "reliability must be verified, inferred, or unknown")
		return
	}

	permScope := strings.TrimSpace(req.PermissionScope)
	if permScope == "" || utf8.RuneCountInString(permScope) > maxContextScopeRunes {
		writeError(w, http.StatusBadRequest, "validation_error", "permission_scope is required and must be at most 120 characters")
		return
	}

	dataBytes := []byte("{}")
	if len(req.Data) > 0 {
		if !isJSONObject(req.Data) {
			writeError(w, http.StatusBadRequest, "validation_error", "data must be a JSON object")
			return
		}
		dataBytes = req.Data
	}

	ctx := r.Context()
	created, err := h.store.CreateContextEvent(ctx, store.CreateContextEventInput{
		Source:          source,
		EventType:       eventType,
		Subject:         subject,
		Reliability:     reliability,
		PermissionScope: permScope,
		DataJSON:        dataBytes,
	})
	if err != nil {
		h.log.ErrorContext(ctx, "failed to create context event")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to create context event")
		return
	}

	h.audit.Record(ctx, "companion.context_event.created", "owner", "context_event", created.ID, "success", map[string]any{
		"source":      created.Source,
		"event_type":  created.EventType,
		"reliability": created.Reliability,
	})

	writeJSON(w, http.StatusCreated, toContextEventResponse(created))
}

// GetInitiativePolicy handles GET /api/v1/companion/initiative/policy.
func (h *CompanionHandler) GetInitiativePolicy(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	policy, err := h.loadOrDefaultPolicy(ctx)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to load initiative policy")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load initiative policy")
		return
	}
	writeJSON(w, http.StatusOK, toInitiativePolicyResponse(policy))
}

// PatchInitiativePolicy handles PATCH /api/v1/companion/initiative/policy.
func (h *CompanionHandler) PatchInitiativePolicy(w http.ResponseWriter, r *http.Request) {
	var req PatchInitiativePolicyRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	ctx := r.Context()
	policy, err := h.loadOrDefaultPolicy(ctx)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to load initiative policy for patch")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update initiative policy")
		return
	}

	if req.ProactiveEnabled != nil {
		policy.ProactiveEnabled = *req.ProactiveEnabled
	}
	if req.Level != nil {
		lvl := strings.ToLower(strings.TrimSpace(*req.Level))
		if lvl != "passive" && lvl != "balanced" && lvl != "active" {
			writeError(w, http.StatusBadRequest, "validation_error", "level must be passive, balanced, or active")
			return
		}
		policy.Level = lvl
	}
	if req.OwnerAvailability != nil {
		avail := strings.ToLower(strings.TrimSpace(*req.OwnerAvailability))
		if avail != "available" && avail != "busy" && avail != "do_not_disturb" {
			writeError(w, http.StatusBadRequest, "validation_error", "owner_availability must be available, busy, or do_not_disturb")
			return
		}
		policy.OwnerAvailability = avail
	}
	if req.QuietHoursEnabled != nil {
		policy.QuietHoursEnabled = *req.QuietHoursEnabled
	}
	if req.QuietHoursStart != nil {
		v, err := companion.ValidateHHMM(*req.QuietHoursStart)
		if err != nil {
			writeError(w, http.StatusBadRequest, "validation_error", "quiet_hours_start: "+err.Error())
			return
		}
		policy.QuietHoursStart = v
	}
	if req.QuietHoursEnd != nil {
		v, err := companion.ValidateHHMM(*req.QuietHoursEnd)
		if err != nil {
			writeError(w, http.StatusBadRequest, "validation_error", "quiet_hours_end: "+err.Error())
			return
		}
		policy.QuietHoursEnd = v
	}
	if req.Timezone != nil {
		tz, err := companion.ValidateTimezone(*req.Timezone)
		if err != nil {
			writeError(w, http.StatusBadRequest, "validation_error", err.Error())
			return
		}
		policy.Timezone = tz
	}
	if req.MinIntervalMinutes != nil {
		if *req.MinIntervalMinutes < 0 || *req.MinIntervalMinutes > 1440 {
			writeError(w, http.StatusBadRequest, "validation_error", "min_interval_minutes must be between 0 and 1440")
			return
		}
		policy.MinIntervalMinutes = *req.MinIntervalMinutes
	}
	if req.MaxPerDay != nil {
		if *req.MaxPerDay < 0 || *req.MaxPerDay > 100 {
			writeError(w, http.StatusBadRequest, "validation_error", "max_per_day must be between 0 and 100")
			return
		}
		policy.MaxPerDay = *req.MaxPerDay
	}
	if req.MuteUntil.Set {
		if req.MuteUntil.Value == nil || strings.TrimSpace(*req.MuteUntil.Value) == "" {
			policy.MuteUntil = nil
		} else {
			parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*req.MuteUntil.Value))
			if err != nil {
				writeError(w, http.StatusBadRequest, "validation_error", "mute_until must be a valid RFC3339 timestamp")
				return
			}
			utc := parsed.UTC()
			policy.MuteUntil = &utc
		}
	}

	policy.ID = store.DefaultInitiativePolicyID
	policy.UpdatedAt = h.now().UTC()

	updated, err := h.store.UpsertInitiativePolicy(ctx, policy)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to persist initiative policy")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to save initiative policy")
		return
	}

	h.audit.Record(ctx, "companion.initiative_policy.updated", "owner", "initiative_policy", updated.ID, "success", map[string]any{
		"proactive_enabled":  updated.ProactiveEnabled,
		"level":              updated.Level,
		"owner_availability": updated.OwnerAvailability,
		"quiet_hours":        updated.QuietHoursStart + "-" + updated.QuietHoursEnd,
	})

	writeJSON(w, http.StatusOK, toInitiativePolicyResponse(updated))
}

// ListInitiativeEvents handles GET /api/v1/companion/initiative/events.
func (h *CompanionHandler) ListInitiativeEvents(w http.ResponseWriter, r *http.Request) {
	limit, offset, ok := parsePagination(w, r)
	if !ok {
		return
	}

	ctx := r.Context()
	rows, err := h.store.ListInitiativeEvents(ctx, int32(limit), int32(offset))
	if err != nil {
		h.log.ErrorContext(ctx, "failed to list initiative events")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to list initiative events")
		return
	}

	items := make([]InitiativeEventResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toInitiativeEventResponse(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"limit":  limit,
		"offset": offset,
	})
}

// EvaluateInitiative handles POST /api/v1/companion/initiative/evaluate.
func (h *CompanionHandler) EvaluateInitiative(w http.ResponseWriter, r *http.Request) {
	var req EvaluateInitiativeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	priority := strings.ToLower(strings.TrimSpace(req.Priority))
	if priority != "critical" && priority != "high" && priority != "normal" && priority != "low" {
		writeError(w, http.StatusBadRequest, "validation_error", "priority must be critical, high, normal, or low")
		return
	}

	candidateMsg := strings.TrimSpace(req.CandidateMessage)
	if candidateMsg == "" || utf8.RuneCountInString(candidateMsg) > maxInitiativeMessageRunes {
		writeError(w, http.StatusBadRequest, "validation_error", "candidate_message is required and must be at most 1000 characters")
		return
	}

	dedupKey := strings.TrimSpace(req.DedupKey)
	if utf8.RuneCountInString(dedupKey) > maxInitiativeDedupRunes {
		writeError(w, http.StatusBadRequest, "validation_error", "dedup_key must be at most 120 characters")
		return
	}

	evalNow := h.now().UTC()
	if req.Now != nil && strings.TrimSpace(*req.Now) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*req.Now))
		if err != nil {
			writeError(w, http.StatusBadRequest, "validation_error", "now must be a valid RFC3339 timestamp")
			return
		}
		evalNow = parsed.UTC()
	}

	ctx := r.Context()

	var (
		srcContextID      *string
		sourceReliability string
	)
	if req.SourceContextID != nil && strings.TrimSpace(*req.SourceContextID) != "" {
		trimmed := strings.TrimSpace(*req.SourceContextID)
		if _, err := store.ParseUUID(trimmed); err != nil {
			writeError(w, http.StatusBadRequest, "validation_error", "source_context_id must be a valid UUID")
			return
		}
		ce, err := h.store.GetContextEventByID(ctx, trimmed)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusBadRequest, "validation_error", "source_context_id does not exist")
				return
			}
			h.log.ErrorContext(ctx, "failed to load source context event")
			writeError(w, http.StatusInternalServerError, "internal_error", "unable to evaluate initiative")
			return
		}
		srcContextID = &trimmed
		sourceReliability = ce.Reliability
	}

	policy, err := h.loadOrDefaultPolicy(ctx)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to load initiative policy for evaluation")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to evaluate initiative")
		return
	}

	settings, _ := loadEffectiveSettings(ctx, h.store, h.loader)

	// Query recent delivered events for daily cap, cooldown, and deduplication
	startOfDay := companion.StartOfDayInTimezone(evalNow, policy.Timezone)
	lookback := startOfDay
	cooldownStart := evalNow.Add(-time.Duration(policy.MinIntervalMinutes) * time.Minute)
	if cooldownStart.Before(lookback) {
		lookback = cooldownStart
	}

	deliveredRecent, err := h.store.ListDeliveredInitiativeEventsSince(ctx, lookback)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to load recent delivered initiative events")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to evaluate initiative")
		return
	}

	var (
		lastDeliveredAt     *time.Time
		deliveredTodayCount int
	)
	for _, ev := range deliveredRecent {
		if ev.CreatedAt.After(evalNow) {
			continue
		}
		if lastDeliveredAt == nil || ev.CreatedAt.After(*lastDeliveredAt) {
			t := ev.CreatedAt
			lastDeliveredAt = &t
		}
		if !ev.CreatedAt.Before(startOfDay) {
			deliveredTodayCount++
		}
	}

	duplicateRecent := false
	if dedupKey != "" {
		dupSince := evalNow.Add(-initiativeDedupWindowHours * time.Hour)
		duplicateRecent, err = h.store.ExistsRecentInitiativeDedupKey(ctx, dedupKey, dupSince)
		if err != nil {
			h.log.ErrorContext(ctx, "failed to check initiative dedup key")
			writeError(w, http.StatusInternalServerError, "internal_error", "unable to evaluate initiative")
			return
		}
	}

	evalResult := companion.Evaluate(companion.EvaluateInput{
		Policy:              policy,
		EmergencyStopActive: settings.EmergencyStopActive,
		Priority:            priority,
		DedupKey:            dedupKey,
		CandidateMessage:    candidateMsg,
		SourceReliability:   sourceReliability,
		Now:                 evalNow,
		DuplicateRecent:     duplicateRecent,
		LastDeliveredAt:     lastDeliveredAt,
		DeliveredTodayCount: deliveredTodayCount,
	})

	persisted, err := h.store.CreateInitiativeEvent(ctx, store.CreateInitiativeEventInput{
		SourceContextID:  srcContextID,
		Priority:         priority,
		Decision:         evalResult.Decision,
		Reason:           evalResult.Reason,
		DedupKey:         dedupKey,
		CandidateMessage: candidateMsg,
		CreatedAt:        evalNow,
	})
	if err != nil {
		h.log.ErrorContext(ctx, "failed to persist initiative event")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to record initiative evaluation")
		return
	}

	h.audit.Record(ctx, "companion.initiative.evaluated", "owner", "initiative_event", persisted.ID, "success", map[string]any{
		"priority": priority,
		"decision": evalResult.Decision,
		"stage":    evalResult.Stage,
		"dedup":    dedupKey != "",
	})

	writeJSON(w, http.StatusOK, EvaluateInitiativeResponse{
		Decision: evalResult.Decision,
		Stage:    evalResult.Stage,
		Reason:   evalResult.Reason,
		Event:    toInitiativeEventResponse(persisted),
	})
}

func (h *CompanionHandler) loadOrDefaultPolicy(ctx context.Context) (store.InitiativePolicy, error) {
	policy, err := h.store.GetInitiativePolicy(ctx, store.DefaultInitiativePolicyID)
	if err == nil {
		return policy, nil
	}
	if errors.Is(err, store.ErrNotFound) {
		_ = h.store.EnsureWave2ADefaults(ctx, h.now().UTC())
		policy, err = h.store.GetInitiativePolicy(ctx, store.DefaultInitiativePolicyID)
		if err == nil {
			return policy, nil
		}
	}
	return store.InitiativePolicy{}, err
}

func isValidActivityType(v string) bool {
	switch v {
	case "working", "studying", "programming", "researching", "gaming", "planning", "organizing", "casual":
		return true
	default:
		return false
	}
}

func isValidActivityStatus(v string) bool {
	switch v {
	case "active", "paused", "completed", "cancelled":
		return true
	default:
		return false
	}
}

func isValidContextSource(v string) bool {
	switch v {
	case "conversation", "memory", "task_engine", "calendar", "dashboard", "device", "network", "platform":
		return true
	default:
		return false
	}
}

func isValidContextReliability(v string) bool {
	switch v {
	case "verified", "inferred", "unknown":
		return true
	default:
		return false
	}
}

func toActivityContextResponse(row store.ActivityContext) ActivityContextResponse {
	var ended *string
	if row.EndedAt != nil {
		s := row.EndedAt.UTC().Format(time.RFC3339)
		ended = &s
	}
	return ActivityContextResponse{
		ID:             row.ID,
		ActivityType:   row.ActivityType,
		Title:          row.Title,
		Status:         row.Status,
		ConversationID: row.ConversationID,
		Notes:          row.Notes,
		Milestones:     parseJSONStringSlice(row.MilestonesJSON),
		StartedAt:      row.StartedAt.UTC().Format(time.RFC3339),
		EndedAt:        ended,
		UpdatedAt:      row.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func toContextEventResponse(row store.ContextEvent) ContextEventResponse {
	data := row.DataJSON
	if len(data) == 0 || !json.Valid(data) {
		data = []byte("{}")
	}
	return ContextEventResponse{
		ID:              row.ID,
		Source:          row.Source,
		EventType:       row.EventType,
		Subject:         row.Subject,
		Reliability:     row.Reliability,
		PermissionScope: row.PermissionScope,
		Data:            json.RawMessage(data),
		CreatedAt:       row.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func toInitiativePolicyResponse(p store.InitiativePolicy) InitiativePolicyResponse {
	var mute *string
	if p.MuteUntil != nil {
		s := p.MuteUntil.UTC().Format(time.RFC3339)
		mute = &s
	}
	return InitiativePolicyResponse{
		ID:                 p.ID,
		ProactiveEnabled:   p.ProactiveEnabled,
		Level:              p.Level,
		OwnerAvailability:  p.OwnerAvailability,
		QuietHoursEnabled:  p.QuietHoursEnabled,
		QuietHoursStart:    p.QuietHoursStart,
		QuietHoursEnd:      p.QuietHoursEnd,
		Timezone:           p.Timezone,
		MinIntervalMinutes: p.MinIntervalMinutes,
		MaxPerDay:          p.MaxPerDay,
		MuteUntil:          mute,
		UpdatedAt:          p.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func toInitiativeEventResponse(ev store.InitiativeEvent) InitiativeEventResponse {
	return InitiativeEventResponse{
		ID:               ev.ID,
		SourceContextID:  ev.SourceContextID,
		Priority:         ev.Priority,
		Decision:         ev.Decision,
		Reason:           ev.Reason,
		DedupKey:         ev.DedupKey,
		CandidateMessage: ev.CandidateMessage,
		CreatedAt:        ev.CreatedAt.UTC().Format(time.RFC3339),
	}
}
