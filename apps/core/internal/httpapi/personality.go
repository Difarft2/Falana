package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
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

const (
	maxPersonalityVersionLabelRunes = 80
	maxPersonalityMarkdownBytes     = 128 * 1024
	maxCoreIdentityMarkdownBytes    = 64 * 1024
	maxPersonalityNotesRunes        = 500
	maxFewShotFieldRunes            = 4000
	maxExpressionLabelRunes         = 64
	maxExpressionDescRunes          = 240
	maxExpressionIconRunes          = 32
	maxAdaptiveModeKeyRunes         = 40
	maxAdaptiveModeLabelRunes       = 80
	maxAdaptiveModeDescRunes        = 400
	maxAdaptiveModeToneRunes        = 400
)

var (
	safeFilenameSlug       = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
	adaptiveModeKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)
)

// PersonalityVersionSummary is the compact list item metadata returned by GET /api/v1/personality/versions.
type PersonalityVersionSummary struct {
	ID                 string `json:"id"`
	VersionLabel       string `json:"version_label"`
	Source             string `json:"source"`
	ContentSHA256      string `json:"content_sha256"`
	Notes              string `json:"notes"`
	IsActive           bool   `json:"is_active"`
	HasCoreIdentity    bool   `json:"has_core_identity"`
	FewShotCount       int    `json:"few_shot_count"`
	ExpressionsCount   int    `json:"expressions_count"`
	AdaptiveModesCount int    `json:"adaptive_modes_count"`
	CreatedAt          string `json:"created_at"`
}

// PersonalityVersionDetail is the full representation of a single personality_versions record.
type PersonalityVersionDetail struct {
	ID                   string                         `json:"id"`
	VersionLabel         string                         `json:"version_label"`
	Source               string                         `json:"source"`
	CoreIdentityMarkdown string                         `json:"core_identity_markdown"`
	ContentMarkdown      string                         `json:"content_markdown"`
	FewShotExamples      []personality.FewShotExample   `json:"few_shot_examples"`
	Expressions          []personality.ExpressionConfig `json:"expressions"`
	AdaptiveModes        []personality.AdaptiveMode     `json:"adaptive_modes"`
	ContentSHA256        string                         `json:"content_sha256"`
	Notes                string                         `json:"notes"`
	IsActive             bool                           `json:"is_active"`
	CreatedAt            string                         `json:"created_at"`
}

// FileBaselineInfo describes the optional FALA_PERSONALITY_FILE baseline status.
type FileBaselineInfo struct {
	Loaded          bool   `json:"loaded"`
	SourcePath      string `json:"source_path"`
	VersionOrHash   string `json:"version_or_hash"`
	AlreadyImported bool   `json:"already_imported"`
	ContentMarkdown string `json:"content_markdown,omitempty"`
}

// PersonalityVersionsResponse is returned by GET /api/v1/personality/versions.
type PersonalityVersionsResponse struct {
	Versions          []PersonalityVersionSummary `json:"versions"`
	Active            *PersonalityVersionDetail   `json:"active"`
	FileBaseline      FileBaselineInfo            `json:"file_baseline"`
	ExpressionEnabled bool                        `json:"expression_enabled"`
	GuardrailsLocked  bool                        `json:"guardrails_locked"`
}

// CreatePersonalityVersionRequest is accepted by POST /api/v1/personality/versions.
type CreatePersonalityVersionRequest struct {
	VersionLabel              string                         `json:"version_label"`
	Source                    string                         `json:"source"`
	ImportFromFile            bool                           `json:"import_from_file"`
	CoreIdentityMarkdown      *string                        `json:"core_identity_markdown"`
	ConfirmCoreIdentityChange bool                           `json:"confirm_core_identity_change"`
	ContentMarkdown           string                         `json:"content_markdown"`
	FewShotExamples           []personality.FewShotExample   `json:"few_shot_examples"`
	Expressions               []personality.ExpressionConfig `json:"expressions"`
	AdaptiveModes             []personality.AdaptiveMode     `json:"adaptive_modes"`
	Notes                     string                         `json:"notes"`
	Activate                  bool                           `json:"activate"`
}

