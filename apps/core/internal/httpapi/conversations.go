package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"fala/core/internal/airuntime"
	"fala/core/internal/prompt"
	"fala/core/internal/security"
	"fala/core/internal/store"
)

const (
	defaultListLimit = 50
	maxListLimit     = 200

	maxConversationTitleLen = 200
	maxMessageContentRunes  = 32000
)

// ChatCompleter abstracts POST /internal/v1/chat/complete against the AI Runtime.
type ChatCompleter interface {
	CompleteChat(ctx context.Context, payload airuntime.ChatCompleteRequest) (airuntime.ChatCompleteResponse, error)
}

// OptionalString distinguishes omitted JSON fields from explicit null or string values.
type OptionalString struct {
	Set   bool
	Value *string
}

// UnmarshalJSON tracks whether a field was present in JSON and whether it was null.
func (o *OptionalString) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Value = nil
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	o.Value = &s
	return nil
}

// ConversationResponse is the external DTO for a conversation.
type ConversationResponse struct {
	ID                 string  `json:"id"`
	Title              string  `json:"title"`
	OverrideProviderID *string `json:"override_provider_id"`
	OverrideModel      *string `json:"override_model"`
	ArchivedAt         *string `json:"archived_at"`
	CreatedAt          string  `json:"created_at"`
	UpdatedAt          string  `json:"updated_at"`
}

// ConversationsListResponse is returned by GET /api/v1/conversations.
type ConversationsListResponse struct {
	Items  []ConversationResponse `json:"items"`
	Total  int64                  `json:"total"`
	Limit  int                    `json:"limit"`
	Offset int                    `json:"offset"`
}

// CreateConversationRequest is accepted by POST /api/v1/conversations.
type CreateConversationRequest struct {
	Title              string  `json:"title"`
	OverrideProviderID *string `json:"override_provider_id"`
	OverrideModel      *string `json:"override_model"`
}

// UpdateConversationRequest is accepted by PATCH /api/v1/conversations/{id}.
type UpdateConversationRequest struct {
	Title              *string        `json:"title"`
	OverrideProviderID OptionalString `json:"override_provider_id"`
	OverrideModel      OptionalString `json:"override_model"`
	Archived           *bool          `json:"archived"`
}

// MessageResponse is the external DTO for a persisted message.
type MessageResponse struct {
	ID             string          `json:"id"`
	ConversationID string          `json:"conversation_id"`
	Role           string          `json:"role"`
	Content        string          `json:"content"`
	ProviderID     *string         `json:"provider_id"`
	ModelUsed      *string         `json:"model_used"`
	Usage          json.RawMessage `json:"usage"`
	LatencyMS      *int32          `json:"latency_ms"`
	Expression     *string         `json:"expression"`
	CreatedAt      string          `json:"created_at"`
}

// MessagesListResponse is returned by GET /api/v1/conversations/{id}/messages.
type MessagesListResponse struct {
	Items  []MessageResponse `json:"items"`
	Total  int64             `json:"total"`
	Limit  int               `json:"limit"`
	Offset int               `json:"offset"`
}

// SendMessageRequest is accepted by POST /api/v1/conversations/{id}/messages.
type SendMessageRequest struct {
	Content    string  `json:"content"`
	ProviderID *string `json:"provider_id"`
	Model      *string `json:"model"`
}

// MemoryCaptureSummary reports how AI-extracted memory candidates were handled on this turn.
type MemoryCaptureSummary struct {
	Mode         string `json:"mode"`
	SavedCount   int    `json:"saved_count"`
	PendingCount int    `json:"pending_count"`
}

// SendMessageResponse is returned by POST /api/v1/conversations/{id}/messages.
type SendMessageResponse struct {
	OwnerMessage     MessageResponse      `json:"owner_message"`
	AssistantMessage MessageResponse      `json:"assistant_message"`
	MemoryCapture    MemoryCaptureSummary `json:"memory_capture"`
}

