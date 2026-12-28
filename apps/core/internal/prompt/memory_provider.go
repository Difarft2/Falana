package prompt

import (
	"context"
	"strings"
	"unicode"

	"fala/core/internal/store"
)

const (
	defaultFTSMemoryLimit      = 8
	defaultFallbackMemoryLimit = 6
	maxInjectedMemories        = 8
	maxQueryTokens             = 12
)

// MemoryRetriever is the narrow store contract needed by FTSMemoryContextProvider.
type MemoryRetriever interface {
	SearchActiveMemoriesByFTS(ctx context.Context, tsQuery string, limit int32) ([]store.Memory, error)
	ListFallbackVerifiedActiveMemories(ctx context.Context, limit int32) ([]store.Memory, error)
}

// FTSMemoryContextProvider retrieves relevant active memories using PostgreSQL FTS
// and falls back to bounded verified profile/preference memories when FTS yields no hits.
type FTSMemoryContextProvider struct {
	store         MemoryRetriever
	ftsLimit      int32
	fallbackLimit int32
}

// NewFTSMemoryContextProvider constructs an FTSMemoryContextProvider with bounded defaults.
func NewFTSMemoryContextProvider(st MemoryRetriever) *FTSMemoryContextProvider {
	return &FTSMemoryContextProvider{
		store:         st,
		ftsLimit:      defaultFTSMemoryLimit,
		fallbackLimit: defaultFallbackMemoryLimit,
	}
}

// RetrieveContext returns up to 8 active memories relevant to query via PostgreSQL FTS,
// falling back to verified profile/preference active memories when no FTS match exists.
func (p *FTSMemoryContextProvider) RetrieveContext(ctx context.Context, query string) ([]MemoryItem, error) {
	if p == nil || p.store == nil {
		return nil, nil
	}

	var rows []store.Memory
	var err error

	tsQuery := buildSafeORTSQuery(query)
	if tsQuery != "" {
		rows, err = p.store.SearchActiveMemoriesByFTS(ctx, tsQuery, p.ftsLimit)
		if err != nil {
			return nil, err
		}
	}

	if len(rows) == 0 {
		rows, err = p.store.ListFallbackVerifiedActiveMemories(ctx, p.fallbackLimit)
		if err != nil {
			return nil, err
		}
	}

	if len(rows) > maxInjectedMemories {
		rows = rows[:maxInjectedMemories]
	}

	items := make([]MemoryItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, MemoryItem{
			Category: row.Category,
			Content:  row.Content,
			Source:   row.Source,
			Verified: row.Verified,
		})
	}
	return items, nil
}

// buildSafeORTSQuery extracts safe alphanumeric tokens from a conversational message and
// joins them with PostgreSQL OR (`|`) so ts_rank scores relevant memories without failing on
// stop-words or special punctuation.
func buildSafeORTSQuery(raw string) string {
	cleaned := strings.ToLower(strings.TrimSpace(raw))
	if cleaned == "" {
		return ""
	}
	parts := strings.FieldsFunc(cleaned, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	tokens := make([]string, 0, maxQueryTokens)
	seen := make(map[string]struct{}, maxQueryTokens)
	for _, tok := range parts {
		if len([]rune(tok)) < 2 {
			continue
		}
		if _, dup := seen[tok]; dup {
			continue
		}
		seen[tok] = struct{}{}
		tokens = append(tokens, tok)
		if len(tokens) >= maxQueryTokens {
			break
		}
	}
	return strings.Join(tokens, " | ")
}
