package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"fala/core/internal/personality"
	"fala/core/internal/store"
)

const (
	maxEvolutionChangeRunes    = 2000
	maxEvolutionRationaleRunes = 1000
	maxRelationshipListItems   = 50
	maxRelationshipItemRunes   = 300
)

// SeedCBSBaselineResponse is returned by POST /api/v1/personality/seed-cbs-baseline.
type SeedCBSBaselineResponse struct {
	Created bool                     `json:"created"`
	Version PersonalityVersionDetail `json:"version"`
}

// RelationshipContextResponse is the external DTO for Layer 4 (relationship_contexts).
type RelationshipContextResponse struct {
	ID                       string          `json:"id"`
	FamiliarityLevel         string          `json:"familiarity_level"`
	CommunicationPreferences json.RawMessage `json:"communication_preferences"`
	Boundaries               []string        `json:"boundaries"`
	ConversationalHabits     []string        `json:"conversational_habits"`
	SharedExperiences        []string        `json:"shared_experiences"`
	InteractionPatterns      json.RawMessage `json:"interaction_patterns"`
	UpdatedAt                string          `json:"updated_at"`
}

// PatchRelationshipContextRequest is accepted by PATCH /api/v1/personality/relationship.
type PatchRelationshipContextRequest struct {
	FamiliarityLevel         *string         `json:"familiarity_level"`
	CommunicationPreferences json.RawMessage `json:"communication_preferences"`
	Boundaries               *[]string       `json:"boundaries"`
	ConversationalHabits     *[]string       `json:"conversational_habits"`
	SharedExperiences        *[]string       `json:"shared_experiences"`
	InteractionPatterns      json.RawMessage `json:"interaction_patterns"`
}

// EvolutionProposalResponse is the external DTO for Layer 6 (personality_evolution_proposals).
type EvolutionProposalResponse struct {
	ID              string  `json:"id"`
	TargetLayer     string  `json:"target_layer"`
	ProposedChange  string  `json:"proposed_change"`
	Rationale       string  `json:"rationale"`
	Source          string  `json:"source"`
	SourceMessageID *string `json:"source_message_id"`
	Status          string  `json:"status"`
	ReviewedAt      *string `json:"reviewed_at"`
	CreatedAt       string  `json:"created_at"`
}

// CreateEvolutionProposalRequest is accepted by POST /api/v1/personality/evolutions.
type CreateEvolutionProposalRequest struct {
	TargetLayer     string  `json:"target_layer"`
	ProposedChange  string  `json:"proposed_change"`
	Rationale       string  `json:"rationale"`
	Source          string  `json:"source"`
	SourceMessageID *string `json:"source_message_id"`
}

// SeedCBSBaseline handles POST /api/v1/personality/seed-cbs-baseline.
// It idempotently creates the official FALA-CBS-001 v1.0 baseline without overwriting any existing active Owner edit.
func (h *PersonalityHandler) SeedCBSBaseline(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	existing, err := h.store.ListPersonalityVersions(ctx)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to list personality versions for CBS seed")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to seed CBS baseline")
		return
	}

	baseline := personality.OfficialCBSBaseline()
	hasActive := false
	for _, row := range existing {
		if row.IsActive {
			hasActive = true
		}
		if row.Source == "cbs_baseline" && row.VersionLabel == baseline.VersionLabel {
			few := personality.ParseFewShotJSON(row.FewShotExamplesJSON)
			exprs := personality.ParseExpressionsJSON(row.ExpressionsJSON)
			modes := personality.ParseAdaptiveModesJSON(row.AdaptiveModesJSON)
			writeJSON(w, http.StatusOK, SeedCBSBaselineResponse{
				Created: false,
				Version: toPersonalityVersionDetail(row, few, exprs, modes),
			})
			return
		}
	}

	fewJSON, _ := json.Marshal(baseline.FewShotExamples)
	exprJSON, _ := json.Marshal(baseline.Expressions)
	modesJSON, _ := json.Marshal(baseline.AdaptiveModes)
	digest := personality.ComputeCBSContentSHA256(
		baseline.CoreIdentityMarkdown,
		baseline.ContentMarkdown,
		baseline.FewShotExamples,
		baseline.Expressions,
		baseline.AdaptiveModes,
	)

	// Activate automatically ONLY when there is no existing active Owner version.
	activate := !hasActive
	created, err := h.store.CreatePersonalityVersion(ctx, store.CreatePersonalityVersionInput{
		VersionLabel:         baseline.VersionLabel,
		Source:               baseline.Source,
		CoreIdentityMarkdown: baseline.CoreIdentityMarkdown,
		ContentMarkdown:      baseline.ContentMarkdown,
		FewShotExamplesJSON:  fewJSON,
		ExpressionsJSON:      exprJSON,
		AdaptiveModesJSON:    modesJSON,
		ContentSHA256:        digest,
		Notes:                baseline.Notes,
		IsActive:             activate,
		Now:                  h.now().UTC(),
	})
	if err != nil {
		h.log.ErrorContext(ctx, "failed to seed official CBS baseline")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to seed CBS baseline")
		return
	}

	h.audit.Record(ctx, "personality.cbs_baseline.seeded", "owner", "personality_version", created.ID, "success", map[string]any{
		"version_label":  created.VersionLabel,
		"content_sha256": created.ContentSHA256,
		"activated":      activate,
	})

	writeJSON(w, http.StatusCreated, SeedCBSBaselineResponse{
		Created: true,
		Version: toPersonalityVersionDetail(created, baseline.FewShotExamples, baseline.Expressions, baseline.AdaptiveModes),
	})
}

