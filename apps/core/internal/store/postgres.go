package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"fala/core/internal/db/sqlc"
)

const pgUniqueViolationCode = "23505"

// PostgresStore implements Store over PostgreSQL using pgxpool and SQLC queries.
type PostgresStore struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
}

// NewPostgresStore creates a PostgresStore backed by pool.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{
		pool:    pool,
		queries: sqlc.New(pool),
	}
}

func (s *PostgresStore) CreateAuthSession(ctx context.Context, tokenHash string, expiresAt time.Time, userAgent string) (AuthSession, error) {
	row, err := s.queries.CreateAuthSession(ctx, sqlc.CreateAuthSessionParams{
		TokenHash: tokenHash,
		ExpiresAt: toTimestamptz(expiresAt),
		UserAgent: userAgent,
	})
	if err != nil {
		return AuthSession{}, mapPGError(err)
	}
	return mapAuthSession(row), nil
}

func (s *PostgresStore) GetActiveAuthSessionByTokenHash(ctx context.Context, tokenHash string, now time.Time) (AuthSession, error) {
	row, err := s.queries.GetActiveAuthSessionByTokenHash(ctx, sqlc.GetActiveAuthSessionByTokenHashParams{
		TokenHash: tokenHash,
		ExpiresAt: toTimestamptz(now),
	})
	if err != nil {
		return AuthSession{}, mapPGError(err)
	}
	return mapAuthSession(row), nil
}

func (s *PostgresStore) RevokeAuthSessionByID(ctx context.Context, id string, revokedAt time.Time) (int64, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return 0, ErrNotFound
	}
	n, err := s.queries.RevokeAuthSessionByID(ctx, sqlc.RevokeAuthSessionByIDParams{
		ID:        uid,
		RevokedAt: toTimestamptz(revokedAt),
	})
	return n, mapPGError(err)
}

func (s *PostgresStore) RevokeAllAuthSessions(ctx context.Context, revokedAt time.Time) (int64, error) {
	n, err := s.queries.RevokeAllAuthSessions(ctx, toTimestamptz(revokedAt))
	return n, mapPGError(err)
}

func (s *PostgresStore) GetAuthAttemptByClientKey(ctx context.Context, clientKey string) (AuthAttempt, error) {
	row, err := s.queries.GetAuthAttemptByClientKey(ctx, clientKey)
	if err != nil {
		return AuthAttempt{}, mapPGError(err)
	}
	return mapAuthAttempt(row), nil
}

func (s *PostgresStore) UpsertAuthAttempt(ctx context.Context, clientKey string, failedCount int, lockedUntil *time.Time, now time.Time) (AuthAttempt, error) {
	row, err := s.queries.UpsertAuthAttempt(ctx, sqlc.UpsertAuthAttemptParams{
		ClientKey:   clientKey,
		FailedCount: int32(failedCount),
		LockedUntil: toOptionalTimestamptz(lockedUntil),
		UpdatedAt:   toTimestamptz(now),
	})
	if err != nil {
		return AuthAttempt{}, mapPGError(err)
	}
	return mapAuthAttempt(row), nil
}

func (s *PostgresStore) ResetAuthAttempt(ctx context.Context, clientKey string, now time.Time) error {
	err := s.queries.ResetAuthAttempt(ctx, sqlc.ResetAuthAttemptParams{
		ClientKey: clientKey,
		UpdatedAt: toTimestamptz(now),
	})
	return mapPGError(err)
}

func (s *PostgresStore) ListAIProviders(ctx context.Context) ([]AIProvider, error) {
	rows, err := s.queries.ListAIProviders(ctx)
	if err != nil {
		return nil, mapPGError(err)
	}
	out := make([]AIProvider, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapAIProvider(r))
	}
	return out, nil
}

func (s *PostgresStore) GetAIProviderByID(ctx context.Context, id string) (AIProvider, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return AIProvider{}, ErrNotFound
	}
	row, err := s.queries.GetAIProviderByID(ctx, uid)
	if err != nil {
		return AIProvider{}, mapPGError(err)
	}
	return mapAIProvider(row), nil
}

func (s *PostgresStore) GetDefaultEnabledAIProvider(ctx context.Context) (AIProvider, error) {
	row, err := s.queries.GetDefaultEnabledAIProvider(ctx)
	if err != nil {
		return AIProvider{}, mapPGError(err)
	}
	return mapAIProvider(row), nil
}