// PersonalityHandler serves /api/v1/personality/* endpoints (Layers 1..6).
type PersonalityHandler struct {
	store  store.Store
	loader *personality.Loader
	audit  *AuditWriter
	now    func() time.Time
	log    *slog.Logger
}

// NewPersonalityHandler constructs a PersonalityHandler.
func NewPersonalityHandler(
	st store.Store,
	loader *personality.Loader,
	audit *AuditWriter,
	log *slog.Logger,
) *PersonalityHandler {
	return &PersonalityHandler{
		store:  st,
		loader: loader,
		audit:  audit,
		now:    func() time.Time { return time.Now().UTC() },
		log:    log,
	}
}

// List handles GET /api/v1/personality/versions.
func (h *PersonalityHandler) List(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := h.store.ListPersonalityVersions(ctx)
	if err != nil {
		h.log.ErrorContext(ctx, "failed to list personality versions")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to list personality versions")
		return
	}

	settings, _ := loadEffectiveSettings(ctx, h.store, h.loader)

	fileStatus := personality.Status{}
	if h.loader != nil {
		fileStatus = h.loader.Status()
	}

	alreadyImported := false
	versions := make([]PersonalityVersionSummary, 0, len(rows))
	var activeDetail *PersonalityVersionDetail

	for _, row := range rows {
		fewShot := personality.ParseFewShotJSON(row.FewShotExamplesJSON)
		exprs := personality.ParseExpressionsJSON(row.ExpressionsJSON)
		adaptive := personality.ParseAdaptiveModesJSON(row.AdaptiveModesJSON)

		if fileStatus.Loaded && row.Source == "file_baseline" && row.ContentSHA256 == fileStatus.VersionOrHash {
			alreadyImported = true
		}

		versions = append(versions, PersonalityVersionSummary{
			ID:                 row.ID,
			VersionLabel:       row.VersionLabel,
			Source:             row.Source,
			ContentSHA256:      row.ContentSHA256,
			Notes:              row.Notes,
			IsActive:           row.IsActive,
			HasCoreIdentity:    strings.TrimSpace(row.CoreIdentityMarkdown) != "",
			FewShotCount:       len(fewShot),
			ExpressionsCount:   len(exprs),
			AdaptiveModesCount: len(adaptive),
			CreatedAt:          row.CreatedAt.UTC().Format(time.RFC3339),
		})

		if row.IsActive {
			d := toPersonalityVersionDetail(row, fewShot, exprs, adaptive)
			activeDetail = &d
		}
	}

	fileBaseline := FileBaselineInfo{
		Loaded:          fileStatus.Loaded,
		SourcePath:      fileStatus.SourcePath,
		VersionOrHash:   fileStatus.VersionOrHash,
		AlreadyImported: alreadyImported,
	}
	if fileStatus.Loaded && h.loader != nil {
		fileBaseline.ContentMarkdown = h.loader.Content()
	}

	writeJSON(w, http.StatusOK, PersonalityVersionsResponse{
		Versions:          versions,
		Active:            activeDetail,
		FileBaseline:      fileBaseline,
		ExpressionEnabled: settings.ExpressionEnabled,
		GuardrailsLocked:  true,
	})
}