// ConversationHandler implements /api/v1/conversations and /api/v1/conversations/{id}/messages.
type ConversationHandler struct {
	store     store.Store
	cipher    *security.Cipher
	ai        ChatCompleter
	assembler *prompt.Assembler
	audit     *AuditWriter
	now       func() time.Time
	log       *slog.Logger
}

// NewConversationHandler constructs a ConversationHandler.
func NewConversationHandler(
	st store.Store,
	cipher *security.Cipher,
	ai ChatCompleter,
	assembler *prompt.Assembler,
	audit *AuditWriter,
	log *slog.Logger,
) *ConversationHandler {
	return &ConversationHandler{
		store:     st,
		cipher:    cipher,
		ai:        ai,
		assembler: assembler,
		audit:     audit,
		now:       func() time.Time { return time.Now().UTC() },
		log:       log,
	}
}

// List handles GET /api/v1/conversations.
func (h *ConversationHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	archivedFilter := "active"
	switch strings.ToLower(strings.TrimSpace(q.Get("archived"))) {
	case "", "false":
		archivedFilter = "active"
	case "true":
		archivedFilter = "archived"
	case "all":
		archivedFilter = "all"
	default:
		writeError(w, http.StatusBadRequest, "validation_error", "archived must be true, false, or all")
		return
	}

	limit, offset, ok := parsePagination(w, r)
	if !ok {
		return
	}

	rows, total, err := h.store.ListConversations(r.Context(), archivedFilter, int32(limit), int32(offset))
	if err != nil {
		h.log.ErrorContext(r.Context(), "failed to list conversations")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to list conversations")
		return
	}

	items := make([]ConversationResponse, 0, len(rows))
	for _, c := range rows {
		items = append(items, toConversationResponse(c))
	}

	writeJSON(w, http.StatusOK, ConversationsListResponse{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	})
}

// Create handles POST /api/v1/conversations.
func (h *ConversationHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateConversationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	title := strings.TrimSpace(req.Title)
	if utf8.RuneCountInString(title) > maxConversationTitleLen {
		writeError(w, http.StatusBadRequest, "validation_error", "title must be at most 200 characters")
		return
	}

	ctx := r.Context()
	overrideProviderID, statusCode, errMsg := h.validateOptionalProviderID(ctx, req.OverrideProviderID)
	if errMsg != "" {
		writeError(w, statusCode, "validation_error", errMsg)
		return
	}

	overrideModel, errMsg := normalizeOptionalModel(req.OverrideModel)
	if errMsg != "" {
		writeError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}

	created, err := h.store.CreateConversation(ctx, store.CreateConversationInput{
		Title:              title,
		OverrideProviderID: overrideProviderID,
		OverrideModel:      overrideModel,
		Now:                h.now().UTC(),
	})
	if err != nil {
		h.log.ErrorContext(ctx, "failed to create conversation")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to create conversation")
		return
	}

	writeJSON(w, http.StatusCreated, toConversationResponse(created))
}

// Update handles PATCH /api/v1/conversations/{id}.
func (h *ConversationHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "conversation id must be a valid UUID")
		return
	}

	var req UpdateConversationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}
	if req.Title == nil && !req.OverrideProviderID.Set && !req.OverrideModel.Set && req.Archived == nil {
		writeError(w, http.StatusBadRequest, "validation_error", "at least one field must be provided")
		return
	}

	ctx := r.Context()
	existing, err := h.store.GetConversationByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "conversation not found")
			return
		}
		h.log.ErrorContext(ctx, "failed to load conversation")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update conversation")
		return
	}

	title := existing.Title
	if req.Title != nil {
		title = strings.TrimSpace(*req.Title)
		if utf8.RuneCountInString(title) > maxConversationTitleLen {
			writeError(w, http.StatusBadRequest, "validation_error", "title must be at most 200 characters")
			return
		}
	}

	overrideProviderID := existing.OverrideProviderID
	if req.OverrideProviderID.Set {
		validatedID, statusCode, errMsg := h.validateOptionalProviderID(ctx, req.OverrideProviderID.Value)
		if errMsg != "" {
			writeError(w, statusCode, "validation_error", errMsg)
			return
		}
		overrideProviderID = validatedID
	}

	overrideModel := existing.OverrideModel
	if req.OverrideModel.Set {
		validatedModel, errMsg := normalizeOptionalModel(req.OverrideModel.Value)
		if errMsg != "" {
			writeError(w, http.StatusBadRequest, "validation_error", errMsg)
			return
		}
		overrideModel = validatedModel
	}

	now := h.now().UTC()
	archivedAt := existing.ArchivedAt
	if req.Archived != nil {
		if *req.Archived {
			if archivedAt == nil {
				t := now
				archivedAt = &t
			}
		} else {
			archivedAt = nil
		}
	}

	updated, err := h.store.UpdateConversation(ctx, store.UpdateConversationInput{
		ID:                 existing.ID,
		Title:              title,
		OverrideProviderID: overrideProviderID,
		OverrideModel:      overrideModel,
		ArchivedAt:         archivedAt,
		Now:                now,
	})
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "conversation not found")
			return
		}
		h.log.ErrorContext(ctx, "failed to update conversation")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update conversation")
		return
	}

	writeJSON(w, http.StatusOK, toConversationResponse(updated))
}