// GetRelationship handles GET /api/v1/personality/relationship (Layer 4).
func (h *PersonalityHandler) GetRelationship(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rc, err := h.store.GetRelationshipContext(ctx, store.DefaultRelationshipContextID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			_ = h.store.EnsureWave2ADefaults(ctx, h.now().UTC())
			rc, err = h.store.GetRelationshipContext(ctx, store.DefaultRelationshipContextID)
		}
		if err != nil {
			h.log.ErrorContext(ctx, "failed to get relationship context")
			writeError(w, http.StatusInternalServerError, "internal_error", "unable to load relationship context")
			return
		}
	}
	writeJSON(w, http.StatusOK, toRelationshipContextResponse(rc))
}

// PatchRelationship handles PATCH /api/v1/personality/relationship (Layer 4).
func (h *PersonalityHandler) PatchRelationship(w http.ResponseWriter, r *http.Request) {
	var req PatchRelationshipContextRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	ctx := r.Context()
	current, err := h.store.GetRelationshipContext(ctx, store.DefaultRelationshipContextID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			_ = h.store.EnsureWave2ADefaults(ctx, h.now().UTC())
			current, err = h.store.GetRelationshipContext(ctx, store.DefaultRelationshipContextID)
		}
		if err != nil {
			current = store.RelationshipContext{
				ID:                           store.DefaultRelationshipContextID,
				FamiliarityLevel:             "close",
				CommunicationPreferencesJSON: []byte("{}"),
				BoundariesJSON:               []byte("[]"),
				ConversationalHabitsJSON:     []byte("[]"),
				SharedExperiencesJSON:        []byte("[]"),
				InteractionPatternsJSON:      []byte("{}"),
			}
		}
	}

	if req.FamiliarityLevel != nil {
		fam := strings.ToLower(strings.TrimSpace(*req.FamiliarityLevel))
		if fam != "unfamiliar" && fam != "acquaintance" && fam != "friendly" && fam != "close" && fam != "trusted_companion" {
			writeError(w, http.StatusBadRequest, "validation_error", "familiarity_level must be one of unfamiliar, acquaintance, friendly, close, trusted_companion")
			return
		}
		current.FamiliarityLevel = fam
	}

	if len(req.CommunicationPreferences) > 0 {
		if !isJSONObject(req.CommunicationPreferences) {
			writeError(w, http.StatusBadRequest, "validation_error", "communication_preferences must be a JSON object")
			return
		}
		current.CommunicationPreferencesJSON = req.CommunicationPreferences
	}
	if len(req.InteractionPatterns) > 0 {
		if !isJSONObject(req.InteractionPatterns) {
			writeError(w, http.StatusBadRequest, "validation_error", "interaction_patterns must be a JSON object")
			return
		}
		current.InteractionPatternsJSON = req.InteractionPatterns
	}
	if req.Boundaries != nil {
		cleaned, errMsg := validateStringSlice(*req.Boundaries, "boundaries")
		if errMsg != "" {
			writeError(w, http.StatusBadRequest, "validation_error", errMsg)
			return
		}
		current.BoundariesJSON, _ = json.Marshal(cleaned)
	}
	if req.ConversationalHabits != nil {
		cleaned, errMsg := validateStringSlice(*req.ConversationalHabits, "conversational_habits")
		if errMsg != "" {
			writeError(w, http.StatusBadRequest, "validation_error", errMsg)
			return
		}
		current.ConversationalHabitsJSON, _ = json.Marshal(cleaned)
	}
	if req.SharedExperiences != nil {
		cleaned, errMsg := validateStringSlice(*req.SharedExperiences, "shared_experiences")
		if errMsg != "" {
			writeError(w, http.StatusBadRequest, "validation_error", errMsg)
			return
		}
		current.SharedExperiencesJSON, _ = json.Marshal(cleaned)
	}

	current.ID = store.DefaultRelationshipContextID
	current.UpdatedAt = h.now().UTC()

	updated, err := h.store.UpsertRelationshipContext(ctx, current)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to update relationship context")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update relationship context")
		return
	}

	h.audit.Record(ctx, "personality.relationship.updated", "owner", "relationship_context", updated.ID, "success", map[string]any{
		"familiarity_level": updated.FamiliarityLevel,
	})

	writeJSON(w, http.StatusOK, toRelationshipContextResponse(updated))
}

