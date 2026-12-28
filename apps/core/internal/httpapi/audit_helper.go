package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"fala/core/internal/store"
)

var forbiddenAuditKeyFragments = []string{
	"pin",
	"token",
	"secret",
	"password",
	"api_key",
	"apikey",
	"master_key",
	"authorization",
	"cookie",
	"hash",
	"encrypted",
}

// AuditWriter appends sanitized events to audit_logs without ever storing secrets.
type AuditWriter struct {
	store store.Store
	log   *slog.Logger
}

// NewAuditWriter creates an AuditWriter.
func NewAuditWriter(st store.Store, log *slog.Logger) *AuditWriter {
	return &AuditWriter{store: st, log: log}
}

// Record sanitizes metadata and inserts an audit log row. Failures are logged without leaking secrets.
func (a *AuditWriter) Record(
	ctx context.Context,
	eventType, actor, targetType, targetID, status string,
	metadata map[string]any,
) {
	if a == nil || a.store == nil {
		return
	}
	metaJSON := SanitizeAuditMetadata(metadata)
	if _, err := a.store.CreateAuditLog(ctx, store.CreateAuditLogInput{
		EventType:    eventType,
		Actor:        actor,
		TargetType:   targetType,
		TargetID:     targetID,
		Status:       status,
		MetadataJSON: metaJSON,
	}); err != nil && a.log != nil {
		a.log.WarnContext(ctx, "failed to record audit log", "event_type", eventType)
	}
}

// SanitizeAuditMetadata removes any sensitive keys recursively before marshaling to JSON.
func SanitizeAuditMetadata(raw map[string]any) []byte {
	if len(raw) == 0 {
		return []byte("{}")
	}
	cleaned := scrubMap(raw)
	b, err := json.Marshal(cleaned)
	if err != nil {
		return []byte("{}")
	}
	return b
}

func scrubMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		if isSensitiveAuditKey(k) {
			continue
		}
		switch typed := v.(type) {
		case map[string]any:
			out[k] = scrubMap(typed)
		default:
			out[k] = typed
		}
	}
	return out
}

func isSensitiveAuditKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	// Allow explicit safe non-secret last4 display key.
	if lower == "api_key_last4" {
		return false
	}
	for _, frag := range forbiddenAuditKeyFragments {
		if strings.Contains(lower, frag) {
			return true
		}
	}
	return false
}
