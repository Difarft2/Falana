package httpapi

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"fala/core/internal/airuntime"
	"fala/core/internal/personality"
	"fala/core/internal/prompt"
	"fala/core/internal/security"
	"fala/core/internal/store"
)

// memoryStore is a thread-safe in-memory implementation of store.Store for handler & security tests.
type memoryStore struct {
	mu                  sync.Mutex
	seq                 uint64
	sessions            map[string]store.AuthSession
	attempts            map[string]store.AuthAttempt
	providers           map[string]store.AIProvider
	settings            map[string]store.SystemSetting
	audits              []store.AuditLog
	conversations       map[string]store.Conversation
	messages            []store.Message
	memories            map[string]store.Memory
	personalityVersions map[string]store.PersonalityVersion
	relationships       map[string]store.RelationshipContext
	evolutions          map[string]store.EvolutionProposal
	activities          map[string]store.ActivityContext
	contextEvents       map[string]store.ContextEvent
	initiativePolicies  map[string]store.InitiativePolicy
	initiativeEvents    []store.InitiativeEvent
	agents              map[string]store.Agent
	tasks               map[string]store.BackgroundTask
	tools               map[string]store.ToolIntegration
	platforms           map[string]store.PlatformChannel
	approvals           map[string]store.ApprovalRequest
}

func newMemoryStore() *memoryStore {
	return &memoryStore{
		sessions:            make(map[string]store.AuthSession),
		attempts:            make(map[string]store.AuthAttempt),
		providers:           make(map[string]store.AIProvider),
		settings:            make(map[string]store.SystemSetting),
		conversations:       make(map[string]store.Conversation),
		memories:            make(map[string]store.Memory),
		personalityVersions: make(map[string]store.PersonalityVersion),
		relationships:       make(map[string]store.RelationshipContext),
		evolutions:          make(map[string]store.EvolutionProposal),
		activities:          make(map[string]store.ActivityContext),
		contextEvents:       make(map[string]store.ContextEvent),
		initiativePolicies:  make(map[string]store.InitiativePolicy),
		agents:              make(map[string]store.Agent),
		tasks:               make(map[string]store.BackgroundTask),
		tools:               make(map[string]store.ToolIntegration),
		platforms:           make(map[string]store.PlatformChannel),
		approvals:           make(map[string]store.ApprovalRequest),
	}
}

func (m *memoryStore) nextUUID() string {
	m.seq++
	return fmt.Sprintf("00000000-0000-4000-8000-%012x", m.seq)
}

func (m *memoryStore) CreateAuthSession(_ context.Context, tokenHash string, expiresAt time.Time, userAgent string) (store.AuthSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sess := store.AuthSession{
		ID:        m.nextUUID(),
		TokenHash: tokenHash,
		ExpiresAt: expiresAt.UTC(),
		UserAgent: userAgent,
		CreatedAt: time.Now().UTC(),
	}
	m.sessions[sess.ID] = sess
	return sess, nil
}

func (m *memoryStore) GetActiveAuthSessionByTokenHash(_ context.Context, tokenHash string, now time.Time) (store.AuthSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sessions {
		if s.TokenHash == tokenHash && s.RevokedAt == nil && s.ExpiresAt.After(now) {
			return s, nil
		}
	}
	return store.AuthSession{}, store.ErrNotFound
}

func (m *memoryStore) RevokeAuthSessionByID(_ context.Context, id string, revokedAt time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok || s.RevokedAt != nil {
		return 0, nil
	}
	ts := revokedAt.UTC()
	s.RevokedAt = &ts
	m.sessions[id] = s
	return 1, nil
}

func (m *memoryStore) RevokeAllAuthSessions(_ context.Context, revokedAt time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var count int64
	ts := revokedAt.UTC()
	for id, s := range m.sessions {
		if s.RevokedAt == nil {
			s.RevokedAt = &ts
			m.sessions[id] = s
			count++
		}
	}
	return count, nil
}

func (m *memoryStore) GetAuthAttemptByClientKey(_ context.Context, clientKey string) (store.AuthAttempt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.attempts[clientKey]
	if !ok {
		return store.AuthAttempt{}, store.ErrNotFound
	}
	return a, nil
}

func (m *memoryStore) UpsertAuthAttempt(_ context.Context, clientKey string, failedCount int, lockedUntil *time.Time, now time.Time) (store.AuthAttempt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.attempts[clientKey]
	id := existing.ID
	if !ok {
		id = m.nextUUID()
	}
	var lockedCopy *time.Time
	if lockedUntil != nil {
		t := lockedUntil.UTC()
		lockedCopy = &t
	}
	a := store.AuthAttempt{
		ID:          id,
		ClientKey:   clientKey,
		FailedCount: failedCount,
		LockedUntil: lockedCopy,
		UpdatedAt:   now.UTC(),
	}
	m.attempts[clientKey] = a
	return a, nil
}

func (m *memoryStore) ResetAuthAttempt(_ context.Context, clientKey string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, ok := m.attempts[clientKey]; ok {
		existing.FailedCount = 0
		existing.LockedUntil = nil
		existing.UpdatedAt = now.UTC()
		m.attempts[clientKey] = existing
	}
	return nil
}

