package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"fala/core/internal/store"
)

const (
	defaultAuditLimit = 50
	maxAuditLimit     = 200
)

// AuditLogItem is the external representation of an audit_logs record.
type AuditLogItem struct {
	ID         string          `json:"id"`
	EventType  string          `json:"event_type"`
	Actor      string          `json:"actor"`
	TargetType string          `json:"target_type"`
	TargetID   string          `json:"target_id"`
	Status     string          `json:"status"`
	Metadata   json.RawMessage `json:"metadata"`
	CreatedAt  string          `json:"created_at"`
}

// AuditLogsResponse is returned by GET /api/v1/audit-logs.
type AuditLogsResponse struct {
	Items  []AuditLogItem `json:"items"`
	Total  int64          `json:"total"`
	Limit  int            `json:"limit"`
	Offset int            `json:"offset"`
}

// AuditHandler handles GET /api/v1/audit-logs.
type AuditHandler struct {
	store store.Store
	log   *slog.Logger
}

// NewAuditHandler constructs an AuditHandler.
func NewAuditHandler(st store.Store, log *slog.Logger) *AuditHandler {
	return &AuditHandler{store: st, log: log}
}

// List handles GET /api/v1/audit-logs with limit, offset, and optional event_type filter.
func (h *AuditHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	limit := defaultAuditLimit
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > maxAuditLimit {
			writeError(w, http.StatusBadRequest, "validation_error", "limit must be an integer between 1 and 200")
			return
		}
		limit = v
	}

	offset := 0
	if raw := strings.TrimSpace(q.Get("offset")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			writeError(w, http.StatusBadRequest, "validation_error", "offset must be a non-negative integer")
			return
		}
		offset = v
	}

	eventType := strings.TrimSpace(q.Get("event_type"))
	if len(eventType) > 100 {
		writeError(w, http.StatusBadRequest, "validation_error", "event_type is too long")
		return
	}

	rows, total, err := h.store.ListAuditLogs(r.Context(), eventType, int32(limit), int32(offset))
	if err != nil {
		h.log.ErrorContext(r.Context(), "failed to list audit logs")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load audit logs")
		return
	}

	items := make([]AuditLogItem, 0, len(rows))
	for _, row := range rows {
		meta := row.MetadataJSON
		if len(meta) == 0 || !json.Valid(meta) {
			meta = []byte("{}")
		}
		items = append(items, AuditLogItem{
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

	writeJSON(w, http.StatusOK, AuditLogsResponse{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	})
}