// Create handles POST /api/v1/personality/versions.
func (h *PersonalityHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreatePersonalityVersionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload")
		return
	}

	ctx := r.Context()

	// Reject any automated/agent caller attempting to modify Layer 1 Core Identity
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Fala-Actor-Type")), "ai") ||
		strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Fala-Actor-Type")), "agent") {
		if req.CoreIdentityMarkdown != nil {
			writeError(w, http.StatusForbidden, "core_identity_protected", "Layer 1 Core Identity cannot be modified by AI or agents")
			return
		}
	}

	source := strings.TrimSpace(req.Source)
	contentMarkdown := req.ContentMarkdown

	if req.ImportFromFile {
		if h.loader == nil || !h.loader.Status().Loaded {
			writeError(w, http.StatusBadRequest, "file_baseline_unavailable", "FALA_PERSONALITY_FILE is not loaded")
			return
		}
		source = "file_baseline"
		contentMarkdown = h.loader.Content()
		if strings.TrimSpace(req.VersionLabel) == "" {
			req.VersionLabel = "v1.0-file-baseline"
		}
	}

	if source == "" {
		source = "dashboard_edit"
	}
	if source != "file_baseline" && source != "dashboard_edit" && source != "cbs_baseline" {
		writeError(w, http.StatusBadRequest, "validation_error", "source must be file_baseline, dashboard_edit, or cbs_baseline")
		return
	}

	versionLabel := strings.TrimSpace(req.VersionLabel)
	if versionLabel == "" || utf8.RuneCountInString(versionLabel) > maxPersonalityVersionLabelRunes {
		writeError(w, http.StatusBadRequest, "validation_error", "version_label is required and must be at most 80 characters")
		return
	}

	trimmedMarkdown := strings.TrimSpace(contentMarkdown)
	if trimmedMarkdown == "" {
		writeError(w, http.StatusBadRequest, "validation_error", "content_markdown is required")
		return
	}
	if len(contentMarkdown) > maxPersonalityMarkdownBytes {
		writeError(w, http.StatusBadRequest, "validation_error", "content_markdown exceeds 128 KB limit")
		return
	}

	// Layer 1 Core Identity protection: inherit current active Core Identity by default.
	// Any modification to Layer 1 requires explicit Owner confirmation (`confirm_core_identity_change: true`).
	existingCoreIdentity := ""
	if activeVer, err := h.store.GetActivePersonalityVersion(ctx); err == nil {
		existingCoreIdentity = activeVer.CoreIdentityMarkdown
	}
	coreIdentity := existingCoreIdentity
	coreIdentityChanged := false
	if req.CoreIdentityMarkdown != nil {
		proposedCore := strings.TrimSpace(*req.CoreIdentityMarkdown)
		if len(proposedCore) > maxCoreIdentityMarkdownBytes {
			writeError(w, http.StatusBadRequest, "validation_error", "core_identity_markdown exceeds 64 KB limit")
			return
		}
		if proposedCore != strings.TrimSpace(existingCoreIdentity) {
			if !req.ConfirmCoreIdentityChange {
				writeError(w, http.StatusForbidden, "core_identity_confirmation_required", "modifying Layer 1 Core Identity requires explicit Owner confirmation (confirm_core_identity_change: true)")
				return
			}
			coreIdentity = proposedCore
			coreIdentityChanged = true
		}
	}

	notes := strings.TrimSpace(req.Notes)
	if utf8.RuneCountInString(notes) > maxPersonalityNotesRunes {
		writeError(w, http.StatusBadRequest, "validation_error", "notes must be at most 500 characters")
		return
	}

	fewShot, errMsg := validateFewShotExamples(req.FewShotExamples)
	if errMsg != "" {
		writeError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}

	expressions, errMsg := validateExpressions(req.Expressions)
	if errMsg != "" {
		writeError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}

	adaptiveModes, errMsg := validateAdaptiveModes(req.AdaptiveModes)
	if errMsg != "" {
		writeError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}

	fewShotJSON, err := json.Marshal(fewShot)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to encode few_shot_examples")
		return
	}
	exprsJSON, err := json.Marshal(expressions)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to encode expressions")
		return
	}
	adaptiveJSON, err := json.Marshal(adaptiveModes)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to encode adaptive_modes")
		return
	}

	digest := personality.ComputeCBSContentSHA256(coreIdentity, contentMarkdown, fewShot, expressions, adaptiveModes)
	if req.ImportFromFile && h.loader != nil && h.loader.Status().Loaded && coreIdentity == "" && len(fewShot) == 0 && len(expressions) == 0 && len(adaptiveModes) == 0 {
		digest = h.loader.Status().VersionOrHash
	}

	created, err := h.store.CreatePersonalityVersion(ctx, store.CreatePersonalityVersionInput{
		VersionLabel:         versionLabel,
		Source:               source,
		CoreIdentityMarkdown: coreIdentity,
		ContentMarkdown:      contentMarkdown,
		FewShotExamplesJSON:  fewShotJSON,
		ExpressionsJSON:      exprsJSON,
		AdaptiveModesJSON:    adaptiveJSON,
		ContentSHA256:        digest,
		Notes:                notes,
		IsActive:             req.Activate,
		Now:                  h.now().UTC(),
	})
	if err != nil {
		h.log.ErrorContext(ctx, "failed to create personality version")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to create personality version")
		return
	}

	// Audit log records version ID and SHA-256 hash ONLY — never raw prompt text.
	h.audit.Record(ctx, "personality.version.created", "owner", "personality_version", created.ID, "success", map[string]any{
		"version_label":         created.VersionLabel,
		"source":                created.Source,
		"content_sha256":        created.ContentSHA256,
		"is_active":             created.IsActive,
		"core_identity_changed": coreIdentityChanged,
		"few_shot_count":        len(fewShot),
		"expressions_count":     len(expressions),
		"adaptive_modes_count":  len(adaptiveModes),
	})

	writeJSON(w, http.StatusCreated, toPersonalityVersionDetail(created, fewShot, expressions, adaptiveModes))
}

