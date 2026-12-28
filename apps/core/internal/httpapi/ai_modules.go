package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"fala/core/internal/personality"
	"fala/core/internal/prompt"
	"fala/core/internal/store"
)

const maxPromptPreviewSampleRunes = 4000

// BreakerInspector reports the live circuit breaker state for the AI Runtime client.
type BreakerInspector interface {
	BreakerState() string
}

// AIModulesResponse is returned by GET /api/v1/ai/modules.
type AIModulesResponse struct {
	Personality struct {
		Loaded             bool   `json:"loaded"`
		Source             string `json:"source"`
		VersionID          string `json:"version_id,omitempty"`
		VersionLabel       string `json:"version_label,omitempty"`
		VersionOrHash      string `json:"version_or_hash"`
		HasCoreIdentity    bool   `json:"has_core_identity"`
		FewShotCount       int    `json:"few_shot_count"`
		AdaptiveModesCount int    `json:"adaptive_modes_count"`
		PendingEvolutions  int64  `json:"pending_evolutions"`
	} `json:"personality"`
	Expressions struct {
		Enabled         bool     `json:"enabled"`
		ConfiguredCount int      `json:"configured_count"`
		AllowedKeys     []string `json:"allowed_keys"`
	} `json:"expressions"`
	CompanionBehavior struct {
		RelationshipLoaded bool   `json:"relationship_loaded"`
		FamiliarityLevel   string `json:"familiarity_level,omitempty"`
		ActiveActivity     string `json:"active_activity,omitempty"`
		VerifiedEvents     int    `json:"verified_events"`
		InferredEvents     int    `json:"inferred_events"`
		InitiativeLevel    string `json:"initiative_level"`
		ProactiveEnabled   bool   `json:"proactive_enabled"`
		OwnerAvailability  string `json:"owner_availability"`
	} `json:"companion_behavior"`
	PromptAssembler struct {
		Status           string   `json:"status"`
		GuardrailsLocked bool     `json:"guardrails_locked"`
		MemoryFraming    string   `json:"memory_framing"`
		CanonicalLayers  []string `json:"canonical_layers"`
	} `json:"prompt_assembler"`
	MemoryRetrieval struct {
		Provider        string `json:"provider"`
		ActiveMemories  int64  `json:"active_memories"`
		PendingMemories int64  `json:"pending_memories"`
	} `json:"memory_retrieval"`
	MemoryExtractor struct {
		Enabled        bool   `json:"enabled"`
		Mode           string `json:"mode"`
		FailOpen       bool   `json:"fail_open"`
		TimeoutSeconds int    `json:"timeout_seconds"`
	} `json:"memory_extractor"`
	AIRuntime struct {
		Status              string   `json:"status"`
		LatencyMS           int64    `json:"latency_ms"`
		Version             string   `json:"version,omitempty"`
		Error               string   `json:"error,omitempty"`
		Adapters            []string `json:"adapters"`
		CircuitBreakerState string   `json:"circuit_breaker_state"`
	} `json:"ai_runtime"`
	InferenceParams struct {
		Temperature           float64 `json:"ai_temperature"`
		MaxTokens             int     `json:"ai_max_tokens"`
		ContextWindowMessages int     `json:"context_window_messages"`
	} `json:"inference_params"`
	EmergencyStopActive bool `json:"emergency_stop_active"`
}

// PromptPreviewRequest is accepted by POST /api/v1/ai/prompt-preview.
type PromptPreviewRequest struct {
	SampleMessage string `json:"sample_message"`
}

// PromptPreviewResponse is returned by POST /api/v1/ai/prompt-preview.
type PromptPreviewResponse struct {
	SystemPrompt            string              `json:"system_prompt"`
	PersonalitySource       string              `json:"personality_source"`
	PersonalityVersionID    string              `json:"personality_version_id,omitempty"`
	PersonalityVersionLabel string              `json:"personality_version_label,omitempty"`
	PersonalitySHA256       string              `json:"personality_sha256,omitempty"`
	HasCoreIdentity         bool                `json:"has_core_identity"`
	FewShotCount            int                 `json:"few_shot_count"`
	AdaptiveModesCount      int                 `json:"adaptive_modes_count"`
	ExpressionEnabled       bool                `json:"expression_enabled"`
	AllowedExpressions      []string            `json:"allowed_expressions"`
	HasRelationshipContext  bool                `json:"has_relationship_context"`
	ActiveActivityTitle     string              `json:"active_activity_title,omitempty"`
	VerifiedContextCount    int                 `json:"verified_context_count"`
	InferredContextCount    int                 `json:"inferred_context_count"`
	RetrievedMemories       []prompt.MemoryItem `json:"retrieved_memories"`
	GuardrailsLocked        bool                `json:"guardrails_locked"`
	AITemperature           float64             `json:"ai_temperature"`
	AIMaxTokens             int                 `json:"ai_max_tokens"`
	ContextWindowMessages   int                 `json:"context_window_messages"`
}