func (s *PostgresStore) CreateAIProvider(ctx context.Context, in CreateProviderInput) (AIProvider, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return AIProvider{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)
	if in.IsDefault {
		if err := qtx.ClearDefaultAIProviders(ctx, toTimestamptz(in.Now)); err != nil {
			return AIProvider{}, mapPGError(err)
		}
	}

	row, err := qtx.CreateAIProvider(ctx, sqlc.CreateAIProviderParams{
		Name:            in.Name,
		AdapterType:     in.AdapterType,
		BaseUrl:         in.BaseURL,
		ApiKeyEncrypted: in.APIKeyEncrypted,
		ApiKeyLast4:     in.APIKeyLast4,
		DefaultModel:    in.DefaultModel,
		IsEnabled:       in.IsEnabled,
		IsDefault:       in.IsDefault,
	})
	if err != nil {
		return AIProvider{}, mapPGError(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return AIProvider{}, mapPGError(err)
	}
	return mapAIProvider(row), nil
}

func (s *PostgresStore) UpdateAIProvider(ctx context.Context, in UpdateProviderInput) (AIProvider, error) {
	uid, err := ParseUUID(in.ID)
	if err != nil {
		return AIProvider{}, ErrNotFound
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return AIProvider{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)
	if in.IsDefault {
		if err := qtx.ClearDefaultAIProviders(ctx, toTimestamptz(in.Now)); err != nil {
			return AIProvider{}, mapPGError(err)
		}
	}

	row, err := qtx.UpdateAIProvider(ctx, sqlc.UpdateAIProviderParams{
		ID:              uid,
		Name:            in.Name,
		AdapterType:     in.AdapterType,
		BaseUrl:         in.BaseURL,
		ApiKeyEncrypted: in.APIKeyEncrypted,
		ApiKeyLast4:     in.APIKeyLast4,
		DefaultModel:    in.DefaultModel,
		IsEnabled:       in.IsEnabled,
		IsDefault:       in.IsDefault,
		UpdatedAt:       toTimestamptz(in.Now),
	})
	if err != nil {
		return AIProvider{}, mapPGError(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return AIProvider{}, mapPGError(err)
	}
	return mapAIProvider(row), nil
}

func (s *PostgresStore) DeleteAIProvider(ctx context.Context, id string) error {
	uid, err := ParseUUID(id)
	if err != nil {
		return ErrNotFound
	}
	n, err := s.queries.DeleteAIProvider(ctx, uid)
	if err != nil {
		return mapPGError(err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) ListSystemSettings(ctx context.Context) ([]SystemSetting, error) {
	rows, err := s.queries.ListSystemSettings(ctx)
	if err != nil {
		return nil, mapPGError(err)
	}
	out := make([]SystemSetting, 0, len(rows))
	for _, r := range rows {
		out = append(out, SystemSetting{
			Key:       r.Key,
			ValueJSON: r.ValueJson,
			UpdatedAt: r.UpdatedAt.Time.UTC(),
		})
	}
	return out, nil
}

func (s *PostgresStore) UpsertSystemSetting(ctx context.Context, key string, valueJSON []byte, now time.Time) (SystemSetting, error) {
	row, err := s.queries.UpsertSystemSetting(ctx, sqlc.UpsertSystemSettingParams{
		Key:       key,
		ValueJson: valueJSON,
		UpdatedAt: toTimestamptz(now),
	})
	if err != nil {
		return SystemSetting{}, mapPGError(err)
	}
	return SystemSetting{
		Key:       row.Key,
		ValueJSON: row.ValueJson,
		UpdatedAt: row.UpdatedAt.Time.UTC(),
	}, nil
}

func (s *PostgresStore) CreateAuditLog(ctx context.Context, in CreateAuditLogInput) (AuditLog, error) {
	meta := in.MetadataJSON
	if len(meta) == 0 {
		meta = []byte("{}")
	}
	row, err := s.queries.CreateAuditLog(ctx, sqlc.CreateAuditLogParams{
		EventType:    in.EventType,
		Actor:        in.Actor,
		TargetType:   in.TargetType,
		TargetID:     in.TargetID,
		Status:       in.Status,
		MetadataJson: meta,
	})
	if err != nil {
		return AuditLog{}, mapPGError(err)
	}
	return mapAuditLog(row), nil
}

func (s *PostgresStore) ListAuditLogs(ctx context.Context, eventType string, limit, offset int32) ([]AuditLog, int64, error) {
	var filter pgtype.Text
	if eventType != "" {
		filter = pgtype.Text{String: eventType, Valid: true}
	}

	total, err := s.queries.CountAuditLogs(ctx, filter)
	if err != nil {
		return nil, 0, mapPGError(err)
	}

	rows, err := s.queries.ListAuditLogs(ctx, sqlc.ListAuditLogsParams{
		EventType:   filter,
		LimitCount:  limit,
		OffsetCount: offset,
	})
	if err != nil {
		return nil, 0, mapPGError(err)
	}

	out := make([]AuditLog, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapAuditLog(r))
	}
	return out, total, nil
}

func (s *PostgresStore) ListConversations(ctx context.Context, archivedFilter string, limit, offset int32) ([]Conversation, int64, error) {
	total, err := s.queries.CountConversations(ctx, archivedFilter)
	if err != nil {
		return nil, 0, mapPGError(err)
	}
	rows, err := s.queries.ListConversations(ctx, sqlc.ListConversationsParams{
		ArchivedFilter: archivedFilter,
		LimitCount:     limit,
		OffsetCount:    offset,
	})
	if err != nil {
		return nil, 0, mapPGError(err)
	}
	out := make([]Conversation, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapConversation(r))
	}
	return out, total, nil
}

func (s *PostgresStore) GetConversationByID(ctx context.Context, id string) (Conversation, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return Conversation{}, ErrNotFound
	}
	row, err := s.queries.GetConversationByID(ctx, uid)
	if err != nil {
		return Conversation{}, mapPGError(err)
	}
	return mapConversation(row), nil
}

func (s *PostgresStore) CreateConversation(ctx context.Context, in CreateConversationInput) (Conversation, error) {
	overrideProv, err := toOptionalUUID(in.OverrideProviderID)
	if err != nil {
		return Conversation{}, err
	}
	row, err := s.queries.CreateConversation(ctx, sqlc.CreateConversationParams{
		Title:              in.Title,
		OverrideProviderID: overrideProv,
		OverrideModel:      toOptionalText(in.OverrideModel),
	})
	if err != nil {
		return Conversation{}, mapPGError(err)
	}
	return mapConversation(row), nil
}

func (s *PostgresStore) UpdateConversation(ctx context.Context, in UpdateConversationInput) (Conversation, error) {
	uid, err := ParseUUID(in.ID)
	if err != nil {
		return Conversation{}, ErrNotFound
	}
	overrideProv, err := toOptionalUUID(in.OverrideProviderID)
	if err != nil {
		return Conversation{}, err
	}
	row, err := s.queries.UpdateConversation(ctx, sqlc.UpdateConversationParams{
		ID:                 uid,
		Title:              in.Title,
		OverrideProviderID: overrideProv,
		OverrideModel:      toOptionalText(in.OverrideModel),
		ArchivedAt:         toOptionalTimestamptz(in.ArchivedAt),
		UpdatedAt:          toTimestamptz(in.Now),
	})
	if err != nil {
		return Conversation{}, mapPGError(err)
	}
	return mapConversation(row), nil
}

func (s *PostgresStore) TouchConversationUpdatedAt(ctx context.Context, id string, now time.Time) error {
	uid, err := ParseUUID(id)
	if err != nil {
		return ErrNotFound
	}
	return mapPGError(s.queries.TouchConversationUpdatedAt(ctx, sqlc.TouchConversationUpdatedAtParams{
		ID:        uid,
		UpdatedAt: toTimestamptz(now),
	}))
}

func (s *PostgresStore) DeleteConversation(ctx context.Context, id string) error {
	uid, err := ParseUUID(id)
	if err != nil {
		return ErrNotFound
	}
	n, err := s.queries.DeleteConversation(ctx, uid)
	if err != nil {
		return mapPGError(err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) ListMessagesByConversation(ctx context.Context, conversationID string, limit, offset int32) ([]Message, int64, error) {
	cid, err := ParseUUID(conversationID)
	if err != nil {
		return nil, 0, ErrNotFound
	}
	total, err := s.queries.CountMessagesByConversation(ctx, cid)
	if err != nil {
		return nil, 0, mapPGError(err)
	}
	rows, err := s.queries.ListMessagesByConversation(ctx, sqlc.ListMessagesByConversationParams{
		ConversationID: cid,
		LimitCount:     limit,
		OffsetCount:    offset,
	})
	if err != nil {
		return nil, 0, mapPGError(err)
	}
	out := make([]Message, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapMessageFields(r.ID, r.ConversationID, r.Role, r.Content, r.ProviderID, r.ModelUsed, r.UsageJson, r.LatencyMs, r.Expression, r.CreatedAt))
	}
	return out, total, nil
}

func (s *PostgresStore) ListRecentMessagesForContext(ctx context.Context, conversationID string, limit int32) ([]Message, error) {
	cid, err := ParseUUID(conversationID)
	if err != nil {
		return nil, ErrNotFound
	}
	rows, err := s.queries.ListRecentMessagesForContext(ctx, sqlc.ListRecentMessagesForContextParams{
		ConversationID: cid,
		LimitCount:     limit,
	})
	if err != nil {
		return nil, mapPGError(err)
	}
	out := make([]Message, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapMessageFields(r.ID, r.ConversationID, r.Role, r.Content, r.ProviderID, r.ModelUsed, r.UsageJson, r.LatencyMs, r.Expression, r.CreatedAt))
	}
	return out, nil
}

func (s *PostgresStore) CreateMessage(ctx context.Context, in CreateMessageInput) (Message, error) {
	cid, err := ParseUUID(in.ConversationID)
	if err != nil {
		return Message{}, ErrNotFound
	}
	provID, err := toOptionalUUID(in.ProviderID)
	if err != nil {
		return Message{}, err
	}
	usage := in.UsageJSON
	if len(usage) == 0 {
		usage = []byte("{}")
	}
	var latency pgtype.Int4
	if in.LatencyMS != nil {
		latency = pgtype.Int4{Int32: *in.LatencyMS, Valid: true}
	}
	r, err := s.queries.CreateMessage(ctx, sqlc.CreateMessageParams{
		ConversationID: cid,
		Role:           in.Role,
		Content:        in.Content,
		ProviderID:     provID,
		ModelUsed:      toOptionalText(in.ModelUsed),
		UsageJson:      usage,
		LatencyMs:      latency,
		Expression:     toOptionalText(in.Expression),
	})
	if err != nil {
		return Message{}, mapPGError(err)
	}
	return mapMessageFields(r.ID, r.ConversationID, r.Role, r.Content, r.ProviderID, r.ModelUsed, r.UsageJson, r.LatencyMs, r.Expression, r.CreatedAt), nil
}

func (s *PostgresStore) ListMemories(ctx context.Context, filter ListMemoriesFilter) ([]Memory, int64, int64, error) {
	total, err := s.queries.CountMemories(ctx, sqlc.CountMemoriesParams{
		StatusFilter:   filter.Status,
		CategoryFilter: filter.Category,
		SourceFilter:   filter.Source,
		SearchQuery:    filter.Query,
	})
	if err != nil {
		return nil, 0, 0, mapPGError(err)
	}

	pendingCount, err := s.queries.CountPendingMemories(ctx)
	if err != nil {
		return nil, 0, 0, mapPGError(err)
	}

	rows, err := s.queries.ListMemories(ctx, sqlc.ListMemoriesParams{
		StatusFilter:   filter.Status,
		CategoryFilter: filter.Category,
		SourceFilter:   filter.Source,
		SearchQuery:    filter.Query,
		LimitCount:     filter.Limit,
		OffsetCount:    filter.Offset,
	})
	if err != nil {
		return nil, 0, 0, mapPGError(err)
	}

	out := make([]Memory, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapMemoryFields(r.ID, r.Category, r.Content, r.Source, r.Status, r.Verified, r.Confidence, r.SourceMessageID, r.SupersededBy, r.CreatedAt, r.UpdatedAt))
	}
	return out, total, pendingCount, nil
}

func (s *PostgresStore) GetMemoryByID(ctx context.Context, id string) (Memory, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return Memory{}, ErrNotFound
	}
	r, err := s.queries.GetMemoryByID(ctx, uid)
	if err != nil {
		return Memory{}, mapPGError(err)
	}
	return mapMemoryFields(r.ID, r.Category, r.Content, r.Source, r.Status, r.Verified, r.Confidence, r.SourceMessageID, r.SupersededBy, r.CreatedAt, r.UpdatedAt), nil
}