// Delete handles DELETE /api/v1/conversations/{id}.
func (h *ConversationHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "conversation id must be a valid UUID")
		return
	}

	if err := h.store.DeleteConversation(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "conversation not found")
			return
		}
		h.log.ErrorContext(r.Context(), "failed to delete conversation")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to delete conversation")
		return
	}

	h.audit.Record(r.Context(), "conversation.deleted", "owner", "conversation", id, "success", nil)
	w.WriteHeader(http.StatusNoContent)
}

// ListMessages handles GET /api/v1/conversations/{id}/messages.
func (h *ConversationHandler) ListMessages(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "conversation id must be a valid UUID")
		return
	}

	limit, offset, ok := parsePagination(w, r)
	if !ok {
		return
	}

	ctx := r.Context()
	if _, err := h.store.GetConversationByID(ctx, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "conversation not found")
			return
		}
		h.log.ErrorContext(ctx, "failed to check conversation existence")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load messages")
		return
	}

	rows, total, err := h.store.ListMessagesByConversation(ctx, id, int32(limit), int32(offset))
	if err != nil {
		h.log.ErrorContext(ctx, "failed to list messages")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load messages")
		return
	}

	items := make([]MessageResponse, 0, len(rows))
	for _, m := range rows {
		items = append(items, toMessageResponse(m))
	}

	writeJSON(w, http.StatusOK, MessagesListResponse{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	})
}