// AIModulesHandler serves GET /api/v1/ai/modules and POST /api/v1/ai/prompt-preview.
type AIModulesHandler struct {
	store       store.Store
	loader      *personality.Loader
	assembler   *prompt.Assembler
	aiHealth    AIRuntimeChecker
	breaker     BreakerInspector
	healthLimit time.Duration
	log         *slog.Logger
}

// NewAIModulesHandler constructs an AIModulesHandler.
func NewAIModulesHandler(
	st store.Store,
	loader *personality.Loader,
	assembler *prompt.Assembler,
	aiHealth AIRuntimeChecker,
	breaker BreakerInspector,
	healthTimeout time.Duration,
	log *slog.Logger,
) *AIModulesHandler {
	if healthTimeout <= 0 {
		healthTimeout = 3 * time.Second
	}
	return &AIModulesHandler{
		store:       st,
		loader:      loader,
		assembler:   assembler,
		aiHealth:    aiHealth,
		breaker:     breaker,
		healthLimit: healthTimeout,
		log:         log,
	}
}

// ListModules handles GET /api/v1/ai/modules.
func (h *AIModulesHandler) ListModules(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	settings, err := loadEffectiveSettings(ctx, h.store, h.loader)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to load settings for ai modules inspector")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load AI modules status")
		return
	}

	metrics, err := h.store.GetOverviewMetrics(ctx)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to load memory metrics for ai modules inspector")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load AI modules status")
		return
	}

	var resp AIModulesResponse
	resp.PromptAssembler.Status = "active"
	resp.PromptAssembler.GuardrailsLocked = true
	resp.PromptAssembler.MemoryFraming = "unprivileged_reference_data_only"
	resp.PromptAssembler.CanonicalLayers = []string{
		"locked_security_guardrails",
		"layer_1_core_identity",
		"layer_2_character_personality",
		"layer_3_emotional_expressions",
		"layer_4_relationship_context",
		"layer_5_adaptive_behavior",
		"companion_activity_and_context_events",
		"fts_memories_unprivileged",
	}

	resp.MemoryRetrieval.Provider = "FTSMemoryContextProvider (PostgreSQL search_tsv)"
	resp.MemoryRetrieval.ActiveMemories = metrics.ActiveMemories
	resp.MemoryRetrieval.PendingMemories = metrics.PendingMemories
	resp.Personality.PendingEvolutions = metrics.PendingEvolutions

	resp.MemoryExtractor.Enabled = settings.MemoryExtractionEnabled
	resp.MemoryExtractor.Mode = settings.MemoryMode
	resp.MemoryExtractor.FailOpen = true
	resp.MemoryExtractor.TimeoutSeconds = 10

	resp.InferenceParams.Temperature = settings.AITemperature
	resp.InferenceParams.MaxTokens = settings.AIMaxTokens
	resp.InferenceParams.ContextWindowMessages = settings.ContextWindowMessages
	resp.EmergencyStopActive = settings.EmergencyStopActive

	resp.Expressions.Enabled = settings.ExpressionEnabled
	resp.Expressions.AllowedKeys = []string{}

	if activeVer, verErr := h.store.GetActivePersonalityVersion(ctx); verErr == nil {
		fewShot := personality.ParseFewShotJSON(activeVer.FewShotExamplesJSON)
		exprs := personality.ParseExpressionsJSON(activeVer.ExpressionsJSON)
		modes := personality.ParseAdaptiveModesJSON(activeVer.AdaptiveModesJSON)
		resp.Personality.Loaded = true
		resp.Personality.Source = activeVer.Source
		resp.Personality.VersionID = activeVer.ID
		resp.Personality.VersionLabel = activeVer.VersionLabel
		resp.Personality.VersionOrHash = activeVer.ContentSHA256
		resp.Personality.HasCoreIdentity = strings.TrimSpace(activeVer.CoreIdentityMarkdown) != ""
		resp.Personality.FewShotCount = len(fewShot)
		resp.Personality.AdaptiveModesCount = len(modes)
		resp.Expressions.ConfiguredCount = len(exprs)
		for _, ex := range exprs {
			if key, kErr := personality.ValidateExpressionKey(ex.Key); kErr == nil {
				resp.Expressions.AllowedKeys = append(resp.Expressions.AllowedKeys, key)
			}
		}
	} else if !errors.Is(verErr, store.ErrNotFound) {
		h.log.ErrorContext(ctx, "failed to load active personality for ai modules inspector")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load AI modules status")
		return
	} else if h.loader != nil && h.loader.Status().Loaded {
		st := h.loader.Status()
		resp.Personality.Loaded = true
		resp.Personality.Source = "file_baseline"
		resp.Personality.VersionOrHash = st.VersionOrHash
	} else {
		resp.Personality.Loaded = false
		resp.Personality.Source = "neutral_unconfigured"
	}

	// Companion behavior & initiative status
	if rc, rcErr := h.store.GetRelationshipContext(ctx, store.DefaultRelationshipContextID); rcErr == nil {
		resp.CompanionBehavior.RelationshipLoaded = true
		resp.CompanionBehavior.FamiliarityLevel = rc.FamiliarityLevel
	}
	if act, actErr := h.store.GetActiveActivityContext(ctx); actErr == nil {
		resp.CompanionBehavior.ActiveActivity = act.Title
	}
	if ceRows, ceErr := h.store.ListContextEvents(ctx, "", "", 20, 0); ceErr == nil {
		for _, ev := range ceRows {
			if ev.Reliability == "verified" {
				resp.CompanionBehavior.VerifiedEvents++
			} else if ev.Reliability == "inferred" {
				resp.CompanionBehavior.InferredEvents++
			}
		}
	}
	if pol, polErr := h.store.GetInitiativePolicy(ctx, store.DefaultInitiativePolicyID); polErr == nil {
		resp.CompanionBehavior.InitiativeLevel = pol.Level
		resp.CompanionBehavior.ProactiveEnabled = pol.ProactiveEnabled
		resp.CompanionBehavior.OwnerAvailability = pol.OwnerAvailability
	} else {
		resp.CompanionBehavior.InitiativeLevel = "balanced"
		resp.CompanionBehavior.ProactiveEnabled = true
		resp.CompanionBehavior.OwnerAvailability = "available"
	}

	resp.AIRuntime.Adapters = []string{"openai_compatible", "gemini_native"}
	if h.breaker != nil {
		resp.AIRuntime.CircuitBreakerState = h.breaker.BreakerState()
	} else {
		resp.AIRuntime.CircuitBreakerState = "closed"
	}

	if h.aiHealth != nil {
		probeCtx, cancel := context.WithTimeout(ctx, h.healthLimit)
		start := time.Now()
		res, probeErr := h.aiHealth.Health(probeCtx)
		cancel()
		resp.AIRuntime.LatencyMS = time.Since(start).Milliseconds()
		if probeErr != nil {
			resp.AIRuntime.Status = "error"
			resp.AIRuntime.Error = classifyAIError(probeErr)
		} else {
			resp.AIRuntime.Status = "ok"
			resp.AIRuntime.Version = res.Version
		}
	} else {
		resp.AIRuntime.Status = "unconfigured"
	}

	writeJSON(w, http.StatusOK, resp)
}