func (s *PostgresStore) SearchActiveMemoriesByFTS(ctx context.Context, query string, limit int32) ([]Memory, error) {
	rows, err := s.queries.SearchActiveMemoriesByFTS(ctx, sqlc.SearchActiveMemoriesByFTSParams{
		TsQuery:    query,
		LimitCount: limit,
	})
	if err != nil {
		return nil, mapPGError(err)
	}
	out := make([]Memory, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapMemoryFields(r.ID, r.Category, r.Content, r.Source, r.Status, r.Verified, r.Confidence, r.SourceMessageID, r.SupersededBy, r.CreatedAt, r.UpdatedAt))
	}
	return out, nil
}

func (s *PostgresStore) ListFallbackVerifiedActiveMemories(ctx context.Context, limit int32) ([]Memory, error) {
	rows, err := s.queries.ListFallbackVerifiedActiveMemories(ctx, limit)
	if err != nil {
		return nil, mapPGError(err)
	}
	out := make([]Memory, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapMemoryFields(r.ID, r.Category, r.Content, r.Source, r.Status, r.Verified, r.Confidence, r.SourceMessageID, r.SupersededBy, r.CreatedAt, r.UpdatedAt))
	}
	return out, nil
}

func (s *PostgresStore) ExistsDuplicateActiveOrPendingMemory(ctx context.Context, content string) (bool, error) {
	exists, err := s.queries.ExistsDuplicateActiveOrPendingMemory(ctx, content)
	return exists, mapPGError(err)
}

