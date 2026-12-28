package personality

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

const (
	// MaxSpecBytes limits the loaded personality file size to protect memory in the 128 MB core container.
	MaxSpecBytes = 256 * 1024

	// UnconfiguredTemplateMarker marks the repository example template so it is never treated as the Owner's real spec.
	UnconfiguredTemplateMarker = "<!-- FALA_PERSONALITY_TEMPLATE_UNCONFIGURED -->"

	MaxFewShotExamples = 20
	MaxExpressions     = 24
)

var expressionKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// FewShotExample represents a structured user/assistant tone example attached to a personality version.
type FewShotExample struct {
	User      string `json:"user"`
	Assistant string `json:"assistant"`
}

// ExpressionConfig represents an Owner-defined assistant expression badge/tag.
type ExpressionConfig struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
}

// Status describes the read-only Personality Specification loader state exposed via /api/v1/settings.
type Status struct {
	Loaded        bool   `json:"loaded"`
	VersionOrHash string `json:"version_or_hash"`
	SourcePath    string `json:"source_path"`
	Source        string `json:"source,omitempty"`
	VersionLabel  string `json:"version_label,omitempty"`
}

// Loader holds the loaded Owner Personality Specification from FALA_PERSONALITY_FILE (or neutral unconfigured state).
// It never invents or injects fallback character traits.
type Loader struct {
	status  Status
	content string
}

// LoadFromFile loads the Owner's personality specification from path if provided and present.
// When path is empty, missing, empty-content, or still marked as the unconfigured template,
// LoadFromFile returns a clean neutral loader with Loaded=false.
func LoadFromFile(path string) (*Loader, error) {
	trimmedPath := strings.TrimSpace(path)
	if trimmedPath == "" {
		return &Loader{
			status: Status{
				Loaded:        false,
				VersionOrHash: "",
				SourcePath:    "",
			},
		}, nil
	}

	info, err := os.Stat(trimmedPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Loader{
				status: Status{
					Loaded:        false,
					VersionOrHash: "",
					SourcePath:    trimmedPath,
				},
			}, nil
		}
		return nil, fmt.Errorf("stat personality file: %w", err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("FALA_PERSONALITY_FILE points to a directory")
	}
	if info.Size() > MaxSpecBytes {
		return nil, fmt.Errorf("FALA_PERSONALITY_FILE exceeds maximum allowed size (%d bytes)", MaxSpecBytes)
	}

	raw, err := os.ReadFile(trimmedPath)
	if err != nil {
		return nil, fmt.Errorf("read personality file: %w", err)
	}

	text := strings.TrimSpace(string(raw))
	if text == "" || strings.Contains(text, UnconfiguredTemplateMarker) {
		return &Loader{
			status: Status{
				Loaded:        false,
				VersionOrHash: "",
				SourcePath:    trimmedPath,
			},
		}, nil
	}

	sum := sha256.Sum256(raw)
	digest := "sha256:" + hex.EncodeToString(sum[:])

	return &Loader{
		status: Status{
			Loaded:        true,
			VersionOrHash: digest,
			SourcePath:    trimmedPath,
			Source:        "file_baseline",
		},
		content: string(raw),
	}, nil
}

// Status returns read-only loader metadata.
func (l *Loader) Status() Status {
	if l == nil {
		return Status{}
	}
	return l.status
}

// Content returns the raw Owner personality specification if loaded, or empty string when unconfigured.
func (l *Loader) Content() string {
	if l == nil || !l.status.Loaded {
		return ""
	}
	return l.content
}

// ValidateExpressionKey validates that an expression key uses lowercase slug characters (a-z, 0-9, _, -).
func ValidateExpressionKey(raw string) (string, error) {
	cleaned := strings.ToLower(strings.TrimSpace(raw))
	if !expressionKeyPattern.MatchString(cleaned) {
		return "", fmt.Errorf("expression key must match ^[a-z0-9][a-z0-9_-]{0,31}$")
	}
	return cleaned, nil
}

// ComputeContentSHA256 computes a deterministic sha256 digest across markdown, few-shot examples, and expressions.
func ComputeContentSHA256(markdown string, fewShot []FewShotExample, expressions []ExpressionConfig) string {
	type canonicalPayload struct {
		ContentMarkdown string             `json:"content_markdown"`
		FewShot         []FewShotExample   `json:"few_shot_examples"`
		Expressions     []ExpressionConfig `json:"expressions"`
	}
	if fewShot == nil {
		fewShot = []FewShotExample{}
	}
	if expressions == nil {
		expressions = []ExpressionConfig{}
	}
	encoded, _ := json.Marshal(canonicalPayload{
		ContentMarkdown: markdown,
		FewShot:         fewShot,
		Expressions:     expressions,
	})
	sum := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// ParseFewShotJSON safely decodes stored few_shot_examples_json into a slice.
func ParseFewShotJSON(raw []byte) []FewShotExample {
	if len(raw) == 0 {
		return []FewShotExample{}
	}
	var out []FewShotExample
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return []FewShotExample{}
	}
	return out
}

// ParseExpressionsJSON safely decodes stored expressions_json into a slice.
func ParseExpressionsJSON(raw []byte) []ExpressionConfig {
	if len(raw) == 0 {
		return []ExpressionConfig{}
	}
	var out []ExpressionConfig
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return []ExpressionConfig{}
	}
	return out
}