func (m *memoryStore) ListAIProviders(_ context.Context) ([]store.AIProvider, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]store.AIProvider, 0, len(m.providers))
	for _, p := range m.providers {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDefault != out[j].IsDefault {
			return out[i].IsDefault
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (m *memoryStore) GetAIProviderByID(_ context.Context, id string) (store.AIProvider, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.providers[id]
	if !ok {
		return store.AIProvider{}, store.ErrNotFound
	}
	return p, nil
}

func (m *memoryStore) GetDefaultEnabledAIProvider(_ context.Context) (store.AIProvider, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.providers {
		if p.IsDefault && p.IsEnabled {
			return p, nil
		}
	}
	return store.AIProvider{}, store.ErrNotFound
}

func (m *memoryStore) CreateAIProvider(_ context.Context, in store.CreateProviderInput) (store.AIProvider, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.providers {
		if existing.Name == in.Name {
			return store.AIProvider{}, store.ErrConflict
		}
	}
	if in.IsDefault {
		for id, existing := range m.providers {
			if existing.IsDefault {
				existing.IsDefault = false
				existing.UpdatedAt = in.Now.UTC()
				m.providers[id] = existing
			}
		}
	}
	p := store.AIProvider{
		ID:              m.nextUUID(),
		Name:            in.Name,
		AdapterType:     in.AdapterType,
		BaseURL:         in.BaseURL,
		APIKeyEncrypted: append([]byte(nil), in.APIKeyEncrypted...),
		APIKeyLast4:     in.APIKeyLast4,
		DefaultModel:    in.DefaultModel,
		IsEnabled:       in.IsEnabled,
		IsDefault:       in.IsDefault,
		CreatedAt:       in.Now.UTC(),
		UpdatedAt:       in.Now.UTC(),
	}
	m.providers[p.ID] = p
	return p, nil
}

func (m *memoryStore) UpdateAIProvider(_ context.Context, in store.UpdateProviderInput) (store.AIProvider, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.providers[in.ID]
	if !ok {
		return store.AIProvider{}, store.ErrNotFound
	}
	for id, other := range m.providers {
		if id != in.ID && other.Name == in.Name {
			return store.AIProvider{}, store.ErrConflict
		}
	}
	if in.IsDefault {
		for id, other := range m.providers {
			if id != in.ID && other.IsDefault {
				other.IsDefault = false
				other.UpdatedAt = in.Now.UTC()
				m.providers[id] = other
			}
		}
	}
	existing.Name = in.Name
	existing.AdapterType = in.AdapterType
	existing.BaseURL = in.BaseURL
	existing.APIKeyEncrypted = append([]byte(nil), in.APIKeyEncrypted...)
	existing.APIKeyLast4 = in.APIKeyLast4
	existing.DefaultModel = in.DefaultModel
	existing.IsEnabled = in.IsEnabled
	existing.IsDefault = in.IsDefault
	existing.UpdatedAt = in.Now.UTC()
	m.providers[in.ID] = existing
	return existing, nil
}

func (m *memoryStore) DeleteAIProvider(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.providers[id]; !ok {
		return store.ErrNotFound
	}
	delete(m.providers, id)
	return nil
}

func (m *memoryStore) ListSystemSettings(_ context.Context) ([]store.SystemSetting, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]store.SystemSetting, 0, len(m.settings))
	for _, s := range m.settings {
		out = append(out, s)
	}
	return out, nil
}

func (m *memoryStore) UpsertSystemSetting(_ context.Context, key string, valueJSON []byte, now time.Time) (store.SystemSetting, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := store.SystemSetting{
		Key:       key,
		ValueJSON: append([]byte(nil), valueJSON...),
		UpdatedAt: now.UTC(),
	}
	m.settings[key] = s
	return s, nil
}

func (m *memoryStore) CreateAuditLog(_ context.Context, in store.CreateAuditLogInput) (store.AuditLog, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry := store.AuditLog{
		ID:           m.nextUUID(),
		EventType:    in.EventType,
		Actor:        in.Actor,
		TargetType:   in.TargetType,
		TargetID:     in.TargetID,
		Status:       in.Status,
		MetadataJSON: append([]byte(nil), in.MetadataJSON...),
		CreatedAt:    time.Now().UTC(),
	}
	m.audits = append(m.audits, entry)
	return entry, nil
}

func (m *memoryStore) ListAuditLogs(_ context.Context, eventType string, limit, offset int32) ([]store.AuditLog, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	filtered := make([]store.AuditLog, 0, len(m.audits))
	for i := len(m.audits) - 1; i >= 0; i-- {
		if eventType == "" || m.audits[i].EventType == eventType {
			filtered = append(filtered, m.audits[i])
		}
	}
	total := int64(len(filtered))
	start := int(offset)
	if start >= len(filtered) {
		return []store.AuditLog{}, total, nil
	}
	end := start + int(limit)
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[start:end], total, nil
}

func (m *memoryStore) ListConversations(_ context.Context, archivedFilter string, limit, offset int32) ([]store.Conversation, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	filtered := make([]store.Conversation, 0, len(m.conversations))
	for _, c := range m.conversations {
		switch archivedFilter {
		case "active":
			if c.ArchivedAt != nil {
				continue
			}
		case "archived":
			if c.ArchivedAt == nil {
				continue
			}
		}
		filtered = append(filtered, c)
	}
	sort.Slice(filtered, func(i, j int) bool {
		if !filtered[i].UpdatedAt.Equal(filtered[j].UpdatedAt) {
			return filtered[i].UpdatedAt.After(filtered[j].UpdatedAt)
		}
		return filtered[i].ID > filtered[j].ID
	})
	total := int64(len(filtered))
	start := int(offset)
	if start >= len(filtered) {
		return []store.Conversation{}, total, nil
	}
	end := start + int(limit)
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[start:end], total, nil
}

func (m *memoryStore) GetConversationByID(_ context.Context, id string) (store.Conversation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.conversations[id]
	if !ok {
		return store.Conversation{}, store.ErrNotFound
	}
	return c, nil
}