// SendMessage handles POST /api/v1/conversations/{id}/messages.
func (h *ConversationHandler) SendMessage(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "conversation id must be a valid UUID")
		return
	}

	var req SendMessageRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	content := strings.TrimSpace(req.Content)
	if content == "" || utf8.RuneCountInString(content) > maxMessageContentRunes {
		writeError(w, http.StatusBadRequest, "validation_error", "content is required and must be at most 32000 characters")
		return
	}

	reqModel, modelErr := normalizeOptionalModel(req.Model)
	if modelErr != "" {
		writeError(w, http.StatusBadRequest, "validation_error", modelErr)
		return
	}

	if h.ai == nil {
		writeError(w, http.StatusServiceUnavailable, "service_unavailable", "AI runtime client is unavailable")
		return
	}

	ctx := r.Context()

	effectiveSettings, settingsErr := loadEffectiveSettings(ctx, h.store, nil)
	if settingsErr == nil && effectiveSettings.EmergencyStopActive {
		writeError(w, http.StatusServiceUnavailable, "emergency_stop_active", "emergency stop is active; AI chat completions are blocked until reset by Owner")
		return
	}

	conv, err := h.store.GetConversationByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "conversation not found")
			return
		}
		h.log.ErrorContext(ctx, "failed to load conversation")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load conversation")
		return
	}

	// Resolve provider & model priority (D-028): request override -> conversation override -> default enabled provider.
	provider, modelUsed, statusCode, errCode, errMsg := h.resolveProviderAndModel(ctx, conv, req.ProviderID, reqModel)
	if errMsg != "" {
		writeError(w, statusCode, errCode, errMsg)
		return
	}

	apiKey, err := h.cipher.Decrypt(provider.APIKeyEncrypted)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to decrypt provider api key", "provider_id", provider.ID)
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to load provider credentials")
		return
	}

	// Persist Owner message BEFORE calling AI Runtime so user input is never lost on upstream failure.
	ownerMsg, err := h.store.CreateMessage(ctx, store.CreateMessageInput{
		ConversationID: conv.ID,
		Role:           "user",
		Content:        content,
		UsageJSON:      []byte("{}"),
	})
	if err != nil {
		h.log.ErrorContext(ctx, "failed to persist owner message")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to save message")
		return
	}
	_ = h.store.TouchConversationUpdatedAt(ctx, conv.ID, h.now().UTC())

	contextLimit := effectiveSettings.ContextWindowMessages
	if contextLimit < MinContextWindowMessages || contextLimit > MaxContextWindowMessages {
		contextLimit = DefaultContextWindowMessages
	}
	recent, err := h.store.ListRecentMessagesForContext(ctx, conv.ID, int32(contextLimit))
	if err != nil {
		h.log.ErrorContext(ctx, "failed to load recent conversation context")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to prepare conversation context")
		return
	}

	aiMessages := make([]airuntime.ChatMessage, 0, len(recent))
	for _, m := range recent {
		switch m.Role {
		case "user":
			aiMessages = append(aiMessages, airuntime.ChatMessage{Role: "owner", Content: m.Content})
		case "assistant":
			aiMessages = append(aiMessages, airuntime.ChatMessage{Role: "assistant", Content: m.Content})
		}
	}
	if len(aiMessages) == 0 {
		aiMessages = append(aiMessages, airuntime.ChatMessage{Role: "owner", Content: content})
	}

	systemPrompt := prompt.NeutralSystemPrompt
	var allowedExpressions []string
	if h.assembler != nil {
		assembled, err := h.assembler.Assemble(ctx, content, prompt.BuildOptions{
			ExpressionEnabled: effectiveSettings.ExpressionEnabled,
		})
		if err != nil {
			h.log.ErrorContext(ctx, "failed to assemble system prompt")
			writeError(w, http.StatusInternalServerError, "internal_error", "unable to assemble prompt")
			return
		}
		systemPrompt = assembled.SystemPrompt
		allowedExpressions = assembled.AllowedExpressions
	}

	tempVal := effectiveSettings.AITemperature
	maxTokensVal := effectiveSettings.AIMaxTokens
	completion, err := h.ai.CompleteChat(ctx, airuntime.ChatCompleteRequest{
		SystemPrompt: systemPrompt,
		Messages:     aiMessages,
		Provider: airuntime.ProviderConfig{
			AdapterType: provider.AdapterType,
			BaseURL:     provider.BaseURL,
			APIKey:      apiKey,
			Model:       modelUsed,
		},
		ExtractMemoryCandidates: effectiveSettings.MemoryExtractionEnabled,
		Temperature:             &tempVal,
		MaxTokens:               &maxTokensVal,
		AllowedExpressions:      allowedExpressions,
	})
	if err != nil {
		switch {
		case errors.Is(err, airuntime.ErrTimeout):
			writeError(w, http.StatusGatewayTimeout, "gateway_timeout", "AI provider request timed out; your message was saved")
		case errors.Is(err, airuntime.ErrCircuitOpen):
			writeError(w, http.StatusServiceUnavailable, "service_unavailable", "AI runtime is temporarily unavailable; your message was saved")
		default:
			writeError(w, http.StatusBadGateway, "bad_gateway", "AI provider failed to generate a reply; your message was saved")
		}
		return
	}

	usageBytes, err := json.Marshal(completion.Usage)
	if err != nil {
		usageBytes = []byte("{}")
	}
	latencyVal := int32(completion.LatencyMS)
	if latencyVal < 0 {
		latencyVal = 0
	}
	provID := provider.ID
	modelCopy := modelUsed
	validatedExpr := validateReturnedExpression(completion.Expression, allowedExpressions)

	assistantMsg, err := h.store.CreateMessage(ctx, store.CreateMessageInput{
		ConversationID: conv.ID,
		Role:           "assistant",
		Content:        completion.Reply,
		ProviderID:     &provID,
		ModelUsed:      &modelCopy,
		UsageJSON:      usageBytes,
		LatencyMS:      &latencyVal,
		Expression:     validatedExpr,
	})
	if err != nil {
		h.log.ErrorContext(ctx, "failed to persist assistant message")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to save assistant reply")
		return
	}
	_ = h.store.TouchConversationUpdatedAt(ctx, conv.ID, h.now().UTC())

	captureSummary := h.persistMemoryCandidates(ctx, ownerMsg.ID, completion.MemoryCandidates)
	h.persistEvolutionProposals(ctx, ownerMsg.ID, completion.EvolutionProposals)

	writeJSON(w, http.StatusCreated, SendMessageResponse{
		OwnerMessage:     toMessageResponse(ownerMsg),
		AssistantMessage: toMessageResponse(assistantMsg),
		MemoryCapture:    captureSummary,
	})
}