// ListEvolutions handles GET /api/v1/personality/evolutions (Layer 6 — Option B).
func (h *PersonalityHandler) ListEvolutions(w http.ResponseWriter, r *http.Request) {
	statusFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	if statusFilter != "" && statusFilter != "pending" && statusFilter != "approved" && statusFilter != "rejected" {
		writeError(w, http.StatusBadRequest, "validation_error", "status must be pending, approved, or rejected")
		return
	}
	limit, offset, ok := parsePagination(w, r)
	if !ok {
		return
	}

	ctx := r.Context()
	rows, err := h.store.ListEvolutionProposals(ctx, statusFilter, int32(limit), int32(offset))
	if err != nil {
		h.log.ErrorContext(ctx, "failed to list evolution proposals")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to list evolution proposals")
		return
	}

	items := make([]EvolutionProposalResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toEvolutionProposalResponse(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"limit":  limit,
		"offset": offset,
	})
}

// CreateEvolution handles POST /api/v1/personality/evolutions (Layer 6 — Option B).
// Strictly rejects any proposal targeting Layer 1 (`core_identity`).
func (h *PersonalityHandler) CreateEvolution(w http.ResponseWriter, r *http.Request) {
	var req CreateEvolutionProposalRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	targetLayer := strings.ToLower(strings.TrimSpace(req.TargetLayer))
	if targetLayer == "core_identity" || targetLayer == "layer_1" {
		writeError(w, http.StatusBadRequest, "core_identity_protected", "Layer 1 (core_identity) is strictly protected and cannot be modified via evolution proposals")
		return
	}
	if !isAllowedEvolutionTargetLayer(targetLayer) {
		writeError(w, http.StatusBadRequest, "validation_error", "target_layer must be one of character_personality, emotional_expression, relationship_context, adaptive_behavior")
		return
	}

	proposedChange := strings.TrimSpace(req.ProposedChange)
	if proposedChange == "" || utf8.RuneCountInString(proposedChange) > maxEvolutionChangeRunes {
		writeError(w, http.StatusBadRequest, "validation_error", "proposed_change is required and must be at most 2000 characters")
		return
	}
	rationale := strings.TrimSpace(req.Rationale)
	if utf8.RuneCountInString(rationale) > maxEvolutionRationaleRunes {
		writeError(w, http.StatusBadRequest, "validation_error", "rationale must be at most 1000 characters")
		return
	}

	source := strings.ToLower(strings.TrimSpace(req.Source))
	if source == "" {
		source = "owner_draft"
	}
	if source != "ai_proposed" && source != "owner_draft" {
		writeError(w, http.StatusBadRequest, "validation_error", "source must be ai_proposed or owner_draft")
		return
	}

	var srcMsgID *string
	if req.SourceMessageID != nil && strings.TrimSpace(*req.SourceMessageID) != "" {
		trimmed := strings.TrimSpace(*req.SourceMessageID)
		if _, err := store.ParseUUID(trimmed); err != nil {
			writeError(w, http.StatusBadRequest, "validation_error", "source_message_id must be a valid UUID")
			return
		}
		srcMsgID = &trimmed
	}

	ctx := r.Context()
	created, err := h.store.CreateEvolutionProposal(ctx, store.CreateEvolutionProposalInput{
		TargetLayer:     targetLayer,
		ProposedChange:  proposedChange,
		Rationale:       rationale,
		Source:          source,
		SourceMessageID: srcMsgID,
	})
	if err != nil {
		h.log.ErrorContext(ctx, "failed to create evolution proposal")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to create evolution proposal")
		return
	}

	h.audit.Record(ctx, "personality.evolution.proposed", "owner", "personality_evolution_proposal", created.ID, "success", map[string]any{
		"target_layer": created.TargetLayer,
		"source":       created.Source,
	})

	writeJSON(w, http.StatusCreated, toEvolutionProposalResponse(created))
}