func (s *PostgresStore) CreateMemory(ctx context.Context, in CreateMemoryInput) (Memory, error) {
	sourceMsgID, err := toOptionalUUID(in.SourceMessageID)
	if err != nil {
		return Memory{}, err
	}
	r, err := s.queries.CreateMemory(ctx, sqlc.CreateMemoryParams{
		Category:        in.Category,
		Content:         in.Content,
		Source:          in.Source,
		Status:          in.Status,
		Verified:        in.Verified,
		Confidence:      pgtype.Float8{Float64: in.Confidence, Valid: true},
		SourceMessageID: sourceMsgID,
	})
	if err != nil {
		return Memory{}, mapPGError(err)
	}
	return mapMemoryFields(r.ID, r.Category, r.Content, r.Source, r.Status, r.Verified, r.Confidence, r.SourceMessageID, r.SupersededBy, r.CreatedAt, r.UpdatedAt), nil
}

func (s *PostgresStore) UpdateMemory(ctx context.Context, in UpdateMemoryInput) (Memory, error) {
	uid, err := ParseUUID(in.ID)
	if err != nil {
		return Memory{}, ErrNotFound
	}
	r, err := s.queries.UpdateMemory(ctx, sqlc.UpdateMemoryParams{
		ID:        uid,
		Category:  in.Category,
		Content:   in.Content,
		UpdatedAt: toTimestamptz(in.Now),
	})
	if err != nil {
		return Memory{}, mapPGError(err)
	}
	return mapMemoryFields(r.ID, r.Category, r.Content, r.Source, r.Status, r.Verified, r.Confidence, r.SourceMessageID, r.SupersededBy, r.CreatedAt, r.UpdatedAt), nil
}