// PromptPreview handles POST /api/v1/ai/prompt-preview.
func (h *AIModulesHandler) PromptPreview(w http.ResponseWriter, r *http.Request) {
	var req PromptPreviewRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}
	sample := strings.TrimSpace(req.SampleMessage)
	if utf8.RuneCountInString(sample) > maxPromptPreviewSampleRunes {
		writeError(w, http.StatusBadRequest, "validation_error", "sample_message must be at most 4000 characters")
		return
	}

	ctx := r.Context()
	settings, err := loadEffectiveSettings(ctx, h.store, h.loader)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to load settings for prompt preview")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to assemble prompt preview")
		return
	}

	if h.assembler == nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "prompt assembler is unavailable")
		return
	}

	assembled, err := h.assembler.Assemble(ctx, sample, prompt.BuildOptions{
		ExpressionEnabled: settings.ExpressionEnabled,
	})
	if err != nil {
		h.log.ErrorContext(ctx, "failed to assemble prompt preview")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to assemble prompt preview")
		return
	}

	writeJSON(w, http.StatusOK, PromptPreviewResponse{
		SystemPrompt:            assembled.SystemPrompt,
		PersonalitySource:       assembled.PersonalitySource,
		PersonalityVersionID:    assembled.PersonalityVersionID,
		PersonalityVersionLabel: assembled.PersonalityVersionLabel,
		PersonalitySHA256:       assembled.PersonalitySHA256,
		HasCoreIdentity:         assembled.HasCoreIdentity,
		FewShotCount:            assembled.FewShotCount,
		AdaptiveModesCount:      assembled.AdaptiveModesCount,
		ExpressionEnabled:       assembled.ExpressionEnabled,
		AllowedExpressions:      assembled.AllowedExpressions,
		HasRelationshipContext:  assembled.HasRelationshipContext,
		ActiveActivityTitle:     assembled.ActiveActivityTitle,
		VerifiedContextCount:    assembled.VerifiedContextCount,
		InferredContextCount:    assembled.InferredContextCount,
		RetrievedMemories:       assembled.RetrievedMemories,
		GuardrailsLocked:        assembled.GuardrailsLocked,
		AITemperature:           settings.AITemperature,
		AIMaxTokens:             settings.AIMaxTokens,
		ContextWindowMessages:   settings.ContextWindowMessages,
	})
}