func (h *ConversationHandler) persistEvolutionProposals(
	ctx context.Context,
	sourceMessageID string,
	proposals []airuntime.EvolutionProposal,
) {
	if len(proposals) == 0 {
		return
	}
	const maxProposalsPerTurn = 2
	saved := 0
	for _, prop := range proposals {
		if saved >= maxProposalsPerTurn {
			break
		}
		layer := strings.ToLower(strings.TrimSpace(prop.TargetLayer))
		if !isAllowedEvolutionTargetLayer(layer) {
			continue
		}
		change := strings.TrimSpace(prop.ProposedChange)
		if change == "" || utf8.RuneCountInString(change) > maxEvolutionChangeRunes || containsLikelySecret(change) {
			continue
		}
		rationale := strings.TrimSpace(prop.Rationale)
		if utf8.RuneCountInString(rationale) > maxEvolutionRationaleRunes {
			rationale = string([]rune(rationale)[:maxEvolutionRationaleRunes])
		}
		srcID := sourceMessageID
		if _, err := h.store.CreateEvolutionProposal(ctx, store.CreateEvolutionProposalInput{
			TargetLayer:     layer,
			ProposedChange:  change,
			Rationale:       rationale,
			Source:          "ai_proposed",
			SourceMessageID: &srcID,
		}); err != nil {
			h.log.WarnContext(ctx, "failed to persist AI evolution proposal (fail-open)")
			continue
		}
		saved++
	}
}

func validateReturnedExpression(raw *string, allowed []string) *string {
	if raw == nil || len(allowed) == 0 {
		return nil
	}
	candidate := strings.ToLower(strings.TrimSpace(*raw))
	if candidate == "" {
		return nil
	}
	for _, key := range allowed {
		if strings.EqualFold(key, candidate) {
			matched := key
			return &matched
		}
	}
	return nil
}