func (m *memoryStore) CreateConversation(_ context.Context, in store.CreateConversationInput) (store.Conversation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := in.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	c := store.Conversation{
		ID:                 m.nextUUID(),
		Title:              in.Title,
		OverrideProviderID: cloneStrPtr(in.OverrideProviderID),
		OverrideModel:      cloneStrPtr(in.OverrideModel),
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	m.conversations[c.ID] = c
	return c, nil
}

func (m *memoryStore) UpdateConversation(_ context.Context, in store.UpdateConversationInput) (store.Conversation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.conversations[in.ID]
	if !ok {
		return store.Conversation{}, store.ErrNotFound
	}
	existing.Title = in.Title
	existing.OverrideProviderID = cloneStrPtr(in.OverrideProviderID)
	existing.OverrideModel = cloneStrPtr(in.OverrideModel)
	if in.ArchivedAt != nil {
		t := in.ArchivedAt.UTC()
		existing.ArchivedAt = &t
	} else {
		existing.ArchivedAt = nil
	}
	existing.UpdatedAt = in.Now.UTC()
	m.conversations[in.ID] = existing
	return existing, nil
}

func (m *memoryStore) TouchConversationUpdatedAt(_ context.Context, id string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.conversations[id]
	if !ok {
		return store.ErrNotFound
	}
	existing.UpdatedAt = now.UTC()
	m.conversations[id] = existing
	return nil
}

func (m *memoryStore) DeleteConversation(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.conversations[id]; !ok {
		return store.ErrNotFound
	}
	delete(m.conversations, id)
	remaining := m.messages[:0]
	for _, msg := range m.messages {
		if msg.ConversationID != id {
			remaining = append(remaining, msg)
		}
	}
	m.messages = remaining
	return nil
}

func (m *memoryStore) ListMessagesByConversation(_ context.Context, conversationID string, limit, offset int32) ([]store.Message, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	filtered := make([]store.Message, 0)
	for _, msg := range m.messages {
		if msg.ConversationID == conversationID {
			filtered = append(filtered, msg)
		}
	}
	total := int64(len(filtered))
	start := int(offset)
	if start >= len(filtered) {
		return []store.Message{}, total, nil
	}
	end := start + int(limit)
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[start:end], total, nil
}

func (m *memoryStore) ListRecentMessagesForContext(_ context.Context, conversationID string, limit int32) ([]store.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	filtered := make([]store.Message, 0)
	for _, msg := range m.messages {
		if msg.ConversationID == conversationID {
			filtered = append(filtered, msg)
		}
	}
	if int(limit) < len(filtered) {
		filtered = filtered[len(filtered)-int(limit):]
	}
	return filtered, nil
}

func (m *memoryStore) CreateMessage(_ context.Context, in store.CreateMessageInput) (store.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var lat *int32
	if in.LatencyMS != nil {
		v := *in.LatencyMS
		lat = &v
	}
	usage := append([]byte(nil), in.UsageJSON...)
	if len(usage) == 0 {
		usage = []byte("{}")
	}
	msg := store.Message{
		ID:             m.nextUUID(),
		ConversationID: in.ConversationID,
		Role:           in.Role,
		Content:        in.Content,
		ProviderID:     cloneStrPtr(in.ProviderID),
		ModelUsed:      cloneStrPtr(in.ModelUsed),
		UsageJSON:      usage,
		LatencyMS:      lat,
		Expression:     cloneStrPtr(in.Expression),
		CreatedAt:      time.Now().UTC(),
	}
	m.messages = append(m.messages, msg)
	return msg, nil
}

func (m *memoryStore) ListMemories(_ context.Context, filter store.ListMemoriesFilter) ([]store.Memory, int64, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var pendingCount int64
	filtered := make([]store.Memory, 0)
	queryTokens := tokenizeSimple(filter.Query)
	for _, mem := range m.memories {
		if mem.Status == "pending" {
			pendingCount++
		}
		if filter.Status != "" && mem.Status != filter.Status {
			continue
		}
		if filter.Category != "" && mem.Category != filter.Category {
			continue
		}
		if filter.Source != "" && mem.Source != filter.Source {
			continue
		}
		if len(queryTokens) > 0 && !matchesAllTokens(mem.Content, queryTokens) {
			continue
		}
		filtered = append(filtered, mem)
	}
	sort.Slice(filtered, func(i, j int) bool {
		if len(queryTokens) > 0 {
			si := tokenMatchScore(filtered[i].Content, queryTokens)
			sj := tokenMatchScore(filtered[j].Content, queryTokens)
			if si != sj {
				return si > sj
			}
		}
		if !filtered[i].CreatedAt.Equal(filtered[j].CreatedAt) {
			return filtered[i].CreatedAt.After(filtered[j].CreatedAt)
		}
		return filtered[i].ID > filtered[j].ID
	})
	total := int64(len(filtered))
	start := int(filter.Offset)
	if start >= len(filtered) {
		return []store.Memory{}, total, pendingCount, nil
	}
	end := start + int(filter.Limit)
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[start:end], total, pendingCount, nil
}

func (m *memoryStore) GetMemoryByID(_ context.Context, id string) (store.Memory, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	mem, ok := m.memories[id]
	if !ok {
		return store.Memory{}, store.ErrNotFound
	}
	return mem, nil
}

func (m *memoryStore) SearchActiveMemoriesByFTS(_ context.Context, query string, limit int32) ([]store.Memory, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tokens := tokenizeSimple(query)
	if len(tokens) == 0 {
		return nil, nil
	}
	out := make([]store.Memory, 0)
	for _, mem := range m.memories {
		if mem.Status != "active" {
			continue
		}
		if tokenMatchScore(mem.Content, tokens) > 0 {
			out = append(out, mem)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		si := tokenMatchScore(out[i].Content, tokens)
		sj := tokenMatchScore(out[j].Content, tokens)
		if si != sj {
			return si > sj
		}
		if out[i].Verified != out[j].Verified {
			return out[i].Verified
		}
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	if int(limit) < len(out) {
		out = out[:limit]
	}
	return out, nil
}

func (m *memoryStore) ListFallbackVerifiedActiveMemories(_ context.Context, limit int32) ([]store.Memory, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]store.Memory, 0)
	for _, mem := range m.memories {
		if mem.Status == "active" && mem.Verified && (mem.Category == "profile" || mem.Category == "preference") {
			out = append(out, mem)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	if int(limit) < len(out) {
		out = out[:limit]
	}
	return out, nil
}

func (m *memoryStore) ExistsDuplicateActiveOrPendingMemory(_ context.Context, content string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	target := strings.ToLower(strings.TrimSpace(content))
	for _, mem := range m.memories {
		if (mem.Status == "active" || mem.Status == "pending") &&
			strings.ToLower(strings.TrimSpace(mem.Content)) == target {
			return true, nil
		}
	}
	return false, nil
}

func (m *memoryStore) CreateMemory(_ context.Context, in store.CreateMemoryInput) (store.Memory, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := in.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	mem := store.Memory{
		ID:              m.nextUUID(),
		Category:        in.Category,
		Content:         in.Content,
		Source:          in.Source,
		Status:          in.Status,
		Verified:        in.Verified,
		Confidence:      in.Confidence,
		SourceMessageID: cloneStrPtr(in.SourceMessageID),
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	m.memories[mem.ID] = mem
	return mem, nil
}

func (m *memoryStore) UpdateMemory(_ context.Context, in store.UpdateMemoryInput) (store.Memory, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.memories[in.ID]
	if !ok {
		return store.Memory{}, store.ErrNotFound
	}
	existing.Category = in.Category
	existing.Content = in.Content
	existing.UpdatedAt = in.Now.UTC()
	m.memories[in.ID] = existing
	return existing, nil
}

func (m *memoryStore) SupersedeMemory(_ context.Context, in store.SupersedeMemoryInput) (store.Memory, store.Memory, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.memories[in.OldID]
	if !ok {
		return store.Memory{}, store.Memory{}, store.ErrNotFound
	}
	if existing.Status == "superseded" {
		return store.Memory{}, store.Memory{}, store.ErrConflict
	}
	now := in.Now.UTC()
	created := store.Memory{
		ID:              m.nextUUID(),
		Category:        in.Category,
		Content:         in.Content,
		Source:          in.Source,
		Status:          "active",
		Verified:        in.Verified,
		Confidence:      in.Confidence,
		SourceMessageID: cloneStrPtr(existing.SourceMessageID),
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	m.memories[created.ID] = created

	supID := created.ID
	existing.Status = "superseded"
	existing.SupersededBy = &supID
	existing.UpdatedAt = now
	m.memories[existing.ID] = existing
	return created, existing, nil
}

func (m *memoryStore) ApproveMemory(_ context.Context, in store.ApproveMemoryInput) (store.Memory, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.memories[in.ID]
	if !ok || existing.Status != "pending" {
		return store.Memory{}, store.ErrNotFound
	}
	existing.Status = "active"
	existing.Verified = true
	existing.Category = in.Category
	existing.Content = in.Content
	existing.UpdatedAt = in.Now.UTC()
	m.memories[in.ID] = existing
	return existing, nil
}

func (m *memoryStore) DeleteMemory(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.memories[id]; !ok {
		return store.ErrNotFound
	}
	delete(m.memories, id)
	return nil
}

func (m *memoryStore) DeletePendingMemory(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.memories[id]
	if !ok || existing.Status != "pending" {
		return store.ErrNotFound
	}
	delete(m.memories, id)
	return nil
}

func (m *memoryStore) ListPersonalityVersions(_ context.Context) ([]store.PersonalityVersion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]store.PersonalityVersion, 0, len(m.personalityVersions))
	for _, v := range m.personalityVersions {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsActive != out[j].IsActive {
			return out[i].IsActive
		}
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

func (m *memoryStore) GetPersonalityVersionByID(_ context.Context, id string) (store.PersonalityVersion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.personalityVersions[id]
	if !ok {
		return store.PersonalityVersion{}, store.ErrNotFound
	}
	return v, nil
}

func (m *memoryStore) GetActivePersonalityVersion(_ context.Context) (store.PersonalityVersion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, v := range m.personalityVersions {
		if v.IsActive {
			return v, nil
		}
	}
	return store.PersonalityVersion{}, store.ErrNotFound
}

func (m *memoryStore) CreatePersonalityVersion(_ context.Context, in store.CreatePersonalityVersionInput) (store.PersonalityVersion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if in.IsActive {
		for id, existing := range m.personalityVersions {
			if existing.IsActive {
				existing.IsActive = false
				m.personalityVersions[id] = existing
			}
		}
	}
	now := in.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	v := store.PersonalityVersion{
		ID:                   m.nextUUID(),
		VersionLabel:         in.VersionLabel,
		Source:               in.Source,
		CoreIdentityMarkdown: in.CoreIdentityMarkdown,
		ContentMarkdown:      in.ContentMarkdown,
		FewShotExamplesJSON:  append([]byte(nil), in.FewShotExamplesJSON...),
		ExpressionsJSON:      append([]byte(nil), in.ExpressionsJSON...),
		AdaptiveModesJSON:    append([]byte(nil), in.AdaptiveModesJSON...),
		ContentSHA256:        in.ContentSHA256,
		Notes:                in.Notes,
		IsActive:             in.IsActive,
		CreatedAt:            now,
	}
	m.personalityVersions[v.ID] = v
	return v, nil
}

func (m *memoryStore) ActivatePersonalityVersion(_ context.Context, id string) (store.PersonalityVersion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	target, ok := m.personalityVersions[id]
	if !ok {
		return store.PersonalityVersion{}, store.ErrNotFound
	}
	for k, existing := range m.personalityVersions {
		if existing.IsActive {
			existing.IsActive = false
			m.personalityVersions[k] = existing
		}
	}
	target.IsActive = true
	m.personalityVersions[id] = target
	return target, nil
}

func (m *memoryStore) GetOverviewMetrics(_ context.Context) (store.OverviewMetrics, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out store.OverviewMetrics
	for _, c := range m.conversations {
		if c.ArchivedAt == nil {
			out.ActiveConversations++
		}
	}
	for _, mem := range m.memories {
		switch mem.Status {
		case "pending":
			out.PendingMemories++
		case "active":
			out.ActiveMemories++
		}
	}
	for _, p := range m.providers {
		if p.IsEnabled {
			out.EnabledProviders++
		}
	}
	out.TotalMessages = int64(len(m.messages))
	for _, msg := range m.messages {
		var u struct {
			TotalTokens int64 `json:"total_tokens"`
		}
		if err := json.Unmarshal(msg.UsageJSON, &u); err == nil && u.TotalTokens > 0 {
			out.TotalTokensUsed += u.TotalTokens
		}
	}
	for _, a := range m.agents {
		if a.Status == "enabled" || a.Status == "running" {
			out.ActiveAgents++
		}
	}
	for _, task := range m.tasks {
		if task.Status == "queued" || task.Status == "running" {
			out.QueuedOrRunningTasks++
		}
	}
	for _, ap := range m.approvals {
		if ap.Status == "pending" {
			out.PendingApprovals++
		}
	}
	for _, ev := range m.evolutions {
		if ev.Status == "pending" {
			out.PendingEvolutions++
		}
	}
	return out, nil
}

func tokenizeSimple(raw string) []string {
	cleaned := strings.ToLower(strings.TrimSpace(raw))
	if cleaned == "" {
		return nil
	}
	fields := strings.FieldsFunc(cleaned, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_')
	})
	return fields
}

func matchesAllTokens(content string, tokens []string) bool {
	haystack := strings.ToLower(content)
	for _, tok := range tokens {
		if !strings.Contains(haystack, tok) {
			return false
		}
	}
	return true
}

func tokenMatchScore(content string, tokens []string) int {
	haystack := strings.ToLower(content)
	score := 0
	for _, tok := range tokens {
		score += strings.Count(haystack, tok)
	}
	return score
}

func cloneStrPtr(s *string) *string {
	if s == nil {
		return nil
	}
	v := *s
	return &v
}

type mockAIRuntime struct {
	mu          sync.Mutex
	testFn      func(context.Context, airuntime.ProviderTestRequest) (airuntime.ProviderTestResponse, error)
	chatFn      func(context.Context, airuntime.ChatCompleteRequest) (airuntime.ChatCompleteResponse, error)
	lastTestReq *airuntime.ProviderTestRequest
	lastChatReq *airuntime.ChatCompleteRequest
}

func (m *mockAIRuntime) TestProvider(ctx context.Context, req airuntime.ProviderTestRequest) (airuntime.ProviderTestResponse, error) {
	m.mu.Lock()
	reqCopy := req
	m.lastTestReq = &reqCopy
	fn := m.testFn
	m.mu.Unlock()
	if fn != nil {
		return fn(ctx, req)
	}
	return airuntime.ProviderTestResponse{OK: true, LatencyMS: 25, Error: nil}, nil
}

func (m *mockAIRuntime) CompleteChat(ctx context.Context, req airuntime.ChatCompleteRequest) (airuntime.ChatCompleteResponse, error) {
	m.mu.Lock()
	reqCopy := req
	reqCopy.Messages = append([]airuntime.ChatMessage(nil), req.Messages...)
	m.lastChatReq = &reqCopy
	fn := m.chatFn
	m.mu.Unlock()
	if fn != nil {
		return fn(ctx, req)
	}
	return airuntime.ChatCompleteResponse{
		Reply:     "Mock assistant reply",
		Usage:     airuntime.UsageInfo{PromptTokens: 10, CompletionTokens: 4, TotalTokens: 14},
		LatencyMS: 88,
	}, nil
}

func (m *mockAIRuntime) BreakerState() string {
	return "closed"
}

type testHarness struct {
	router      http.Handler
	store       *memoryStore
	cipher      *security.Cipher
	auth        *AuthHandler
	ai          *mockAIRuntime
	pin         string
	pinHash     string
	masterKey   []byte
	now         time.Time
	nowMu       sync.Mutex
	logBuf      *bytes.Buffer
	personality *personality.Loader
}

func newTestHarness(t *testing.T, cookieSecure bool, personalityPath string) *testHarness {
	t.Helper()
	const testPIN = "739204"
	pinHash, err := security.HashPIN(testPIN)
	if err != nil {
		t.Fatalf("hash test PIN: %v", err)
	}
	masterKey := bytes.Repeat([]byte{0x3c}, 32)
	cipher, err := security.NewCipher(masterKey)
	if err != nil {
		t.Fatalf("create cipher: %v", err)
	}
	pLoader, err := personality.LoadFromFile(personalityPath)
	if err != nil {
		t.Fatalf("load personality: %v", err)
	}

	var logBuf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logBuf, nil))
	st := newMemoryStore()
	auditWriter := NewAuditWriter(st, log)

	mockAI := &mockAIRuntime{}
	h := &testHarness{
		store:       st,
		cipher:      cipher,
		ai:          mockAI,
		pin:         testPIN,
		pinHash:     pinHash,
		masterKey:   masterKey,
		now:         time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC),
		logBuf:      &logBuf,
		personality: pLoader,
	}

	assembler := prompt.NewAssembler(pLoader, prompt.NewFTSMemoryContextProvider(st)).
		WithPersonalityStore(st).
		WithCompanionStore(st)
	aiStub := stubAI{res: airuntime.HealthResponse{Status: "ok", Service: "ai-runtime", Version: "0.5.0-dev"}}
	healthHandler := NewHealthHandler("0.5.0-dev", 2*time.Second, stubDB{}, aiStub, log)
	authHandler := NewAuthHandler(st, auditWriter, pinHash, 24*time.Hour, cookieSecure, log)
	authHandler.SetClock(h.clock)
	providerHandler := NewProviderHandler(st, cipher, mockAI, auditWriter, log)
	conversationHandler := NewConversationHandler(st, cipher, mockAI, assembler, auditWriter, log)
	memoryHandler := NewMemoryHandler(st, auditWriter, log)
	personalityHandler := NewPersonalityHandler(st, pLoader, auditWriter, log)
	companionHandler := NewCompanionHandler(st, pLoader, auditWriter, log)
	controlPlaneHandler := NewControlPlaneHandler(st, pLoader, auditWriter, log)
	aiModulesHandler := NewAIModulesHandler(st, pLoader, assembler, aiStub, mockAI, 2*time.Second, log)
	overviewHandler := NewOverviewHandler(st, pLoader, stubDB{}, aiStub, auditWriter, 2*time.Second, log)
	settingsHandler := NewSettingsHandler(st, pLoader, auditWriter, log)
	auditHandler := NewAuditHandler(st, log)

	h.auth = authHandler
	h.router = NewRouter(RouterDeps{
		Health:        healthHandler,
		Auth:          authHandler,
		Providers:     providerHandler,
		Conversations: conversationHandler,
		Memories:      memoryHandler,
		Personality:   personalityHandler,
		Companion:     companionHandler,
		ControlPlane:  controlPlaneHandler,
		AIModules:     aiModulesHandler,
		Overview:      overviewHandler,
		Settings:      settingsHandler,
		Audit:         auditHandler,
		Log:           log,
	})
	return h
}

func (h *testHarness) clock() time.Time {
	h.nowMu.Lock()
	defer h.nowMu.Unlock()
	return h.now
}

func (h *testHarness) advance(d time.Duration) {
	h.nowMu.Lock()
	defer h.nowMu.Unlock()
	h.now = h.now.Add(d)
}

func (h *testHarness) do(method, path, body string, cookie *http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	var bodyReader *strings.Reader
	if body != "" {
		bodyReader = strings.NewReader(body)
	} else {
		bodyReader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, bodyReader)
	req.Host = "127.0.0.1"
	req.RemoteAddr = "127.0.0.1:43210"
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return rec
}

func (h *testHarness) unlock(t *testing.T) *http.Cookie {
	t.Helper()
	rec := h.do(http.MethodPost, "/api/v1/auth/unlock", fmt.Sprintf(`{"pin":%q}`, h.pin), nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected unlock 200, got %d (body=%s)", rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == SessionCookieName {
			return c
		}
	}
	t.Fatal("missing session cookie after unlock")
	return nil
}