func (s *PostgresStore) SupersedeMemory(ctx context.Context, in SupersedeMemoryInput) (Memory, Memory, error) {
	oldUID, err := ParseUUID(in.OldID)
	if err != nil {
		return Memory{}, Memory{}, ErrNotFound
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Memory{}, Memory{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)
	existing, err := qtx.GetMemoryByID(ctx, oldUID)
	if err != nil {
		return Memory{}, Memory{}, mapPGError(err)
	}
	if existing.Status == "superseded" {
		return Memory{}, Memory{}, ErrConflict
	}

	newRow, err := qtx.CreateMemory(ctx, sqlc.CreateMemoryParams{
		Category:        in.Category,
		Content:         in.Content,
		Source:          in.Source,
		Status:          "active",
		Verified:        in.Verified,
		Confidence:      pgtype.Float8{Float64: in.Confidence, Valid: true},
		SourceMessageID: existing.SourceMessageID,
	})
	if err != nil {
		return Memory{}, Memory{}, mapPGError(err)
	}

	oldRow, err := qtx.MarkMemorySuperseded(ctx, sqlc.MarkMemorySupersededParams{
		ID:           oldUID,
		SupersededBy: newRow.ID,
		UpdatedAt:    toTimestamptz(in.Now),
	})
	if err != nil {
		return Memory{}, Memory{}, mapPGError(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Memory{}, Memory{}, mapPGError(err)
	}

	created := mapMemoryFields(newRow.ID, newRow.Category, newRow.Content, newRow.Source, newRow.Status, newRow.Verified, newRow.Confidence, newRow.SourceMessageID, newRow.SupersededBy, newRow.CreatedAt, newRow.UpdatedAt)
	superseded := mapMemoryFields(oldRow.ID, oldRow.Category, oldRow.Content, oldRow.Source, oldRow.Status, oldRow.Verified, oldRow.Confidence, oldRow.SourceMessageID, oldRow.SupersededBy, oldRow.CreatedAt, oldRow.UpdatedAt)
	return created, superseded, nil
}

func (s *PostgresStore) ApproveMemory(ctx context.Context, in ApproveMemoryInput) (Memory, error) {
	uid, err := ParseUUID(in.ID)
	if err != nil {
		return Memory{}, ErrNotFound
	}
	r, err := s.queries.ApproveMemory(ctx, sqlc.ApproveMemoryParams{
		ID:        uid,
		Category:  in.Category,
		Content:   in.Content,
		UpdatedAt: toTimestamptz(in.Now),
	})
	if err != nil {
		return Memory{}, mapPGError(err)
	}
	return mapMemoryFields(r.ID, r.Category, r.Content, r.Source, r.Status, r.Verified, r.Confidence, r.SourceMessageID, r.SupersededBy, r.CreatedAt, r.UpdatedAt), nil
}

func (s *PostgresStore) DeleteMemory(ctx context.Context, id string) error {
	uid, err := ParseUUID(id)
	if err != nil {
		return ErrNotFound
	}
	n, err := s.queries.DeleteMemory(ctx, uid)
	if err != nil {
		return mapPGError(err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) DeletePendingMemory(ctx context.Context, id string) error {
	uid, err := ParseUUID(id)
	if err != nil {
		return ErrNotFound
	}
	n, err := s.queries.DeletePendingMemory(ctx, uid)
	if err != nil {
		return mapPGError(err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) ListPersonalityVersions(ctx context.Context) ([]PersonalityVersion, error) {
	rows, err := s.queries.ListPersonalityVersions(ctx)
	if err != nil {
		return nil, mapPGError(err)
	}
	out := make([]PersonalityVersion, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapPersonalityVersion(r))
	}
	return out, nil
}

func (s *PostgresStore) GetPersonalityVersionByID(ctx context.Context, id string) (PersonalityVersion, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return PersonalityVersion{}, ErrNotFound
	}
	row, err := s.queries.GetPersonalityVersionByID(ctx, uid)
	if err != nil {
		return PersonalityVersion{}, mapPGError(err)
	}
	return mapPersonalityVersion(row), nil
}

func (s *PostgresStore) GetActivePersonalityVersion(ctx context.Context) (PersonalityVersion, error) {
	row, err := s.queries.GetActivePersonalityVersion(ctx)
	if err != nil {
		return PersonalityVersion{}, mapPGError(err)
	}
	return mapPersonalityVersion(row), nil
}

func (s *PostgresStore) CreatePersonalityVersion(ctx context.Context, in CreatePersonalityVersionInput) (PersonalityVersion, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return PersonalityVersion{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)
	if in.IsActive {
		if err := qtx.ClearActivePersonalityVersions(ctx); err != nil {
			return PersonalityVersion{}, mapPGError(err)
		}
	}

	fewShot := in.FewShotExamplesJSON
	if len(fewShot) == 0 {
		fewShot = []byte("[]")
	}
	exprs := in.ExpressionsJSON
	if len(exprs) == 0 {
		exprs = []byte("[]")
	}
	adaptiveModes := in.AdaptiveModesJSON
	if len(adaptiveModes) == 0 {
		adaptiveModes = []byte("[]")
	}

	row, err := qtx.CreatePersonalityVersion(ctx, sqlc.CreatePersonalityVersionParams{
		VersionLabel:         in.VersionLabel,
		Source:               in.Source,
		CoreIdentityMarkdown: in.CoreIdentityMarkdown,
		ContentMarkdown:      in.ContentMarkdown,
		FewShotExamplesJson:  fewShot,
		ExpressionsJson:      exprs,
		AdaptiveModesJson:    adaptiveModes,
		ContentSha256:        in.ContentSHA256,
		Notes:                in.Notes,
		IsActive:             in.IsActive,
	})
	if err != nil {
		return PersonalityVersion{}, mapPGError(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return PersonalityVersion{}, mapPGError(err)
	}
	return mapPersonalityVersion(row), nil
}

func (s *PostgresStore) ActivatePersonalityVersion(ctx context.Context, id string) (PersonalityVersion, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return PersonalityVersion{}, ErrNotFound
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return PersonalityVersion{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)
	if _, err := qtx.GetPersonalityVersionByID(ctx, uid); err != nil {
		return PersonalityVersion{}, mapPGError(err)
	}
	if err := qtx.ClearActivePersonalityVersions(ctx); err != nil {
		return PersonalityVersion{}, mapPGError(err)
	}
	row, err := qtx.ActivatePersonalityVersion(ctx, uid)
	if err != nil {
		return PersonalityVersion{}, mapPGError(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return PersonalityVersion{}, mapPGError(err)
	}
	return mapPersonalityVersion(row), nil
}

func (s *PostgresStore) GetOverviewMetrics(ctx context.Context) (OverviewMetrics, error) {
	activeConvs, err := s.queries.CountActiveConversations(ctx)
	if err != nil {
		return OverviewMetrics{}, mapPGError(err)
	}
	pendingMems, err := s.queries.CountPendingMemories(ctx)
	if err != nil {
		return OverviewMetrics{}, mapPGError(err)
	}
	activeMems, err := s.queries.CountActiveMemories(ctx)
	if err != nil {
		return OverviewMetrics{}, mapPGError(err)
	}
	enabledProviders, err := s.queries.CountEnabledAIProviders(ctx)
	if err != nil {
		return OverviewMetrics{}, mapPGError(err)
	}
	totalMessages, err := s.queries.CountTotalMessages(ctx)
	if err != nil {
		return OverviewMetrics{}, mapPGError(err)
	}
	totalTokens, err := s.queries.SumTotalMessageTokens(ctx)
	if err != nil {
		return OverviewMetrics{}, mapPGError(err)
	}
	activeAgents, err := s.queries.CountActiveAgents(ctx)
	if err != nil {
		return OverviewMetrics{}, mapPGError(err)
	}
	queuedTasks, err := s.queries.CountQueuedOrRunningTasks(ctx)
	if err != nil {
		return OverviewMetrics{}, mapPGError(err)
	}
	pendingApprovals, err := s.queries.CountPendingApprovals(ctx)
	if err != nil {
		return OverviewMetrics{}, mapPGError(err)
	}
	pendingEvolutions, err := s.queries.CountPendingEvolutions(ctx)
	if err != nil {
		return OverviewMetrics{}, mapPGError(err)
	}

	return OverviewMetrics{
		ActiveConversations:  activeConvs,
		PendingMemories:      pendingMems,
		ActiveMemories:       activeMems,
		EnabledProviders:     enabledProviders,
		TotalMessages:        totalMessages,
		TotalTokensUsed:      totalTokens,
		ActiveAgents:         activeAgents,
		QueuedOrRunningTasks: queuedTasks,
		PendingApprovals:     pendingApprovals,
		PendingEvolutions:    pendingEvolutions,
	}, nil
}

func mapMemoryFields(
	id pgtype.UUID,
	category, content, source, status string,
	verified bool,
	confidence pgtype.Float8,
	sourceMessageID, supersededBy pgtype.UUID,
	createdAt, updatedAt pgtype.Timestamptz,
) Memory {
	var srcMsg *string
	if sourceMessageID.Valid {
		s := FormatUUID(sourceMessageID)
		srcMsg = &s
	}
	var supBy *string
	if supersededBy.Valid {
		s := FormatUUID(supersededBy)
		supBy = &s
	}
	conf := 1.0
	if confidence.Valid {
		conf = confidence.Float64
	}
	return Memory{
		ID:              FormatUUID(id),
		Category:        category,
		Content:         content,
		Source:          source,
		Status:          status,
		Verified:        verified,
		Confidence:      conf,
		SourceMessageID: srcMsg,
		SupersededBy:    supBy,
		CreatedAt:       createdAt.Time.UTC(),
		UpdatedAt:       updatedAt.Time.UTC(),
	}
}

func toTimestamptz(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

func toOptionalTimestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{Valid: false}
	}
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

func toOptionalUUID(raw *string) (pgtype.UUID, error) {
	if raw == nil || *raw == "" {
		return pgtype.UUID{Valid: false}, nil
	}
	return ParseUUID(*raw)
}

func toOptionalText(raw *string) pgtype.Text {
	if raw == nil || *raw == "" {
		return pgtype.Text{Valid: false}
	}
	return pgtype.Text{String: *raw, Valid: true}
}

func mapAuthSession(r sqlc.OwnerAuthSession) AuthSession {
	var revoked *time.Time
	if r.RevokedAt.Valid {
		t := r.RevokedAt.Time.UTC()
		revoked = &t
	}
	return AuthSession{
		ID:        FormatUUID(r.ID),
		TokenHash: r.TokenHash,
		ExpiresAt: r.ExpiresAt.Time.UTC(),
		RevokedAt: revoked,
		UserAgent: r.UserAgent,
		CreatedAt: r.CreatedAt.Time.UTC(),
	}
}

func mapAuthAttempt(r sqlc.OwnerAuthAttempt) AuthAttempt {
	var locked *time.Time
	if r.LockedUntil.Valid {
		t := r.LockedUntil.Time.UTC()
		locked = &t
	}
	return AuthAttempt{
		ID:          FormatUUID(r.ID),
		ClientKey:   r.ClientKey,
		FailedCount: int(r.FailedCount),
		LockedUntil: locked,
		UpdatedAt:   r.UpdatedAt.Time.UTC(),
	}
}

func mapAIProvider(r sqlc.AiProvider) AIProvider {
	return AIProvider{
		ID:              FormatUUID(r.ID),
		Name:            r.Name,
		AdapterType:     r.AdapterType,
		BaseURL:         r.BaseUrl,
		APIKeyEncrypted: append([]byte(nil), r.ApiKeyEncrypted...),
		APIKeyLast4:     r.ApiKeyLast4,
		DefaultModel:    r.DefaultModel,
		IsEnabled:       r.IsEnabled,
		IsDefault:       r.IsDefault,
		CreatedAt:       r.CreatedAt.Time.UTC(),
		UpdatedAt:       r.UpdatedAt.Time.UTC(),
	}
}

func mapAuditLog(r sqlc.AuditLog) AuditLog {
	return AuditLog{
		ID:           FormatUUID(r.ID),
		EventType:    r.EventType,
		Actor:        r.Actor,
		TargetType:   r.TargetType,
		TargetID:     r.TargetID,
		Status:       r.Status,
		MetadataJSON: append([]byte(nil), r.MetadataJson...),
		CreatedAt:    r.CreatedAt.Time.UTC(),
	}
}

func mapConversation(r sqlc.Conversation) Conversation {
	var provID *string
	if r.OverrideProviderID.Valid {
		s := FormatUUID(r.OverrideProviderID)
		provID = &s
	}
	var model *string
	if r.OverrideModel.Valid {
		s := r.OverrideModel.String
		model = &s
	}
	var archived *time.Time
	if r.ArchivedAt.Valid {
		t := r.ArchivedAt.Time.UTC()
		archived = &t
	}
	return Conversation{
		ID:                 FormatUUID(r.ID),
		Title:              r.Title,
		OverrideProviderID: provID,
		OverrideModel:      model,
		ArchivedAt:         archived,
		CreatedAt:          r.CreatedAt.Time.UTC(),
		UpdatedAt:          r.UpdatedAt.Time.UTC(),
	}
}

func mapMessageFields(
	id, conversationID pgtype.UUID,
	role, content string,
	providerID pgtype.UUID,
	modelUsed pgtype.Text,
	usageJSON []byte,
	latencyMS pgtype.Int4,
	expression pgtype.Text,
	createdAt pgtype.Timestamptz,
) Message {
	var provID *string
	if providerID.Valid {
		s := FormatUUID(providerID)
		provID = &s
	}
	var model *string
	if modelUsed.Valid {
		s := modelUsed.String
		model = &s
	}
	var latency *int32
	if latencyMS.Valid {
		v := latencyMS.Int32
		latency = &v
	}
	var expr *string
	if expression.Valid {
		s := expression.String
		expr = &s
	}
	return Message{
		ID:             FormatUUID(id),
		ConversationID: FormatUUID(conversationID),
		Role:           role,
		Content:        content,
		ProviderID:     provID,
		ModelUsed:      model,
		UsageJSON:      append([]byte(nil), usageJSON...),
		LatencyMS:      latency,
		Expression:     expr,
		CreatedAt:      createdAt.Time.UTC(),
	}
}

func mapPersonalityVersion(r sqlc.PersonalityVersion) PersonalityVersion {
	return PersonalityVersion{
		ID:                   FormatUUID(r.ID),
		VersionLabel:         r.VersionLabel,
		Source:               r.Source,
		CoreIdentityMarkdown: r.CoreIdentityMarkdown,
		ContentMarkdown:      r.ContentMarkdown,
		FewShotExamplesJSON:  append([]byte(nil), r.FewShotExamplesJson...),
		ExpressionsJSON:      append([]byte(nil), r.ExpressionsJson...),
		AdaptiveModesJSON:    append([]byte(nil), r.AdaptiveModesJson...),
		ContentSHA256:        r.ContentSha256,
		Notes:                r.Notes,
		IsActive:             r.IsActive,
		CreatedAt:            r.CreatedAt.Time.UTC(),
	}
}

func mapPGError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolationCode {
		return ErrConflict
	}
	return err
}
