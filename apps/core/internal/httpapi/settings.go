package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"

	"fala/core/internal/personality"
	"fala/core/internal/store"
)

const (
	SettingKeyMemoryMode              = "memory_mode"
	SettingKeyContextWindowMessages   = "context_window_messages"
	SettingKeyAITemperature           = "ai_temperature"
	SettingKeyAIMaxTokens             = "ai_max_tokens"
	SettingKeyMemoryExtractionEnabled = "memory_extraction_enabled"
	SettingKeyExpressionEnabled       = "expression_enabled"
	SettingKeyEmergencyStopActive     = "emergency_stop_active"
	SettingKeyEmergencyStopReason     = "emergency_stop_reason"

	MemoryModeApprovalRequired = "approval_required"
	MemoryModeAutoSave         = "auto_save"

	DefaultContextWindowMessages = 20
	MinContextWindowMessages     = 1
	MaxContextWindowMessages     = 200

	DefaultAITemperature = 0.7
	MinAITemperature     = 0.0
	MaxAITemperature     = 2.0

	DefaultAIMaxTokens = 1024
	MinAIMaxTokens     = 128
	MaxAIMaxTokens     = 8192
)

// SettingsResponse is returned by GET and PATCH /api/v1/settings.
type SettingsResponse struct {
	MemoryMode              string             `json:"memory_mode"`
	ContextWindowMessages   int                `json:"context_window_messages"`
	AITemperature           float64            `json:"ai_temperature"`
	AIMaxTokens             int                `json:"ai_max_tokens"`
	MemoryExtractionEnabled bool               `json:"memory_extraction_enabled"`
	ExpressionEnabled       bool               `json:"expression_enabled"`
	EmergencyStopActive     bool               `json:"emergency_stop_active"`
	EmergencyStopReason     string             `json:"emergency_stop_reason"`
	Personality             personality.Status `json:"personality"`
}

// UpdateSettingsRequest is accepted by PATCH /api/v1/settings.
type UpdateSettingsRequest struct {
	MemoryMode              *string  `json:"memory_mode"`
	ContextWindowMessages   *int     `json:"context_window_messages"`
	AITemperature           *float64 `json:"ai_temperature"`
	AIMaxTokens             *int     `json:"ai_max_tokens"`
	MemoryExtractionEnabled *bool    `json:"memory_extraction_enabled"`
	ExpressionEnabled       *bool    `json:"expression_enabled"`
	EmergencyStopActive     *bool    `json:"emergency_stop_active"`
	EmergencyStopReason     *string  `json:"emergency_stop_reason"`
}

// SettingsHandler serves GET and PATCH /api/v1/settings.
type SettingsHandler struct {
	store       store.Store
	personality *personality.Loader
	audit       *AuditWriter
	now         func() time.Time
	log         *slog.Logger
}

// NewSettingsHandler builds a SettingsHandler.
func NewSettingsHandler(
	st store.Store,
	loader *personality.Loader,
	audit *AuditWriter,
	log *slog.Logger,
) *SettingsHandler {
	return &SettingsHandler{
		store:       st,
		personality: loader,
		audit:       audit,
		now:         func() time.Time { return time.Now().UTC() },
		log:         log,
	}
}