func TestProtectedEndpointsRejectUnauthenticated(t *testing.T) {
	h := newTestHarness(t, false, "")

	protected := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/providers", ""},
		{http.MethodPost, "/api/v1/providers", `{"name":"x"}`},
		{http.MethodPatch, "/api/v1/providers/00000000-0000-4000-8000-000000000001", `{"is_enabled":false}`},
		{http.MethodDelete, "/api/v1/providers/00000000-0000-4000-8000-000000000001", ""},
		{http.MethodGet, "/api/v1/settings", ""},
		{http.MethodPatch, "/api/v1/settings", `{"memory_mode":"auto_save"}`},
		{http.MethodGet, "/api/v1/audit-logs", ""},
		{http.MethodPost, "/api/v1/auth/lock", ""},
		{http.MethodPost, "/api/v1/auth/revoke-all", ""},
	}

	for _, tc := range protected {
		rec := h.do(tc.method, tc.path, tc.body, nil, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("expected 401 for unauthenticated %s %s, got %d", tc.method, tc.path, rec.Code)
		}
	}

	// Verify /api/v1/auth/status is public and returns authenticated: false
	statusRec := h.do(http.MethodGet, "/api/v1/auth/status", "", nil, nil)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/v1/auth/status, got %d", statusRec.Code)
	}
	var status AuthStatusResponse
	if err := json.Unmarshal(statusRec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status.Authenticated || status.ExpiresAt != nil {
		t.Fatalf("expected unauthenticated status, got %+v", status)
	}
}