// Activate handles POST /api/v1/personality/versions/{id}/activate.
func (h *PersonalityHandler) Activate(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "personality version id must be a valid UUID")
		return
	}

	ctx := r.Context()
	activated, err := h.store.ActivatePersonalityVersion(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "personality version not found")
			return
		}
		h.log.ErrorContext(ctx, "failed to activate personality version")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to activate personality version")
		return
	}

	fewShot := personality.ParseFewShotJSON(activated.FewShotExamplesJSON)
	exprs := personality.ParseExpressionsJSON(activated.ExpressionsJSON)
	adaptive := personality.ParseAdaptiveModesJSON(activated.AdaptiveModesJSON)

	// Audit log records version ID and SHA-256 hash ONLY — never raw prompt text.
	h.audit.Record(ctx, "personality.version.activated", "owner", "personality_version", activated.ID, "success", map[string]any{
		"version_label":  activated.VersionLabel,
		"source":         activated.Source,
		"content_sha256": activated.ContentSHA256,
	})

	writeJSON(w, http.StatusOK, toPersonalityVersionDetail(activated, fewShot, exprs, adaptive))
}

// Export handles GET /api/v1/personality/versions/{id}/export.
func (h *PersonalityHandler) Export(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if _, err := store.ParseUUID(id); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "personality version id must be a valid UUID")
		return
	}

	ctx := r.Context()
	ver, err := h.store.GetPersonalityVersionByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "personality version not found")
			return
		}
		h.log.ErrorContext(ctx, "failed to export personality version")
		writeError(w, http.StatusInternalServerError, "internal_error", "unable to export personality version")
		return
	}

	fewShot := personality.ParseFewShotJSON(ver.FewShotExamplesJSON)
	exprs := personality.ParseExpressionsJSON(ver.ExpressionsJSON)
	adaptive := personality.ParseAdaptiveModesJSON(ver.AdaptiveModesJSON)

	var sb strings.Builder
	sb.WriteString("---\n")
	sb.WriteString(fmt.Sprintf("version_label: %q\n", ver.VersionLabel))
	sb.WriteString(fmt.Sprintf("source: %q\n", ver.Source))
	sb.WriteString(fmt.Sprintf("content_sha256: %q\n", ver.ContentSHA256))
	sb.WriteString(fmt.Sprintf("exported_at: %q\n", h.now().UTC().Format(time.RFC3339)))
	if ver.Notes != "" {
		sb.WriteString(fmt.Sprintf("notes: %q\n", ver.Notes))
	}
	sb.WriteString("---\n\n")

	if strings.TrimSpace(ver.CoreIdentityMarkdown) != "" {
		sb.WriteString(strings.TrimRight(ver.CoreIdentityMarkdown, "\n"))
		sb.WriteString("\n\n")
	}

	sb.WriteString(strings.TrimRight(ver.ContentMarkdown, "\n"))
	sb.WriteString("\n")

	if len(fewShot) > 0 {
		sb.WriteString("\n## Few-Shot Examples\n\n")
		for idx, ex := range fewShot {
			sb.WriteString(fmt.Sprintf("### Example %d\n\n", idx+1))
			sb.WriteString("**Owner:** ")
			sb.WriteString(ex.User)
			sb.WriteString("\n\n**Assistant:** ")
			sb.WriteString(ex.Assistant)
			sb.WriteString("\n\n")
		}
	}

	if len(exprs) > 0 {
		sb.WriteString("\n## Expressions (Layer 3)\n\n")
		sb.WriteString("| Key | Label | Icon | Description |\n")
		sb.WriteString("| --- | --- | --- | --- |\n")
		for _, expr := range exprs {
			sb.WriteString(fmt.Sprintf("| `%s` | %s | %s | %s |\n",
				expr.Key,
				escapeMDCell(expr.Label),
				escapeMDCell(expr.Icon),
				escapeMDCell(expr.Description),
			))
		}
	}

	if len(adaptive) > 0 {
		sb.WriteString("\n## Adaptive Behavior Modes (Layer 5)\n\n")
		sb.WriteString("| Mode | Label | Description | Tone Guidelines |\n")
		sb.WriteString("| --- | --- | --- | --- |\n")
		for _, mode := range adaptive {
			sb.WriteString(fmt.Sprintf("| `%s` | %s | %s | %s |\n",
				mode.Mode,
				escapeMDCell(mode.Label),
				escapeMDCell(mode.Description),
				escapeMDCell(mode.ToneGuidelines),
			))
		}
	}

	slug := strings.Trim(safeFilenameSlug.ReplaceAllString(strings.ToLower(ver.VersionLabel), "-"), "-")
	if slug == "" {
		slug = ver.ID[:8]
	}

	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="fala-personality-%s.md"`, slug))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(sb.String()))
}

func validateFewShotExamples(raw []personality.FewShotExample) ([]personality.FewShotExample, string) {
	if len(raw) > personality.MaxFewShotExamples {
		return nil, fmt.Sprintf("few_shot_examples may contain at most %d pairs", personality.MaxFewShotExamples)
	}
	out := make([]personality.FewShotExample, 0, len(raw))
	for _, ex := range raw {
		u := strings.TrimSpace(ex.User)
		a := strings.TrimSpace(ex.Assistant)
		if u == "" || a == "" {
			return nil, "each few-shot example must include non-empty user and assistant fields"
		}
		if utf8.RuneCountInString(u) > maxFewShotFieldRunes || utf8.RuneCountInString(a) > maxFewShotFieldRunes {
			return nil, "few-shot example fields must be at most 4000 characters"
		}
		out = append(out, personality.FewShotExample{User: u, Assistant: a})
	}
	return out, ""
}

func validateExpressions(raw []personality.ExpressionConfig) ([]personality.ExpressionConfig, string) {
	if len(raw) > personality.MaxExpressions {
		return nil, fmt.Sprintf("expressions may contain at most %d entries", personality.MaxExpressions)
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]personality.ExpressionConfig, 0, len(raw))
	for _, item := range raw {
		key, err := personality.ValidateExpressionKey(item.Key)
		if err != nil {
			return nil, err.Error()
		}
		if _, dup := seen[key]; dup {
			return nil, fmt.Sprintf("duplicate expression key: %s", key)
		}
		label := strings.TrimSpace(item.Label)
		if label == "" || utf8.RuneCountInString(label) > maxExpressionLabelRunes {
			return nil, "each expression requires a label between 1 and 64 characters"
		}
		desc := strings.TrimSpace(item.Description)
		if utf8.RuneCountInString(desc) > maxExpressionDescRunes {
			return nil, "expression description must be at most 240 characters"
		}
		icon := strings.TrimSpace(item.Icon)
		if utf8.RuneCountInString(icon) > maxExpressionIconRunes {
			return nil, "expression icon must be at most 32 characters"
		}
		seen[key] = struct{}{}
		out = append(out, personality.ExpressionConfig{
			Key:         key,
			Label:       label,
			Description: desc,
			Icon:        icon,
		})
	}
	return out, ""
}

func validateAdaptiveModes(raw []personality.AdaptiveMode) ([]personality.AdaptiveMode, string) {
	if len(raw) > personality.MaxAdaptiveModes {
		return nil, fmt.Sprintf("adaptive_modes may contain at most %d entries", personality.MaxAdaptiveModes)
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]personality.AdaptiveMode, 0, len(raw))
	for _, item := range raw {
		key := strings.ToLower(strings.TrimSpace(item.Mode))
		if !adaptiveModeKeyPattern.MatchString(key) || utf8.RuneCountInString(key) > maxAdaptiveModeKeyRunes {
			return nil, "adaptive mode key must match ^[a-z0-9][a-z0-9_-]{0,39}$"
		}
		if _, dup := seen[key]; dup {
			return nil, fmt.Sprintf("duplicate adaptive mode key: %s", key)
		}
		label := strings.TrimSpace(item.Label)
		if label == "" {
			label = key
		}
		if utf8.RuneCountInString(label) > maxAdaptiveModeLabelRunes {
			return nil, "adaptive mode label must be at most 80 characters"
		}
		desc := strings.TrimSpace(item.Description)
		if utf8.RuneCountInString(desc) > maxAdaptiveModeDescRunes {
			return nil, "adaptive mode description must be at most 400 characters"
		}
		tone := strings.TrimSpace(item.ToneGuidelines)
		if utf8.RuneCountInString(tone) > maxAdaptiveModeToneRunes {
			return nil, "adaptive mode tone_guidelines must be at most 400 characters"
		}
		seen[key] = struct{}{}
		out = append(out, personality.AdaptiveMode{
			Mode:           key,
			Label:          label,
			Description:    desc,
			ToneGuidelines: tone,
		})
	}
	return out, ""
}

func toPersonalityVersionDetail(
	row store.PersonalityVersion,
	fewShot []personality.FewShotExample,
	exprs []personality.ExpressionConfig,
	adaptive []personality.AdaptiveMode,
) PersonalityVersionDetail {
	if fewShot == nil {
		fewShot = []personality.FewShotExample{}
	}
	if exprs == nil {
		exprs = []personality.ExpressionConfig{}
	}
	if adaptive == nil {
		adaptive = []personality.AdaptiveMode{}
	}
	return PersonalityVersionDetail{
		ID:                   row.ID,
		VersionLabel:         row.VersionLabel,
		Source:               row.Source,
		CoreIdentityMarkdown: row.CoreIdentityMarkdown,
		ContentMarkdown:      row.ContentMarkdown,
		FewShotExamples:      fewShot,
		Expressions:          exprs,
		AdaptiveModes:        adaptive,
		ContentSHA256:        row.ContentSHA256,
		Notes:                row.Notes,
		IsActive:             row.IsActive,
		CreatedAt:            row.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func escapeMDCell(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "|", "\\|"), "\n", " ")
}
