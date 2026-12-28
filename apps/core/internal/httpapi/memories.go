package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"fala/core/internal/store"
)

const (
	maxMemoryContentRunes = 500
	maxMemorySearchRunes  = 200
)

var (
	validMemoryCategories = map[string]struct{}{
		"profile":    {},
		"preference": {},
		"project":    {},
		"episodic":   {},
		"semantic":   {},
	}
	validMemoryStatuses = map[string]struct{}{
		"pending":    {},
		"active":     {},
		"rejected":   {},
		"superseded": {},
	}
	validMemorySources = map[string]struct{}{
		"owner_explicit": {},
		"ai_inferred":    {},
	}
)

// MemoryResponse is the external DTO for a memory row.
type MemoryResponse struct {
	ID              string  `json:"id"`
	Category        string  `json:"category"`
	Content         string  `json:"content"`
	Source          string  `json:"source"`
	Status          string  `json:"status"`
	Verified        bool    `json:"verified"`
	Confidence      float64 `json:"confidence"`
	SourceMessageID *string `json:"source_message_id"`
	SupersededBy    *string `json:"superseded_by"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
}

// MemoriesListResponse is returned by GET /api/v1/memories.
type MemoriesListResponse struct {
	Items        []MemoryResponse `json:"items"`
	Total        int64            `json:"total"`
	PendingCount int64            `json:"pending_count"`
	Limit        int              `json:"limit"`
	Offset       int              `json:"offset"`
}

// CreateMemoryRequest is accepted by POST /api/v1/memories.
type CreateMemoryRequest struct {
	Category string `json:"category"`
	Content  string `json:"content"`
}

// UpdateMemoryRequest is accepted by PATCH /api/v1/memories/{id}.
type UpdateMemoryRequest struct {
	Category  *string `json:"category"`
	Content   *string `json:"content"`
	Supersede bool    `json:"supersede"`
}

// ApproveMemoryRequest is optionally accepted by POST /api/v1/memories/{id}/approve.
type ApproveMemoryRequest struct {
	Category *string `json:"category"`
	Content  *string `json:"content"`
}

// MemoryHandler implements /api/v1/memories/* endpoints behind Owner auth.
type MemoryHandler struct {
	store store.Store
	audit *AuditWriter
	now   func() time.Time
	log   *slog.Logger
}

// NewMemoryHandler constructs a MemoryHandler.
func NewMemoryHandler(st store.Store, audit *AuditWriter, log *slog.Logger) *MemoryHandler {
	return &MemoryHandler{
		store: st,
		audit: audit,
		now:   func() time.Time { return time.Now().UTC() },
		log:   log,
	}
}

// List handles GET /api/v1/memories.
func (h *MemoryHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	statusFilter := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if statusFilter == "all" {
		statusFilter = ""
	}
	if statusFilter != "" {
		if _, ok := validMemoryStatuses[statusFilter]; !ok {
			writeError(w, http.StatusBadRequest, "validation_error", "status must be pending, active, rejected, superseded, or all")
			return
		}
	}

	categoryFilter := strings.ToLower(strings.TrimSpace(q.Get("category")))
	if categoryFilter != "" {
		if !isValidMemoryCategory(categoryFilter) {
			writeError(w, http.StatusBadRequest, "validation_error", "category must be profile, preference, project, episodic, or semantic")
			return
		}
	}

	sourceFilter := strings.ToLower(strings.TrimSpace(q.Get("source")))
	if sourceFilter != "" {
		if _, ok := validMemorySources[sourceFilter]; !ok {
			writeError(w, http.StatusBadRequest, "validation_error", "source must be owner_explicit or ai_inferred")
			return
		}
	}

	searchQuery := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(searchQuery) > maxMemorySearchRunes {
		writeError(w, http.StatusBadRequest, "validation_error", "search query q must be at most 200 characters")
		return
	}

	limit, offset, ok := parsePagination(w, r)
	if !ok {
		return
	}

	rows, total, pendingCount, err := h.store.ListMemories(r.Context(), store.ListMemoriesFilter{
		Status:   statusFilter,
		Category: categoryFilter,
		Source:   sourceFilter,
		Query:    searchQuery,
		Limit:    int32(limit),
		Offset:   int32(offset),
	})
	if err != nil {
		h.log.ErrorContext(r.Context(), "failed to list memories")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load memories")
		return
	}

	items := make([]MemoryResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toMemoryResponse(row))
	}

	writeJSON(w, http.StatusOK, MemoriesListResponse{
		Items:        items,
		Total:        total,
		PendingCount: pendingCount,
		Limit:        limit,
		Offset:       offset,
	})
}

// Create handles POST /api/v1/memories (manual owner_explicit active verified memory).
func (h *MemoryHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateMemoryRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	category := strings.ToLower(strings.TrimSpace(req.Category))
	if !isValidMemoryCategory(category) {
		writeError(w, http.StatusBadRequest, "validation_error", "category must be profile, preference, project, episodic, or semantic")
		return
	}

	content := normalizeMemoryContent(req.Content)
	if content == "" || utf8.RuneCountInString(content) > maxMemoryContentRunes {
		writeError(w, http.StatusBadRequest, "validation_error", "content is required and must be at most 500 characters")
		return
	}

	created, err := h.store.CreateMemory(r.Context(), store.CreateMemoryInput{
		Category:   category,
		Content:    content,
		Source:     "owner_explicit",
		Status:     "active",
		Verified:   true,
		Confidence: 1.0,
		Now:        h.now().UTC(),
	})
	if err != nil {
		h.log.ErrorContext(r.Context(), "failed to create memory")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to create memory")
		return
	}

	// Never store raw memory content text in audit_logs.
	h.audit.Record(r.Context(), "memory.created", "owner", "memory", created.ID, "success", map[string]any{
		"category": created.Category,
		"source":   created.Source,
	})

	writeJSON(w, http.StatusCreated, toMemoryResponse(created))
}

// Update handles PATCH /api/v1/memories/{id} (in-place edit or atomic supersede).
func (h *MemoryHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "memory id must be a valid UUID")
		return
	}

	var req UpdateMemoryRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}
	if req.Category == nil && req.Content == nil {
		writeError(w, http.StatusBadRequest, "validation_error", "at least one of category or content must be provided")
		return
	}

	ctx := r.Context()
	existing, err := h.store.GetMemoryByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "memory not found")
			return
		}
		h.log.ErrorContext(ctx, "failed to load memory for update")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update memory")
		return
	}

	category := existing.Category
	if req.Category != nil {
		category = strings.ToLower(strings.TrimSpace(*req.Category))
		if !isValidMemoryCategory(category) {
			writeError(w, http.StatusBadRequest, "validation_error", "category must be profile, preference, project, episodic, or semantic")
			return
		}
	}

	content := existing.Content
	if req.Content != nil {
		content = normalizeMemoryContent(*req.Content)
		if content == "" || utf8.RuneCountInString(content) > maxMemoryContentRunes {
			writeError(w, http.StatusBadRequest, "validation_error", "content is required and must be at most 500 characters")
			return
		}
	}

	now := h.now().UTC()
	if req.Supersede {
		if existing.Status == "superseded" {
			writeError(w, http.StatusConflict, "already_superseded", "memory has already been superseded")
			return
		}
		created, _, err := h.store.SupersedeMemory(ctx, store.SupersedeMemoryInput{
			OldID:      existing.ID,
			Category:   category,
			Content:    content,
			Source:     "owner_explicit",
			Verified:   true,
			Confidence: 1.0,
			Now:        now,
		})
		if err != nil {
			switch {
			case errors.Is(err, store.ErrNotFound):
				writeError(w, http.StatusNotFound, "not_found", "memory not found")
			case errors.Is(err, store.ErrConflict):
				writeError(w, http.StatusConflict, "already_superseded", "memory has already been superseded")
			default:
				h.log.ErrorContext(ctx, "failed to supersede memory")
				writeError(w, http.StatusInternalServerError, "internal_error", "unable to supersede memory")
			}
			return
		}

		h.audit.Record(ctx, "memory.superseded", "owner", "memory", existing.ID, "success", map[string]any{
			"superseded_by": created.ID,
			"category":      created.Category,
		})
		writeJSON(w, http.StatusOK, toMemoryResponse(created))
		return
	}

	updated, err := h.store.UpdateMemory(ctx, store.UpdateMemoryInput{
		ID:       existing.ID,
		Category: category,
		Content:  content,
		Now:      now,
	})
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "memory not found")
			return
		}
		h.log.ErrorContext(ctx, "failed to update memory")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update memory")
		return
	}

	h.audit.Record(ctx, "memory.updated", "owner", "memory", updated.ID, "success", map[string]any{
		"category": updated.Category,
	})
	writeJSON(w, http.StatusOK, toMemoryResponse(updated))
}

// Approve handles POST /api/v1/memories/{id}/approve (pending -> active, verified=true).
func (h *MemoryHandler) Approve(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "memory id must be a valid UUID")
		return
	}

	var req ApproveMemoryRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSON(w, r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
			return
		}
	}

	ctx := r.Context()
	existing, err := h.store.GetMemoryByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "memory not found")
			return
		}
		h.log.ErrorContext(ctx, "failed to load memory for approval")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to approve memory")
		return
	}
	if existing.Status != "pending" {
		writeError(w, http.StatusConflict, "not_pending", "only pending memories can be approved")
		return
	}

	category := existing.Category
	if req.Category != nil {
		category = strings.ToLower(strings.TrimSpace(*req.Category))
		if !isValidMemoryCategory(category) {
			writeError(w, http.StatusBadRequest, "validation_error", "category must be profile, preference, project, episodic, or semantic")
			return
		}
	}

	content := existing.Content
	if req.Content != nil {
		content = normalizeMemoryContent(*req.Content)
		if content == "" || utf8.RuneCountInString(content) > maxMemoryContentRunes {
			writeError(w, http.StatusBadRequest, "validation_error", "content is required and must be at most 500 characters")
			return
		}
	}

	approved, err := h.store.ApproveMemory(ctx, store.ApproveMemoryInput{
		ID:       existing.ID,
		Category: category,
		Content:  content,
		Now:      h.now().UTC(),
	})
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusConflict, "not_pending", "memory is no longer pending")
			return
		}
		h.log.ErrorContext(ctx, "failed to approve memory")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to approve memory")
		return
	}

	h.audit.Record(ctx, "memory.approved", "owner", "memory", approved.ID, "success", map[string]any{
		"category": approved.Category,
	})
	writeJSON(w, http.StatusOK, toMemoryResponse(approved))
}

// Reject handles POST /api/v1/memories/{id}/reject (hard-deletes a pending candidate).
func (h *MemoryHandler) Reject(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "memory id must be a valid UUID")
		return
	}

	ctx := r.Context()
	existing, err := h.store.GetMemoryByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "memory not found")
			return
		}
		h.log.ErrorContext(ctx, "failed to load memory for rejection")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to reject memory")
		return
	}
	if existing.Status != "pending" {
		writeError(w, http.StatusConflict, "not_pending", "only pending memories can be rejected")
		return
	}

	if err := h.store.DeletePendingMemory(ctx, existing.ID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusConflict, "not_pending", "memory is no longer pending")
			return
		}
		h.log.ErrorContext(ctx, "failed to reject memory")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to reject memory")
		return
	}

	// Privacy rule: NEVER store rejected memory content text in audit_logs.
	h.audit.Record(ctx, "memory.rejected", "owner", "memory", existing.ID, "success", nil)
	w.WriteHeader(http.StatusNoContent)
}

// Delete handles DELETE /api/v1/memories/{id} (permanent hard delete).
func (h *MemoryHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "memory id must be a valid UUID")
		return
	}

	if err := h.store.DeleteMemory(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "memory not found")
			return
		}
		h.log.ErrorContext(r.Context(), "failed to delete memory")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to delete memory")
		return
	}

	// Privacy rule: NEVER store deleted memory content text in audit_logs.
	h.audit.Record(r.Context(), "memory.deleted", "owner", "memory", id, "success", nil)
	w.WriteHeader(http.StatusNoContent)
}

func isValidMemoryCategory(category string) bool {
	_, ok := validMemoryCategories[category]
	return ok
}

func normalizeMemoryContent(raw string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
}

func toMemoryResponse(m store.Memory) MemoryResponse {
	return MemoryResponse{
		ID:              m.ID,
		Category:        m.Category,
		Content:         m.Content,
		Source:          m.Source,
		Status:          m.Status,
		Verified:        m.Verified,
		Confidence:      m.Confidence,
		SourceMessageID: m.SourceMessageID,
		SupersededBy:    m.SupersededBy,
		CreatedAt:       m.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:       m.UpdatedAt.UTC().Format(time.RFC3339),
	}
}
