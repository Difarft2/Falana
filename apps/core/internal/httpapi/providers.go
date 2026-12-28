package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"fala/core/internal/airuntime"
	"fala/core/internal/security"
	"fala/core/internal/store"
)

const (
	AdapterOpenAICompatible = "openai_compatible"
	AdapterGeminiNative     = "gemini_native"

	minProviderAPIKeyLen = 8
	maxProviderAPIKeyLen = 512
	maxProviderNameLen   = 100
	maxProviderURLLen    = 512
	maxProviderModelLen  = 128
)

// ProviderResponse is the safe external DTO for ai_providers.
// It intentionally omits api_key_encrypted and raw API keys.
type ProviderResponse struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	AdapterType  string `json:"adapter_type"`
	BaseURL      string `json:"base_url"`
	APIKeyLast4  string `json:"api_key_last4"`
	DefaultModel string `json:"default_model"`
	IsEnabled    bool   `json:"is_enabled"`
	IsDefault    bool   `json:"is_default"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

// CreateProviderRequest is the JSON payload for POST /api/v1/providers.
type CreateProviderRequest struct {
	Name         string `json:"name"`
	AdapterType  string `json:"adapter_type"`
	BaseURL      string `json:"base_url"`
	APIKey       string `json:"api_key"`
	DefaultModel string `json:"default_model"`
	IsEnabled    *bool  `json:"is_enabled"`
	IsDefault    *bool  `json:"is_default"`
}

// UpdateProviderRequest is the partial JSON payload for PATCH /api/v1/providers/{id}.
type UpdateProviderRequest struct {
	Name         *string `json:"name"`
	AdapterType  *string `json:"adapter_type"`
	BaseURL      *string `json:"base_url"`
	APIKey       *string `json:"api_key"`
	DefaultModel *string `json:"default_model"`
	IsEnabled    *bool   `json:"is_enabled"`
	IsDefault    *bool   `json:"is_default"`
}

// ProviderTester abstracts POST /internal/v1/providers/test against the AI Runtime.
type ProviderTester interface {
	TestProvider(ctx context.Context, payload airuntime.ProviderTestRequest) (airuntime.ProviderTestResponse, error)
}

// ProviderHandler implements CRUD and connectivity test endpoints for /api/v1/providers.
type ProviderHandler struct {
	store  store.Store
	cipher *security.Cipher
	tester ProviderTester
	audit  *AuditWriter
	now    func() time.Time
	log    *slog.Logger
}

// NewProviderHandler creates a ProviderHandler.
func NewProviderHandler(st store.Store, cipher *security.Cipher, tester ProviderTester, audit *AuditWriter, log *slog.Logger) *ProviderHandler {
	return &ProviderHandler{
		store:  st,
		cipher: cipher,
		tester: tester,
		audit:  audit,
		now:    func() time.Time { return time.Now().UTC() },
		log:    log,
	}
}

// List handles GET /api/v1/providers.
func (h *ProviderHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListAIProviders(r.Context())
	if err != nil {
		h.log.ErrorContext(r.Context(), "failed to list providers")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to list providers")
		return
	}

	resp := make([]ProviderResponse, 0, len(items))
	for _, p := range items {
		resp = append(resp, toProviderResponse(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"providers": resp,
	})
}

// Create handles POST /api/v1/providers.
func (h *ProviderHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateProviderRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	name := strings.TrimSpace(req.Name)
	adapterType := strings.TrimSpace(req.AdapterType)
	baseURL := strings.TrimSpace(req.BaseURL)
	apiKey := strings.TrimSpace(req.APIKey)
	defaultModel := strings.TrimSpace(req.DefaultModel)

	if msg := validateProviderFields(name, adapterType, baseURL, defaultModel); msg != "" {
		writeError(w, http.StatusBadRequest, "validation_error", msg)
		return
	}
	if len(apiKey) < minProviderAPIKeyLen || len(apiKey) > maxProviderAPIKeyLen {
		writeError(w, http.StatusBadRequest, "validation_error", "api_key must be between 8 and 512 characters")
		return
	}

	encrypted, err := h.cipher.Encrypt(apiKey)
	if err != nil {
		h.log.ErrorContext(r.Context(), "failed to encrypt provider api key")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to store provider credentials")
		return
	}
	last4 := security.MaskLast4(apiKey)

	isEnabled := true
	if req.IsEnabled != nil {
		isEnabled = *req.IsEnabled
	}
	isDefault := false
	if req.IsDefault != nil {
		isDefault = *req.IsDefault
	}

	created, err := h.store.CreateAIProvider(r.Context(), store.CreateProviderInput{
		Name:            name,
		AdapterType:     adapterType,
		BaseURL:         baseURL,
		APIKeyEncrypted: encrypted,
		APIKeyLast4:     last4,
		DefaultModel:    defaultModel,
		IsEnabled:       isEnabled,
		IsDefault:       isDefault,
		Now:             h.now().UTC(),
	})
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "conflict", "a provider with this name already exists")
			return
		}
		h.log.ErrorContext(r.Context(), "failed to create provider")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to create provider")
		return
	}

	h.audit.Record(r.Context(), "provider.created", "owner", "ai_provider", created.ID, "success", map[string]any{
		"name":          created.Name,
		"adapter_type":  created.AdapterType,
		"is_enabled":    created.IsEnabled,
		"is_default":    created.IsDefault,
		"api_key_last4": created.APIKeyLast4,
	})

	writeJSON(w, http.StatusCreated, toProviderResponse(created))
}

// Update handles PATCH /api/v1/providers/{id}.
func (h *ProviderHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "provider id must be a valid UUID")
		return
	}

	var req UpdateProviderRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}
	if req.Name == nil && req.AdapterType == nil && req.BaseURL == nil &&
		req.APIKey == nil && req.DefaultModel == nil && req.IsEnabled == nil && req.IsDefault == nil {
		writeError(w, http.StatusBadRequest, "validation_error", "at least one field must be provided")
		return
	}

	existing, err := h.store.GetAIProviderByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "provider not found")
			return
		}
		h.log.ErrorContext(r.Context(), "failed to fetch provider")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update provider")
		return
	}

	name := existing.Name
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
	}
	adapterType := existing.AdapterType
	if req.AdapterType != nil {
		adapterType = strings.TrimSpace(*req.AdapterType)
	}
	baseURL := existing.BaseURL
	if req.BaseURL != nil {
		baseURL = strings.TrimSpace(*req.BaseURL)
	}
	defaultModel := existing.DefaultModel
	if req.DefaultModel != nil {
		defaultModel = strings.TrimSpace(*req.DefaultModel)
	}
	isEnabled := existing.IsEnabled
	if req.IsEnabled != nil {
		isEnabled = *req.IsEnabled
	}
	isDefault := existing.IsDefault
	if req.IsDefault != nil {
		isDefault = *req.IsDefault
	}

	if msg := validateProviderFields(name, adapterType, baseURL, defaultModel); msg != "" {
		writeError(w, http.StatusBadRequest, "validation_error", msg)
		return
	}

	encrypted := existing.APIKeyEncrypted
	last4 := existing.APIKeyLast4
	keyRotated := false
	if req.APIKey != nil {
		candidate := strings.TrimSpace(*req.APIKey)
		if candidate != "" {
			if len(candidate) < minProviderAPIKeyLen || len(candidate) > maxProviderAPIKeyLen {
				writeError(w, http.StatusBadRequest, "validation_error", "api_key must be between 8 and 512 characters")
				return
			}
			newCiphertext, encErr := h.cipher.Encrypt(candidate)
			if encErr != nil {
				h.log.ErrorContext(r.Context(), "failed to re-encrypt provider api key")
				writeError(w, http.StatusInternalServerError, "internal_error", "unable to update provider credentials")
				return
			}
			encrypted = newCiphertext
			last4 = security.MaskLast4(candidate)
			keyRotated = true
		}
	}

	updated, err := h.store.UpdateAIProvider(r.Context(), store.UpdateProviderInput{
		ID:              existing.ID,
		Name:            name,
		AdapterType:     adapterType,
		BaseURL:         baseURL,
		APIKeyEncrypted: encrypted,
		APIKeyLast4:     last4,
		DefaultModel:    defaultModel,
		IsEnabled:       isEnabled,
		IsDefault:       isDefault,
		Now:             h.now().UTC(),
	})
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "provider not found")
			return
		}
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "conflict", "a provider with this name already exists")
			return
		}
		h.log.ErrorContext(r.Context(), "failed to update provider")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update provider")
		return
	}

	h.audit.Record(r.Context(), "provider.updated", "owner", "ai_provider", updated.ID, "success", map[string]any{
		"name":          updated.Name,
		"adapter_type":  updated.AdapterType,
		"is_enabled":    updated.IsEnabled,
		"is_default":    updated.IsDefault,
		"key_rotated":   keyRotated,
		"api_key_last4": updated.APIKeyLast4,
	})

	writeJSON(w, http.StatusOK, toProviderResponse(updated))
}

// Delete handles DELETE /api/v1/providers/{id}.
func (h *ProviderHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "provider id must be a valid UUID")
		return
	}

	if err := h.store.DeleteAIProvider(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "provider not found")
			return
		}
		h.log.ErrorContext(r.Context(), "failed to delete provider")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to delete provider")
		return
	}

	h.audit.Record(r.Context(), "provider.deleted", "owner", "ai_provider", id, "success", nil)
	w.WriteHeader(http.StatusNoContent)
}

// Test handles POST /api/v1/providers/{id}/test.
func (h *ProviderHandler) Test(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "provider id must be a valid UUID")
		return
	}
	if h.tester == nil {
		writeError(w, http.StatusServiceUnavailable, "service_unavailable", "provider testing is unavailable")
		return
	}

	ctx := r.Context()
	provider, err := h.store.GetAIProviderByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "provider not found")
			return
		}
		h.log.ErrorContext(ctx, "failed to load provider for test")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load provider")
		return
	}

	apiKey, err := h.cipher.Decrypt(provider.APIKeyEncrypted)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to decrypt provider api key for test", "provider_id", provider.ID)
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to read provider credentials")
		return
	}

	res, err := h.tester.TestProvider(ctx, airuntime.ProviderTestRequest{
		AdapterType: provider.AdapterType,
		BaseURL:     provider.BaseURL,
		APIKey:      apiKey,
		Model:       provider.DefaultModel,
	})
	if err != nil {
		h.audit.Record(ctx, "provider.tested", "owner", "ai_provider", provider.ID, "failed", map[string]any{
			"name":          provider.Name,
			"adapter_type":  provider.AdapterType,
			"api_key_last4": provider.APIKeyLast4,
			"ok":            false,
		})
		switch {
		case errors.Is(err, airuntime.ErrCircuitOpen):
			writeError(w, http.StatusServiceUnavailable, "service_unavailable", "AI runtime is temporarily unavailable; please retry shortly")
		case errors.Is(err, airuntime.ErrTimeout):
			writeError(w, http.StatusGatewayTimeout, "gateway_timeout", "provider test request timed out")
		default:
			writeError(w, http.StatusBadGateway, "bad_gateway", "unable to reach AI runtime for provider test")
		}
		return
	}

	statusLabel := "failed"
	if res.OK {
		statusLabel = "success"
	}
	h.audit.Record(ctx, "provider.tested", "owner", "ai_provider", provider.ID, statusLabel, map[string]any{
		"name":          provider.Name,
		"adapter_type":  provider.AdapterType,
		"api_key_last4": provider.APIKeyLast4,
		"ok":            res.OK,
		"latency_ms":    res.LatencyMS,
	})

	writeJSON(w, http.StatusOK, res)
}

func validateProviderFields(name, adapterType, baseURL, defaultModel string) string {
	if name == "" || len(name) > maxProviderNameLen {
		return "name is required and must be at most 100 characters"
	}
	if adapterType != AdapterOpenAICompatible && adapterType != AdapterGeminiNative {
		return "adapter_type must be one of: openai_compatible, gemini_native"
	}
	if baseURL == "" || len(baseURL) > maxProviderURLLen {
		return "base_url is required and must be at most 512 characters"
	}
	parsed, err := url.ParseRequestURI(baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return "base_url must be a valid http(s) URL without embedded credentials"
	}
	if defaultModel == "" || len(defaultModel) > maxProviderModelLen {
		return "default_model is required and must be at most 128 characters"
	}
	return ""
}

func toProviderResponse(p store.AIProvider) ProviderResponse {
	return ProviderResponse{
		ID:           p.ID,
		Name:         p.Name,
		AdapterType:  p.AdapterType,
		BaseURL:      p.BaseURL,
		APIKeyLast4:  p.APIKeyLast4,
		DefaultModel: p.DefaultModel,
		IsEnabled:    p.IsEnabled,
		IsDefault:    p.IsDefault,
		CreatedAt:    p.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:    p.UpdatedAt.UTC().Format(time.RFC3339),
	}
}