func (h *ConversationHandler) persistMemoryCandidates(
	ctx context.Context,
	sourceMessageID string,
	candidates []airuntime.MemoryCandidate,
) MemoryCaptureSummary {
	mode := h.loadMemoryMode(ctx)
	summary := MemoryCaptureSummary{Mode: mode}
	if len(candidates) == 0 {
		return summary
	}

	const maxCandidatesPerTurn = 5
	targetStatus := "pending"
	if mode == MemoryModeAutoSave {
		targetStatus = "active"
	}

	seen := make(map[string]struct{}, len(candidates))
	processed := 0
	for _, cand := range candidates {
		if processed >= maxCandidatesPerTurn {
			break
		}
		category := strings.ToLower(strings.TrimSpace(cand.Category))
		if !isValidMemoryCategory(category) {
			continue
		}
		content := normalizeMemoryContent(cand.Content)
		if content == "" || utf8.RuneCountInString(content) > maxMemoryContentRunes {
			continue
		}
		if containsLikelySecret(content) {
			continue
		}

		normKey := strings.ToLower(content)
		if _, dup := seen[normKey]; dup {
			continue
		}

		exists, err := h.store.ExistsDuplicateActiveOrPendingMemory(ctx, content)
		if err != nil {
			h.log.WarnContext(ctx, "memory candidate deduplication check failed; skipping candidate")
			continue
		}
		if exists {
			continue
		}

		conf := cand.Confidence
		if math.IsNaN(conf) || math.IsInf(conf, 0) {
			conf = 0.7
		}
		if conf < 0.0 {
			conf = 0.0
		} else if conf > 1.0 {
			conf = 1.0
		}

		srcMsgID := sourceMessageID
		if _, err := h.store.CreateMemory(ctx, store.CreateMemoryInput{
			Category:        category,
			Content:         content,
			Source:          "ai_inferred",
			Status:          targetStatus,
			Verified:        false,
			Confidence:      conf,
			SourceMessageID: &srcMsgID,
			Now:             h.now().UTC(),
		}); err != nil {
			// Fail-open: never fail a valid chat reply because of memory persistence errors.
			h.log.WarnContext(ctx, "failed to persist extracted memory candidate")
			continue
		}

		seen[normKey] = struct{}{}
		processed++
		if targetStatus == "active" {
			summary.SavedCount++
		} else {
			summary.PendingCount++
		}
	}
	return summary
}

func (h *ConversationHandler) loadMemoryMode(ctx context.Context) string {
	rows, err := h.store.ListSystemSettings(ctx)
	if err != nil {
		return MemoryModeApprovalRequired
	}
	for _, row := range rows {
		if row.Key == SettingKeyMemoryMode {
			var mode string
			if err := json.Unmarshal(row.ValueJSON, &mode); err == nil &&
				(mode == MemoryModeApprovalRequired || mode == MemoryModeAutoSave) {
				return mode
			}
		}
	}
	return MemoryModeApprovalRequired
}

func containsLikelySecret(content string) bool {
	lower := strings.ToLower(content)
	return strings.Contains(lower, "sk-") ||
		strings.Contains(content, "AIza") ||
		strings.Contains(lower, "-----begin") ||
		strings.Contains(lower, "bearer ")
}

func (h *ConversationHandler) resolveProviderAndModel(
	ctx context.Context,
	conv store.Conversation,
	reqProviderID *string,
	reqModel *string,
) (store.AIProvider, string, int, string, string) {
	var (
		provider            store.AIProvider
		err                 error
		usedRequestProvider bool
	)

	if reqProviderID != nil && strings.TrimSpace(*reqProviderID) != "" {
		pid := strings.TrimSpace(*reqProviderID)
		if _, parseErr := store.ParseUUID(pid); parseErr != nil {
			return store.AIProvider{}, "", http.StatusBadRequest, "validation_error", "provider_id must be a valid UUID"
		}
		provider, err = h.store.GetAIProviderByID(ctx, pid)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return store.AIProvider{}, "", http.StatusUnprocessableEntity, "provider_not_found", "requested AI provider does not exist"
			}
			h.log.ErrorContext(ctx, "failed to fetch requested provider")
			return store.AIProvider{}, "", http.StatusInternalServerError, "internal_error", "unable to resolve AI provider"
		}
		if !provider.IsEnabled {
			return store.AIProvider{}, "", http.StatusUnprocessableEntity, "provider_disabled", "requested AI provider is disabled"
		}
		usedRequestProvider = true
	} else if conv.OverrideProviderID != nil && strings.TrimSpace(*conv.OverrideProviderID) != "" {
		provider, err = h.store.GetAIProviderByID(ctx, *conv.OverrideProviderID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return store.AIProvider{}, "", http.StatusUnprocessableEntity, "provider_not_found", "conversation override AI provider no longer exists"
			}
			h.log.ErrorContext(ctx, "failed to fetch conversation override provider")
			return store.AIProvider{}, "", http.StatusInternalServerError, "internal_error", "unable to resolve AI provider"
		}
		if !provider.IsEnabled {
			return store.AIProvider{}, "", http.StatusUnprocessableEntity, "provider_disabled", "conversation override AI provider is disabled"
		}
	} else {
		provider, err = h.store.GetDefaultEnabledAIProvider(ctx)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return store.AIProvider{}, "", http.StatusUnprocessableEntity, "no_default_provider", "no enabled default AI provider is configured"
			}
			h.log.ErrorContext(ctx, "failed to fetch default enabled provider")
			return store.AIProvider{}, "", http.StatusInternalServerError, "internal_error", "unable to resolve AI provider"
		}
	}

	modelUsed := provider.DefaultModel
	if reqModel != nil && *reqModel != "" {
		modelUsed = *reqModel
	} else if !usedRequestProvider && conv.OverrideModel != nil && strings.TrimSpace(*conv.OverrideModel) != "" {
		modelUsed = strings.TrimSpace(*conv.OverrideModel)
	}

	return provider, modelUsed, 0, "", ""
}