// Get handles GET /api/v1/settings.
func (h *SettingsHandler) Get(w http.ResponseWriter, r *http.Request) {
	resp, err := loadEffectiveSettings(r.Context(), h.store, h.personality)
	if err != nil {
		h.log.ErrorContext(r.Context(), "failed to load system settings")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load settings")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// Patch handles PATCH /api/v1/settings.
func (h *SettingsHandler) Patch(w http.ResponseWriter, r *http.Request) {
	var req UpdateSettingsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}
	if req.MemoryMode == nil &&
		req.ContextWindowMessages == nil &&
		req.AITemperature == nil &&
		req.AIMaxTokens == nil &&
		req.MemoryExtractionEnabled == nil &&
		req.ExpressionEnabled == nil &&
		req.EmergencyStopActive == nil &&
		req.EmergencyStopReason == nil {
		writeError(w, http.StatusBadRequest, "validation_error", "at least one setting must be provided")
		return
	}

	changes := make(map[string]any)
	now := h.now().UTC()

	if req.MemoryMode != nil {
		mode := strings.TrimSpace(*req.MemoryMode)
		if mode != MemoryModeApprovalRequired && mode != MemoryModeAutoSave {
			writeError(w, http.StatusBadRequest, "validation_error", "memory_mode must be approval_required or auto_save")
			return
		}
		changes[SettingKeyMemoryMode] = mode
	}

	if req.ContextWindowMessages != nil {
		val := *req.ContextWindowMessages
		if val < MinContextWindowMessages || val > MaxContextWindowMessages {
			writeError(w, http.StatusBadRequest, "validation_error", "context_window_messages must be between 1 and 200")
			return
		}
		changes[SettingKeyContextWindowMessages] = val
	}

	if req.AITemperature != nil {
		val := *req.AITemperature
		if math.IsNaN(val) || math.IsInf(val, 0) || val < MinAITemperature || val > MaxAITemperature {
			writeError(w, http.StatusBadRequest, "validation_error", "ai_temperature must be between 0.0 and 2.0")
			return
		}
		changes[SettingKeyAITemperature] = val
	}

	if req.AIMaxTokens != nil {
		val := *req.AIMaxTokens
		if val < MinAIMaxTokens || val > MaxAIMaxTokens {
			writeError(w, http.StatusBadRequest, "validation_error", "ai_max_tokens must be between 128 and 8192")
			return
		}
		changes[SettingKeyAIMaxTokens] = val
	}

	if req.MemoryExtractionEnabled != nil {
		changes[SettingKeyMemoryExtractionEnabled] = *req.MemoryExtractionEnabled
	}

	if req.ExpressionEnabled != nil {
		changes[SettingKeyExpressionEnabled] = *req.ExpressionEnabled
	}

	if req.EmergencyStopActive != nil {
		changes[SettingKeyEmergencyStopActive] = *req.EmergencyStopActive
		if !*req.EmergencyStopActive && req.EmergencyStopReason == nil {
			changes[SettingKeyEmergencyStopReason] = ""
		}
	}

	if req.EmergencyStopReason != nil {
		reason := strings.TrimSpace(*req.EmergencyStopReason)
		if len(reason) > 240 {
			writeError(w, http.StatusBadRequest, "validation_error", "emergency_stop_reason must be at most 240 characters")
			return
		}
		changes[SettingKeyEmergencyStopReason] = reason
	}

	ctx := r.Context()
	for k, v := range changes {
		encoded, err := json.Marshal(v)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "unable to encode setting")
			return
		}
		if _, err := h.store.UpsertSystemSetting(ctx, k, encoded, now); err != nil {
			h.log.ErrorContext(ctx, "failed to update system setting", "key", k)
			writeError(w, http.StatusInternalServerError, "internal_error", "unable to update settings")
			return
		}
	}

	h.audit.Record(ctx, "settings.updated", "owner", "system_settings", "global", "success", changes)

	resp, err := loadEffectiveSettings(ctx, h.store, h.personality)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to reload system settings")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load settings")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func loadEffectiveSettings(ctx context.Context, st store.Store, loader *personality.Loader) (SettingsResponse, error) {
	rows, err := st.ListSystemSettings(ctx)
	if err != nil {
		return SettingsResponse{}, err
	}

	pStatus := personality.Status{}
	if loader != nil {
		pStatus = loader.Status()
	}
	if activeVer, verErr := st.GetActivePersonalityVersion(ctx); verErr == nil {
		pStatus = personality.Status{
			Loaded:        true,
			VersionOrHash: activeVer.ContentSHA256,
			SourcePath:    pStatus.SourcePath,
			Source:        activeVer.Source,
			VersionLabel:  activeVer.VersionLabel,
		}
	} else if !errors.Is(verErr, store.ErrNotFound) {
		return SettingsResponse{}, verErr
	}

	resp := SettingsResponse{
		MemoryMode:              MemoryModeApprovalRequired,
		ContextWindowMessages:   DefaultContextWindowMessages,
		AITemperature:           DefaultAITemperature,
		AIMaxTokens:             DefaultAIMaxTokens,
		MemoryExtractionEnabled: true,
		ExpressionEnabled:       false,
		EmergencyStopActive:     false,
		EmergencyStopReason:     "",
		Personality:             pStatus,
	}

	for _, row := range rows {
		switch row.Key {
		case SettingKeyMemoryMode:
			var mode string
			if err := json.Unmarshal(row.ValueJSON, &mode); err == nil &&
				(mode == MemoryModeApprovalRequired || mode == MemoryModeAutoSave) {
				resp.MemoryMode = mode
			}
		case SettingKeyContextWindowMessages:
			var val int
			if err := json.Unmarshal(row.ValueJSON, &val); err == nil &&
				val >= MinContextWindowMessages && val <= MaxContextWindowMessages {
				resp.ContextWindowMessages = val
			}
		case SettingKeyAITemperature:
			var val float64
			if err := json.Unmarshal(row.ValueJSON, &val); err == nil &&
				!math.IsNaN(val) && !math.IsInf(val, 0) &&
				val >= MinAITemperature && val <= MaxAITemperature {
				resp.AITemperature = val
			}
		case SettingKeyAIMaxTokens:
			var val int
			if err := json.Unmarshal(row.ValueJSON, &val); err == nil &&
				val >= MinAIMaxTokens && val <= MaxAIMaxTokens {
				resp.AIMaxTokens = val
			}
		case SettingKeyMemoryExtractionEnabled:
			var val bool
			if err := json.Unmarshal(row.ValueJSON, &val); err == nil {
				resp.MemoryExtractionEnabled = val
			}
		case SettingKeyExpressionEnabled:
			var val bool
			if err := json.Unmarshal(row.ValueJSON, &val); err == nil {
				resp.ExpressionEnabled = val
			}
		case SettingKeyEmergencyStopActive:
			var val bool
			if err := json.Unmarshal(row.ValueJSON, &val); err == nil {
				resp.EmergencyStopActive = val
			}
		case SettingKeyEmergencyStopReason:
			var val string
			if err := json.Unmarshal(row.ValueJSON, &val); err == nil {
				resp.EmergencyStopReason = strings.TrimSpace(val)
			}
		}
	}
	return resp, nil
}