// ApproveEvolution handles POST /api/v1/personality/evolutions/{id}/approve.
func (h *PersonalityHandler) ApproveEvolution(w http.ResponseWriter, r *http.Request) {
	h.decideEvolution(w, r, "approved")
}

// RejectEvolution handles POST /api/v1/personality/evolutions/{id}/reject.
func (h *PersonalityHandler) RejectEvolution(w http.ResponseWriter, r *http.Request) {
	h.decideEvolution(w, r, "rejected")
}

func (h *PersonalityHandler) decideEvolution(w http.ResponseWriter, r *http.Request, decision string) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "evolution proposal id must be a valid UUID")
		return
	}

	ctx := r.Context()
	updated, err := h.store.DecideEvolutionProposal(ctx, id, decision, h.now().UTC())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			if existing, getErr := h.store.GetEvolutionProposalByID(ctx, id); getErr == nil && existing.Status != "pending" {
				writeError(w, http.StatusConflict, "already_decided", "evolution proposal has already been reviewed")
				return
			}
			writeError(w, http.StatusNotFound, "not_found", "evolution proposal not found")
			return
		}
		h.log.ErrorContext(ctx, "failed to decide evolution proposal")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to update evolution proposal")
		return
	}

	h.audit.Record(ctx, "personality.evolution."+decision, "owner", "personality_evolution_proposal", updated.ID, "success", map[string]any{
		"target_layer": updated.TargetLayer,
		"status":       updated.Status,
	})

	writeJSON(w, http.StatusOK, toEvolutionProposalResponse(updated))
}

func isAllowedEvolutionTargetLayer(layer string) bool {
	switch layer {
	case "character_personality", "emotional_expression", "relationship_context", "adaptive_behavior":
		return true
	default:
		return false
	}
}

func isJSONObject(raw json.RawMessage) bool {
	if !json.Valid(raw) {
		return false
	}
	var m map[string]any
	return json.Unmarshal(raw, &m) == nil && m != nil
}

func validateStringSlice(items []string, fieldName string) ([]string, string) {
	if len(items) > maxRelationshipListItems {
		return nil, fieldName + " may contain at most 50 entries"
	}
	out := make([]string, 0, len(items))
	for _, s := range items {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}
		if utf8.RuneCountInString(trimmed) > maxRelationshipItemRunes {
			return nil, fieldName + " entries must be at most 300 characters"
		}
		out = append(out, trimmed)
	}
	return out, ""
}

func parseJSONStringSlice(raw []byte) []string {
	if len(raw) == 0 {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

func toRelationshipContextResponse(rc store.RelationshipContext) RelationshipContextResponse {
	prefs := rc.CommunicationPreferencesJSON
	if len(prefs) == 0 || !json.Valid(prefs) {
		prefs = []byte("{}")
	}
	patterns := rc.InteractionPatternsJSON
	if len(patterns) == 0 || !json.Valid(patterns) {
		patterns = []byte("{}")
	}
	return RelationshipContextResponse{
		ID:                       rc.ID,
		FamiliarityLevel:         rc.FamiliarityLevel,
		CommunicationPreferences: json.RawMessage(prefs),
		Boundaries:               parseJSONStringSlice(rc.BoundariesJSON),
		ConversationalHabits:     parseJSONStringSlice(rc.ConversationalHabitsJSON),
		SharedExperiences:        parseJSONStringSlice(rc.SharedExperiencesJSON),
		InteractionPatterns:      json.RawMessage(patterns),
		UpdatedAt:                rc.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func toEvolutionProposalResponse(row store.EvolutionProposal) EvolutionProposalResponse {
	var reviewedAt *string
	if row.ReviewedAt != nil {
		s := row.ReviewedAt.UTC().Format(time.RFC3339)
		reviewedAt = &s
	}
	return EvolutionProposalResponse{
		ID:              row.ID,
		TargetLayer:     row.TargetLayer,
		ProposedChange:  row.ProposedChange,
		Rationale:       row.Rationale,
		Source:          row.Source,
		SourceMessageID: row.SourceMessageID,
		Status:          row.Status,
		ReviewedAt:      reviewedAt,
		CreatedAt:       row.CreatedAt.UTC().Format(time.RFC3339),
	}
}