func (h *ConversationHandler) loadContextWindowLimit(ctx context.Context) int {
	limit := DefaultContextWindowMessages
	rows, err := h.store.ListSystemSettings(ctx)
	if err != nil {
		return limit
	}
	for _, row := range rows {
		if row.Key == SettingKeyContextWindowMessages {
			var v int
			if err := json.Unmarshal(row.ValueJSON, &v); err == nil &&
				v >= MinContextWindowMessages && v <= MaxContextWindowMessages {
				return v
			}
		}
	}
	return limit
}

func (h *ConversationHandler) validateOptionalProviderID(ctx context.Context, raw *string) (*string, int, string) {
	if raw == nil {
		return nil, 0, ""
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, 0, ""
	}
	if _, err := store.ParseUUID(trimmed); err != nil {
		return nil, http.StatusBadRequest, "override_provider_id must be a valid UUID"
	}
	if _, err := h.store.GetAIProviderByID(ctx, trimmed); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, http.StatusBadRequest, "override_provider_id references a non-existent provider"
		}
		h.log.ErrorContext(ctx, "failed to verify override provider")
		return nil, http.StatusInternalServerError, "unable to verify provider"
	}
	return &trimmed, 0, ""
}

func normalizeOptionalModel(raw *string) (*string, string) {
	if raw == nil {
		return nil, ""
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, ""
	}
	if len(trimmed) > maxProviderModelLen {
		return nil, "model must be at most 128 characters"
	}
	return &trimmed, ""
}

func parsePagination(w http.ResponseWriter, r *http.Request) (int, int, bool) {
	q := r.URL.Query()
	limit := defaultListLimit
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > maxListLimit {
			writeError(w, http.StatusBadRequest, "validation_error", "limit must be an integer between 1 and 200")
			return 0, 0, false
		}
		limit = v
	}

	offset := 0
	if raw := strings.TrimSpace(q.Get("offset")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			writeError(w, http.StatusBadRequest, "validation_error", "offset must be a non-negative integer")
			return 0, 0, false
		}
		offset = v
	}
	return limit, offset, true
}

func toConversationResponse(c store.Conversation) ConversationResponse {
	var archivedStr *string
	if c.ArchivedAt != nil {
		s := c.ArchivedAt.UTC().Format(time.RFC3339)
		archivedStr = &s
	}
	return ConversationResponse{
		ID:                 c.ID,
		Title:              c.Title,
		OverrideProviderID: c.OverrideProviderID,
		OverrideModel:      c.OverrideModel,
		ArchivedAt:         archivedStr,
		CreatedAt:          c.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:          c.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func toMessageResponse(m store.Message) MessageResponse {
	usage := m.UsageJSON
	if len(usage) == 0 || !json.Valid(usage) {
		usage = []byte("{}")
	}
	return MessageResponse{
		ID:             m.ID,
		ConversationID: m.ConversationID,
		Role:           m.Role,
		Content:        m.Content,
		ProviderID:     m.ProviderID,
		ModelUsed:      m.ModelUsed,
		Usage:          json.RawMessage(usage),
		LatencyMS:      m.LatencyMS,
		Expression:     m.Expression,
		CreatedAt:      m.CreatedAt.UTC().Format(time.RFC3339),
	}
}