func TestAuthLockoutAndRecovery(t *testing.T) {
	h := newTestHarness(t, false, "")

	// Attempts 1..4 fail with HTTP 401
	for i := 1; i <= 4; i++ {
		rec := h.do(http.MethodPost, "/api/v1/auth/unlock", `{"pin":"000000"}`, nil, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d (body=%s)", i, rec.Code, rec.Body.String())
		}
	}

	// Attempt 5 triggers 15-minute lockout -> HTTP 429
	rec5 := h.do(http.MethodPost, "/api/v1/auth/unlock", `{"pin":"000000"}`, nil, nil)
	if rec5.Code != http.StatusTooManyRequests {
		t.Fatalf("attempt 5: expected 429, got %d (body=%s)", rec5.Code, rec5.Body.String())
	}
	if rec5.Header().Get("Retry-After") != "900" {
		t.Errorf("expected Retry-After=900, got %q", rec5.Header().Get("Retry-After"))
	}
	var lockResp LockoutErrorResponse
	if err := json.Unmarshal(rec5.Body.Bytes(), &lockResp); err != nil {
		t.Fatalf("decode lockout body: %v", err)
	}
	if lockResp.RetryAfterSeconds != 900 {
		t.Errorf("expected retry_after_seconds=900, got %d", lockResp.RetryAfterSeconds)
	}

	// Attempt 6 while locked (even with CORRECT PIN) must still return 429
	h.advance(5 * time.Minute)
	rec6 := h.do(http.MethodPost, "/api/v1/auth/unlock", fmt.Sprintf(`{"pin":%q}`, h.pin), nil, nil)
	if rec6.Code != http.StatusTooManyRequests {
		t.Fatalf("attempt during lockout: expected 429, got %d", rec6.Code)
	}

	// Advance past 15-minute window -> correct PIN unlocks cleanly
	h.advance(10*time.Minute + time.Second)
	cookie := h.unlock(t)
	if !cookie.HttpOnly {
		t.Errorf("expected HttpOnly cookie")
	}
	if cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("expected SameSite=Strict, got %v", cookie.SameSite)
	}
	if cookie.Secure {
		t.Errorf("expected Secure=false in DEV harness")
	}

	// Authenticated status now returns true with RFC3339 expires_at
	statusRec := h.do(http.MethodGet, "/api/v1/auth/status", "", cookie, nil)
	var status AuthStatusResponse
	if err := json.Unmarshal(statusRec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode auth status: %v", err)
	}
	if !status.Authenticated || status.ExpiresAt == nil {
		t.Fatalf("expected authenticated status with expires_at, got %+v", status)
	}

	// Verify failed counter was reset after successful unlock (single wrong PIN -> 401, not 429)
	recAfter := h.do(http.MethodPost, "/api/v1/auth/unlock", `{"pin":"999999"}`, nil, nil)
	if recAfter.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after reset counter, got %d", recAfter.Code)
	}
}

func TestSessionCookieSecureFlagAndRevocation(t *testing.T) {
	h := newTestHarness(t, true, "")

	c1 := h.unlock(t)
	if !c1.Secure || !c1.HttpOnly || c1.SameSite != http.SameSiteStrictMode {
		t.Fatalf("unexpected cookie flags: secure=%v httpOnly=%v sameSite=%v", c1.Secure, c1.HttpOnly, c1.SameSite)
	}
	c2 := h.unlock(t)
	c3 := h.unlock(t)

	// Lock revokes only c1
	lockRec := h.do(http.MethodPost, "/api/v1/auth/lock", "", c1, nil)
	if lockRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on lock, got %d", lockRec.Code)
	}
	if rec := h.do(http.MethodGet, "/api/v1/settings", "", c1, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected revoked c1 to get 401, got %d", rec.Code)
	}
	if rec := h.do(http.MethodGet, "/api/v1/settings", "", c2, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected c2 to remain active after locking c1, got %d", rec.Code)
	}

	// Revoke-all invalidates both c2 and c3
	revRec := h.do(http.MethodPost, "/api/v1/auth/revoke-all", "", c2, nil)
	if revRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on revoke-all, got %d", revRec.Code)
	}
	var revBody map[string]any
	if err := json.Unmarshal(revRec.Body.Bytes(), &revBody); err != nil {
		t.Fatalf("decode revoke-all: %v", err)
	}
	if revBody["revoked_count"] != float64(2) {
		t.Errorf("expected revoked_count=2, got %v", revBody["revoked_count"])
	}
	for idx, c := range []*http.Cookie{c2, c3} {
		if rec := h.do(http.MethodGet, "/api/v1/providers", "", c, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("session %d should be 401 after revoke-all, got %d", idx+2, rec.Code)
		}
	}
}

func TestSameOriginGuard(t *testing.T) {
	h := newTestHarness(t, false, "")
	cookie := h.unlock(t)

	// Cross-origin POST rejected with 403
	rec := h.do(http.MethodPost, "/api/v1/providers", `{"name":"bad"}`, cookie, map[string]string{
		"Origin": "https://evil.example",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin POST, got %d", rec.Code)
	}

	// Matching hostname (even with Nginx port :8080) allowed
	recOK := h.do(http.MethodPatch, "/api/v1/settings", `{"memory_mode":"auto_save"}`, cookie, map[string]string{
		"Origin": "http://127.0.0.1:8080",
	})
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 for same-origin PATCH, got %d (body=%s)", recOK.Code, recOK.Body.String())
	}
}

func TestProvidersCRUDAndEncryption(t *testing.T) {
	h := newTestHarness(t, false, "")
	cookie := h.unlock(t)

	rawKey1 := "sk-live-secret-provider-alpha-9876"
	rawKey2 := "AIzaSySecretProviderBetaKey-4321"
	rotatedKey := "sk-live-rotated-provider-alpha-5555"

	// Create provider 1 as default
	create1 := h.do(http.MethodPost, "/api/v1/providers", fmt.Sprintf(`{
		"name": "Primary OpenAI Compatible",
		"adapter_type": "openai_compatible",
		"base_url": "https://api.example.com/v1",
		"api_key": %q,
		"default_model": "gpt-4o-mini",
		"is_enabled": true,
		"is_default": true
	}`, rawKey1), cookie, nil)
	if create1.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating provider 1, got %d (body=%s)", create1.Code, create1.Body.String())
	}
	if strings.Contains(create1.Body.String(), rawKey1) {
		t.Fatalf("raw API key leaked in create response: %s", create1.Body.String())
	}

	var p1 ProviderResponse
	if err := json.Unmarshal(create1.Body.Bytes(), &p1); err != nil {
		t.Fatalf("decode provider 1: %v", err)
	}
	if p1.APIKeyLast4 != "9876" || !p1.IsDefault {
		t.Fatalf("unexpected provider 1 response: %+v", p1)
	}

	// Verify at-rest AES-256-GCM encryption in store
	stored1, err := h.store.GetAIProviderByID(context.Background(), p1.ID)
	if err != nil {
		t.Fatalf("fetch stored provider 1: %v", err)
	}
	if bytes.Contains(stored1.APIKeyEncrypted, []byte(rawKey1)) {
		t.Fatal("stored API key must be encrypted, not plaintext")
	}
	decrypted1, err := h.cipher.Decrypt(stored1.APIKeyEncrypted)
	if err != nil || decrypted1 != rawKey1 {
		t.Fatalf("AES-256-GCM round-trip failed: err=%v got=%q", err, decrypted1)
	}
	origCiphertext := append([]byte(nil), stored1.APIKeyEncrypted...)

	// Duplicate name returns 409 Conflict
	dupRec := h.do(http.MethodPost, "/api/v1/providers", fmt.Sprintf(`{
		"name": "Primary OpenAI Compatible",
		"adapter_type": "openai_compatible",
		"base_url": "https://api.example.com/v1",
		"api_key": %q,
		"default_model": "gpt-4o-mini"
	}`, rawKey1), cookie, nil)
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate provider name, got %d", dupRec.Code)
	}

	// Create provider 2 as default -> atomically unsets provider 1 is_default
	create2 := h.do(http.MethodPost, "/api/v1/providers", fmt.Sprintf(`{
		"name": "Gemini Native",
		"adapter_type": "gemini_native",
		"base_url": "https://generativelanguage.googleapis.com",
		"api_key": %q,
		"default_model": "gemini-2.5-flash",
		"is_default": true
	}`, rawKey2), cookie, nil)
	if create2.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating provider 2, got %d (body=%s)", create2.Code, create2.Body.String())
	}

	// List providers and confirm masking + single default
	listRec := h.do(http.MethodGet, "/api/v1/providers", "", cookie, nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("expected 200 listing providers, got %d", listRec.Code)
	}
	listBody := listRec.Body.String()
	if strings.Contains(listBody, rawKey1) || strings.Contains(listBody, rawKey2) || strings.Contains(listBody, "api_key_encrypted") {
		t.Fatalf("sensitive provider key material leaked in list response: %s", listBody)
	}
	var listResp struct {
		Providers []ProviderResponse `json:"providers"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode providers list: %v", err)
	}
	if len(listResp.Providers) != 2 {
		t.Fatalf("expected 2 providers, got %d", len(listResp.Providers))
	}
	defaultCount := 0
	for _, p := range listResp.Providers {
		if p.IsDefault {
			defaultCount++
			if p.Name != "Gemini Native" {
				t.Errorf("expected Gemini Native to be sole default, got %q", p.Name)
			}
		}
	}
	if defaultCount != 1 {
		t.Fatalf("expected exactly 1 default provider, got %d", defaultCount)
	}

	// Partial PATCH without api_key keeps ciphertext intact
	patchNoKey := h.do(http.MethodPatch, "/api/v1/providers/"+p1.ID, `{"default_model":"gpt-4.1-mini"}`, cookie, nil)
	if patchNoKey.Code != http.StatusOK {
		t.Fatalf("expected 200 on partial patch, got %d (body=%s)", patchNoKey.Code, patchNoKey.Body.String())
	}
	storedAfterNoKey, _ := h.store.GetAIProviderByID(context.Background(), p1.ID)
	if !bytes.Equal(storedAfterNoKey.APIKeyEncrypted, origCiphertext) {
		t.Fatal("expected ciphertext unchanged when api_key omitted from PATCH")
	}

	// PATCH with new api_key re-encrypts and updates api_key_last4
	patchRotate := h.do(http.MethodPatch, "/api/v1/providers/"+p1.ID, fmt.Sprintf(`{"api_key":%q}`, rotatedKey), cookie, nil)
	if patchRotate.Code != http.StatusOK {
		t.Fatalf("expected 200 rotating key, got %d (body=%s)", patchRotate.Code, patchRotate.Body.String())
	}
	if strings.Contains(patchRotate.Body.String(), rotatedKey) {
		t.Fatal("rotated raw API key leaked in PATCH response")
	}
	var rotatedResp ProviderResponse
	_ = json.Unmarshal(patchRotate.Body.Bytes(), &rotatedResp)
	if rotatedResp.APIKeyLast4 != "5555" {
		t.Errorf("expected updated last4=5555, got %q", rotatedResp.APIKeyLast4)
	}
	storedRotated, _ := h.store.GetAIProviderByID(context.Background(), p1.ID)
	decRotated, err := h.cipher.Decrypt(storedRotated.APIKeyEncrypted)
	if err != nil || decRotated != rotatedKey {
		t.Fatalf("expected rotated key decrypt match, got %q err=%v", decRotated, err)
	}

	// Validation error cases
	invalidCases := []struct {
		method string
		path   string
		body   string
		want   int
	}{
		{http.MethodPost, "/api/v1/providers", `{"name":"Bad","adapter_type":"anthropic","base_url":"https://x.test","api_key":"12345678","default_model":"m"}`, http.StatusBadRequest},
		{http.MethodPost, "/api/v1/providers", `{"name":"BadURL","adapter_type":"openai_compatible","base_url":"ftp://x.test","api_key":"12345678","default_model":"m"}`, http.StatusBadRequest},
		{http.MethodPatch, "/api/v1/providers/not-a-uuid", `{"is_enabled":false}`, http.StatusBadRequest},
		{http.MethodPatch, "/api/v1/providers/00000000-0000-4000-8000-999999999999", `{"is_enabled":false}`, http.StatusNotFound},
		{http.MethodDelete, "/api/v1/providers/not-a-uuid", "", http.StatusBadRequest},
	}
	for _, tc := range invalidCases {
		rec := h.do(tc.method, tc.path, tc.body, cookie, nil)
		if rec.Code != tc.want {
			t.Errorf("%s %s: expected %d, got %d (body=%s)", tc.method, tc.path, tc.want, rec.Code, rec.Body.String())
		}
	}

	// Delete provider 1 -> 204, second delete -> 404
	del1 := h.do(http.MethodDelete, "/api/v1/providers/"+p1.ID, "", cookie, nil)
	if del1.Code != http.StatusNoContent {
		t.Fatalf("expected 204 deleting provider, got %d", del1.Code)
	}
	delAgain := h.do(http.MethodDelete, "/api/v1/providers/"+p1.ID, "", cookie, nil)
	if delAgain.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting already-deleted provider, got %d", delAgain.Code)
	}

	// Wave 2A Control Plane /api/v1/tools is live (200), while unimplemented Wave 3+ external webhooks return 404
	wave2Tools := h.do(http.MethodGet, "/api/v1/tools", "", cookie, nil)
	if wave2Tools.Code != http.StatusOK {
		t.Fatalf("expected 200 for Wave 2A /api/v1/tools, got %d", wave2Tools.Code)
	}
	wave3Unimpl := h.do(http.MethodGet, "/api/v1/webhooks/external", "", cookie, nil)
	if wave3Unimpl.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unimplemented Wave 3+ endpoint, got %d", wave3Unimpl.Code)
	}

	// Check audit logs & logs for ZERO secret leakage
	auditRec := h.do(http.MethodGet, "/api/v1/audit-logs?limit=50", "", cookie, nil)
	if auditRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on audit logs, got %d", auditRec.Code)
	}
	auditBody := auditRec.Body.String()
	logOutput := h.logBuf.String()
	masterHex := hex.EncodeToString(h.masterKey)
	for _, secret := range []string{h.pin, h.pinHash, cookie.Value, masterHex, rawKey1, rawKey2, rotatedKey} {
		if strings.Contains(auditBody, secret) {
			t.Fatalf("secret %q leaked into audit logs response", secret)
		}
		if strings.Contains(logOutput, secret) {
			t.Fatalf("secret %q leaked into structured server logs", secret)
		}
	}
}

func TestSettingsValidationAndPersonalityStatus(t *testing.T) {
	// 1. Unconfigured personality -> loaded: false
	h := newTestHarness(t, false, "")
	cookie := h.unlock(t)

	getRec := h.do(http.MethodGet, "/api/v1/settings", "", cookie, nil)
	if getRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET /settings, got %d", getRec.Code)
	}
	var got SettingsResponse
	if err := json.Unmarshal(getRec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	if got.MemoryMode != MemoryModeApprovalRequired || got.ContextWindowMessages != DefaultContextWindowMessages {
		t.Fatalf("unexpected default settings: %+v", got)
	}
	if got.Personality.Loaded {
		t.Fatalf("expected personality.loaded=false when unconfigured, got %+v", got.Personality)
	}

	// Valid PATCH
	patchRec := h.do(http.MethodPatch, "/api/v1/settings", `{"memory_mode":"auto_save","context_window_messages":40}`, cookie, nil)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on PATCH /settings, got %d (body=%s)", patchRec.Code, patchRec.Body.String())
	}
	var updated SettingsResponse
	_ = json.Unmarshal(patchRec.Body.Bytes(), &updated)
	if updated.MemoryMode != MemoryModeAutoSave || updated.ContextWindowMessages != 40 {
		t.Fatalf("expected updated settings, got %+v", updated)
	}

	// Invalid enum, out-of-range context window, empty payload, unknown read-only field -> 400
	for _, payload := range []string{
		`{"memory_mode":"always_forget"}`,
		`{"context_window_messages":0}`,
		`{"context_window_messages":500}`,
		`{}`,
		`{"personality":{"loaded":true}}`,
	} {
		bad := h.do(http.MethodPatch, "/api/v1/settings", payload, cookie, nil)
		if bad.Code != http.StatusBadRequest {
			t.Errorf("payload %s: expected 400, got %d", payload, bad.Code)
		}
	}

	// 2. Real Owner personality file mounted -> loaded: true with sha256 digest
	specPath := filepath.Join(t.TempDir(), "OWNER_SPEC.md")
	if err := os.WriteFile(specPath, []byte("# Owner Supplied Spec\n"), 0o600); err != nil {
		t.Fatalf("write temp spec: %v", err)
	}
	hWithSpec := newTestHarness(t, false, specPath)
	cSpec := hWithSpec.unlock(t)
	specRec := hWithSpec.do(http.MethodGet, "/api/v1/settings", "", cSpec, nil)
	if specRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET /settings with spec, got %d", specRec.Code)
	}
	var specSettings SettingsResponse
	_ = json.Unmarshal(specRec.Body.Bytes(), &specSettings)
	if !specSettings.Personality.Loaded || !strings.HasPrefix(specSettings.Personality.VersionOrHash, "sha256:") {
		t.Fatalf("expected loaded personality with sha256 digest, got %+v", specSettings.Personality)
	}
}

func TestAuditLogsPaginationFilteringAndSanitizer(t *testing.T) {
	h := newTestHarness(t, false, "")
	cookie := h.unlock(t)

	// Trigger several audited events
	_ = h.do(http.MethodPatch, "/api/v1/settings", `{"memory_mode":"auto_save"}`, cookie, nil)
	_ = h.do(http.MethodPatch, "/api/v1/settings", `{"context_window_messages":25}`, cookie, nil)

	// Filter by event_type=settings.updated
	recFiltered := h.do(http.MethodGet, "/api/v1/audit-logs?event_type=settings.updated&limit=1&offset=0", "", cookie, nil)
	if recFiltered.Code != http.StatusOK {
		t.Fatalf("expected 200 filtering audit logs, got %d", recFiltered.Code)
	}
	var resp AuditLogsResponse
	if err := json.Unmarshal(recFiltered.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode audit logs: %v", err)
	}
	if resp.Total != 2 || len(resp.Items) != 1 || resp.Items[0].EventType != "settings.updated" {
		t.Fatalf("unexpected filtered audit response: total=%d len=%d", resp.Total, len(resp.Items))
	}

	// Invalid pagination parameters -> 400
	for _, query := range []string{"limit=0", "limit=201", "offset=-1", "limit=abc"} {
		bad := h.do(http.MethodGet, "/api/v1/audit-logs?"+query, "", cookie, nil)
		if bad.Code != http.StatusBadRequest {
			t.Errorf("query %s: expected 400, got %d", query, bad.Code)
		}
	}

	// Verify SanitizeAuditMetadata strips forbidden keys recursively while preserving api_key_last4
	sanitized := string(SanitizeAuditMetadata(map[string]any{
		"name":          "Demo",
		"api_key_last4": "1234",
		"api_key":       "sk-must-not-appear",
		"pin":           "999999",
		"session_token": "tok-must-not-appear",
		"master_key":    "mk-must-not-appear",
		"nested": map[string]any{
			"secret_value": "hidden",
			"safe_field":   "visible",
		},
	}))
	for _, forbidden := range []string{"sk-must-not-appear", "999999", "tok-must-not-appear", "mk-must-not-appear", "hidden"} {
		if strings.Contains(sanitized, forbidden) {
			t.Fatalf("SanitizeAuditMetadata leaked %q: %s", forbidden, sanitized)
		}
	}
	if !strings.Contains(sanitized, `"api_key_last4":"1234"`) || !strings.Contains(sanitized, `"safe_field":"visible"`) {
		t.Fatalf("SanitizeAuditMetadata dropped allowed fields: %s", sanitized)
	}
}
