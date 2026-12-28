package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"fala/core/internal/db/sqlc"
)

const (
	DefaultRelationshipContextID = "owner_default"
	DefaultInitiativePolicyID    = "default"
)

// EnsureWave2ADefaults idempotently seeds non-sensitive baseline rows when missing:
// - platform_channels (web_dashboard active, telegram/whatsapp/discord/smart_home not_connected)
// - initiative_policies ('default' Balanced policy)
// - relationship_contexts ('owner_default')
func (s *PostgresStore) EnsureWave2ADefaults(ctx context.Context, now time.Time) error {
	ts := toTimestamptz(now)

	defaultChannels := []sqlc.InsertPlatformChannelIfMissingParams{
		{
			Platform:              "web_dashboard",
			DisplayName:           "Web Dashboard (Nginx + Nuxt 3)",
			Status:                "active",
			OwnerIdentityMapped:   true,
			SafetyConfirmRequired: false,
			RateLimitRpm:          120,
			ConfigJson:            []byte(`{"mode":"primary_local","executor_wave":"wave1_live"}`),
			UpdatedAt:             ts,
		},
		{
			Platform:              "telegram",
			DisplayName:           "Telegram Bot Adapter",
			Status:                "not_connected",
			OwnerIdentityMapped:   false,
			SafetyConfirmRequired: true,
			RateLimitRpm:          30,
			ConfigJson:            []byte(`{"executor_wave":"wave3_gated","inbound_mode":"webhook_or_polling_pending"}`),
			UpdatedAt:             ts,
		},
		{
			Platform:              "whatsapp",
			DisplayName:           "WhatsApp Gateway",
			Status:                "not_connected",
			OwnerIdentityMapped:   false,
			SafetyConfirmRequired: true,
			RateLimitRpm:          20,
			ConfigJson:            []byte(`{"executor_wave":"wave3_gated","inbound_mode":"gateway_pending"}`),
			UpdatedAt:             ts,
		},
		{
			Platform:              "discord",
			DisplayName:           "Discord Companion Bot",
			Status:                "not_connected",
			OwnerIdentityMapped:   false,
			SafetyConfirmRequired: true,
			RateLimitRpm:          30,
			ConfigJson:            []byte(`{"executor_wave":"wave3_gated","inbound_mode":"bot_daemon_pending"}`),
			UpdatedAt:             ts,
		},
		{
			Platform:              "smart_home",
			DisplayName:           "Smart Home (Home Assistant)",
			Status:                "not_connected",
			OwnerIdentityMapped:   false,
			SafetyConfirmRequired: true,
			RateLimitRpm:          15,
			ConfigJson:            []byte(`{"executor_wave":"wave3_gated","actuation_policy":"confirm_required"}`),
			UpdatedAt:             ts,
		},
	}

	for _, ch := range defaultChannels {
		if err := s.queries.InsertPlatformChannelIfMissing(ctx, ch); err != nil {
			return mapPGError(err)
		}
	}

	if _, err := s.queries.GetInitiativePolicy(ctx, DefaultInitiativePolicyID); err != nil {
		if !errors.Is(mapPGError(err), ErrNotFound) {
			return mapPGError(err)
		}
		_, err = s.queries.UpsertInitiativePolicy(ctx, sqlc.UpsertInitiativePolicyParams{
			ID:                 DefaultInitiativePolicyID,
			ProactiveEnabled:   true,
			Level:              "balanced",
			OwnerAvailability:  "available",
			QuietHoursEnabled:  true,
			QuietHoursStart:    "22:00",
			QuietHoursEnd:      "07:00",
			Timezone:           "Asia/Jakarta",
			MinIntervalMinutes: 60,
			MaxPerDay:          6,
			MuteUntil:          pgtype.Timestamptz{Valid: false},
			UpdatedAt:          ts,
		})
		if err != nil {
			return mapPGError(err)
		}
	}

	if _, err := s.queries.GetRelationshipContext(ctx, DefaultRelationshipContextID); err != nil {
		if !errors.Is(mapPGError(err), ErrNotFound) {
			return mapPGError(err)
		}
		_, err = s.queries.UpsertRelationshipContext(ctx, sqlc.UpsertRelationshipContextParams{
			ID:                           DefaultRelationshipContextID,
			FamiliarityLevel:             "close",
			CommunicationPreferencesJson: []byte(`{"tone":"natural_warm","language":"Indonesian / English","style":"concise_when_busy_playful_when_relaxed"}`),
			BoundariesJson:               []byte(`["Hormati waktu fokus dan quiet hours Owner","Jangan memaksakan interaksi saat Do Not Disturb","Selalu jujur jika ada informasi yang belum diverifikasi"]`),
			ConversationalHabitsJson:     []byte(`["Menyapa santai tapi tetap atentif","Menyeimbangkan rasa ingin tahu dengan solusi praktis"]`),
			SharedExperiencesJson:        []byte(`[]`),
			InteractionPatternsJson:      []byte(`{"companion_stance":"friend_first_assistant_second"}`),
			UpdatedAt:                    ts,
		})
		if err != nil {
			return mapPGError(err)
		}
	}

	return nil
}

// Relationship Context (Layer 4)
func (s *PostgresStore) GetRelationshipContext(ctx context.Context, id string) (RelationshipContext, error) {
	row, err := s.queries.GetRelationshipContext(ctx, id)
	if err != nil {
		return RelationshipContext{}, mapPGError(err)
	}
	return mapRelationshipContext(row), nil
}

func (s *PostgresStore) UpsertRelationshipContext(ctx context.Context, in RelationshipContext) (RelationshipContext, error) {
	row, err := s.queries.UpsertRelationshipContext(ctx, sqlc.UpsertRelationshipContextParams{
		ID:                           in.ID,
		FamiliarityLevel:             in.FamiliarityLevel,
		CommunicationPreferencesJson: defaultJSONObject(in.CommunicationPreferencesJSON),
		BoundariesJson:               defaultJSONArray(in.BoundariesJSON),
		ConversationalHabitsJson:     defaultJSONArray(in.ConversationalHabitsJSON),
		SharedExperiencesJson:        defaultJSONArray(in.SharedExperiencesJSON),
		InteractionPatternsJson:      defaultJSONObject(in.InteractionPatternsJSON),
		UpdatedAt:                    toTimestamptz(in.UpdatedAt),
	})
	if err != nil {
		return RelationshipContext{}, mapPGError(err)
	}
	return mapRelationshipContext(row), nil
}

// Personality Evolution Proposals (Layer 6 - Option B)
func (s *PostgresStore) ListEvolutionProposals(ctx context.Context, statusFilter string, limit, offset int32) ([]EvolutionProposal, error) {
	rows, err := s.queries.ListEvolutionProposals(ctx, sqlc.ListEvolutionProposalsParams{
		StatusFilter: statusFilter,
		PageLimit:    limit,
		PageOffset:   offset,
	})
	if err != nil {
		return nil, mapPGError(err)
	}
	out := make([]EvolutionProposal, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapEvolutionProposal(r))
	}
	return out, nil
}

func (s *PostgresStore) GetEvolutionProposalByID(ctx context.Context, id string) (EvolutionProposal, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return EvolutionProposal{}, ErrNotFound
	}
	row, err := s.queries.GetEvolutionProposalByID(ctx, uid)
	if err != nil {
		return EvolutionProposal{}, mapPGError(err)
	}
	return mapEvolutionProposal(row), nil
}

func (s *PostgresStore) CreateEvolutionProposal(ctx context.Context, in CreateEvolutionProposalInput) (EvolutionProposal, error) {
	srcMsgID, err := toOptionalUUID(in.SourceMessageID)
	if err != nil {
		return EvolutionProposal{}, ErrNotFound
	}
	row, err := s.queries.CreateEvolutionProposal(ctx, sqlc.CreateEvolutionProposalParams{
		TargetLayer:     in.TargetLayer,
		ProposedChange:  in.ProposedChange,
		Rationale:       in.Rationale,
		Source:          in.Source,
		SourceMessageID: srcMsgID,
	})
	if err != nil {
		return EvolutionProposal{}, mapPGError(err)
	}
	return mapEvolutionProposal(row), nil
}

func (s *PostgresStore) DecideEvolutionProposal(ctx context.Context, id, status string, reviewedAt time.Time) (EvolutionProposal, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return EvolutionProposal{}, ErrNotFound
	}
	row, err := s.queries.DecideEvolutionProposal(ctx, sqlc.DecideEvolutionProposalParams{
		ID:         uid,
		Status:     status,
		ReviewedAt: toTimestamptz(reviewedAt),
	})
	if err != nil {
		return EvolutionProposal{}, mapPGError(err)
	}
	return mapEvolutionProposal(row), nil
}

// Activity Contexts (§6.2)
func (s *PostgresStore) ListActivityContexts(ctx context.Context, statusFilter string, limit, offset int32) ([]ActivityContext, error) {
	rows, err := s.queries.ListActivityContexts(ctx, sqlc.ListActivityContextsParams{
		StatusFilter: statusFilter,
		PageLimit:    limit,
		PageOffset:   offset,
	})
	if err != nil {
		return nil, mapPGError(err)
	}
	out := make([]ActivityContext, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapActivityContext(r))
	}
	return out, nil
}

func (s *PostgresStore) GetActiveActivityContext(ctx context.Context) (ActivityContext, error) {
	row, err := s.queries.GetActiveActivityContext(ctx)
	if err != nil {
		return ActivityContext{}, mapPGError(err)
	}
	return mapActivityContext(row), nil
}

func (s *PostgresStore) GetActivityContextByID(ctx context.Context, id string) (ActivityContext, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return ActivityContext{}, ErrNotFound
	}
	row, err := s.queries.GetActivityContextByID(ctx, uid)
	if err != nil {
		return ActivityContext{}, mapPGError(err)
	}
	return mapActivityContext(row), nil
}

func (s *PostgresStore) CreateActivityContext(ctx context.Context, in CreateActivityContextInput) (ActivityContext, error) {
	convID, err := toOptionalUUID(in.ConversationID)
	if err != nil {
		return ActivityContext{}, ErrNotFound
	}
	row, err := s.queries.CreateActivityContext(ctx, sqlc.CreateActivityContextParams{
		ActivityType:   in.ActivityType,
		Title:          in.Title,
		Status:         in.Status,
		ConversationID: convID,
		Notes:          in.Notes,
		MilestonesJson: defaultJSONArray(in.MilestonesJSON),
		StartedAt:      toTimestamptz(in.StartedAt),
		EndedAt:        toOptionalTimestamptz(in.EndedAt),
		UpdatedAt:      toTimestamptz(in.Now),
	})
	if err != nil {
		return ActivityContext{}, mapPGError(err)
	}
	return mapActivityContext(row), nil
}

func (s *PostgresStore) UpdateActivityContext(ctx context.Context, in UpdateActivityContextInput) (ActivityContext, error) {
	uid, err := ParseUUID(in.ID)
	if err != nil {
		return ActivityContext{}, ErrNotFound
	}
	convID, err := toOptionalUUID(in.ConversationID)
	if err != nil {
		return ActivityContext{}, ErrNotFound
	}
	row, err := s.queries.UpdateActivityContext(ctx, sqlc.UpdateActivityContextParams{
		ID:             uid,
		ActivityType:   in.ActivityType,
		Title:          in.Title,
		Status:         in.Status,
		ConversationID: convID,
		Notes:          in.Notes,
		MilestonesJson: defaultJSONArray(in.MilestonesJSON),
		EndedAt:        toOptionalTimestamptz(in.EndedAt),
		UpdatedAt:      toTimestamptz(in.Now),
	})
	if err != nil {
		return ActivityContext{}, mapPGError(err)
	}
	return mapActivityContext(row), nil
}

func (s *PostgresStore) DeleteActivityContext(ctx context.Context, id string) error {
	uid, err := ParseUUID(id)
	if err != nil {
		return ErrNotFound
	}
	n, err := s.queries.DeleteActivityContext(ctx, uid)
	if err != nil {
		return mapPGError(err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Context Events (§8.2)
func (s *PostgresStore) ListContextEvents(ctx context.Context, sourceFilter, reliabilityFilter string, limit, offset int32) ([]ContextEvent, error) {
	rows, err := s.queries.ListContextEvents(ctx, sqlc.ListContextEventsParams{
		SourceFilter:      sourceFilter,
		ReliabilityFilter: reliabilityFilter,
		PageLimit:         limit,
		PageOffset:        offset,
	})
	if err != nil {
		return nil, mapPGError(err)
	}
	out := make([]ContextEvent, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapContextEvent(r))
	}
	return out, nil
}

func (s *PostgresStore) GetContextEventByID(ctx context.Context, id string) (ContextEvent, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return ContextEvent{}, ErrNotFound
	}
	row, err := s.queries.GetContextEventByID(ctx, uid)
	if err != nil {
		return ContextEvent{}, mapPGError(err)
	}
	return mapContextEvent(row), nil
}

func (s *PostgresStore) CreateContextEvent(ctx context.Context, in CreateContextEventInput) (ContextEvent, error) {
	row, err := s.queries.CreateContextEvent(ctx, sqlc.CreateContextEventParams{
		Source:          in.Source,
		EventType:       in.EventType,
		Subject:         in.Subject,
		Reliability:     in.Reliability,
		PermissionScope: in.PermissionScope,
		DataJson:        defaultJSONObject(in.DataJSON),
	})
	if err != nil {
		return ContextEvent{}, mapPGError(err)
	}
	return mapContextEvent(row), nil
}

// Initiative Policy & Events (§7)
func (s *PostgresStore) GetInitiativePolicy(ctx context.Context, id string) (InitiativePolicy, error) {
	row, err := s.queries.GetInitiativePolicy(ctx, id)
	if err != nil {
		return InitiativePolicy{}, mapPGError(err)
	}
	return mapInitiativePolicy(row), nil
}

func (s *PostgresStore) UpsertInitiativePolicy(ctx context.Context, in InitiativePolicy) (InitiativePolicy, error) {
	row, err := s.queries.UpsertInitiativePolicy(ctx, sqlc.UpsertInitiativePolicyParams{
		ID:                 in.ID,
		ProactiveEnabled:   in.ProactiveEnabled,
		Level:              in.Level,
		OwnerAvailability:  in.OwnerAvailability,
		QuietHoursEnabled:  in.QuietHoursEnabled,
		QuietHoursStart:    in.QuietHoursStart,
		QuietHoursEnd:      in.QuietHoursEnd,
		Timezone:           in.Timezone,
		MinIntervalMinutes: in.MinIntervalMinutes,
		MaxPerDay:          in.MaxPerDay,
		MuteUntil:          toOptionalTimestamptz(in.MuteUntil),
		UpdatedAt:          toTimestamptz(in.UpdatedAt),
	})
	if err != nil {
		return InitiativePolicy{}, mapPGError(err)
	}
	return mapInitiativePolicy(row), nil
}

func (s *PostgresStore) ListInitiativeEvents(ctx context.Context, limit, offset int32) ([]InitiativeEvent, error) {
	rows, err := s.queries.ListInitiativeEvents(ctx, sqlc.ListInitiativeEventsParams{
		PageLimit:  limit,
		PageOffset: offset,
	})
	if err != nil {
		return nil, mapPGError(err)
	}
	out := make([]InitiativeEvent, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapInitiativeEvent(r))
	}
	return out, nil
}

func (s *PostgresStore) ListDeliveredInitiativeEventsSince(ctx context.Context, since time.Time) ([]InitiativeEvent, error) {
	rows, err := s.queries.ListDeliveredInitiativeEventsSince(ctx, toTimestamptz(since))
	if err != nil {
		return nil, mapPGError(err)
	}
	out := make([]InitiativeEvent, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapInitiativeEvent(r))
	}
	return out, nil
}

func (s *PostgresStore) ExistsRecentInitiativeDedupKey(ctx context.Context, dedupKey string, since time.Time) (bool, error) {
	exists, err := s.queries.ExistsRecentInitiativeDedupKey(ctx, sqlc.ExistsRecentInitiativeDedupKeyParams{
		DedupKey:  dedupKey,
		CreatedAt: toTimestamptz(since),
	})
	if err != nil {
		return false, mapPGError(err)
	}
	return exists, nil
}

func (s *PostgresStore) CreateInitiativeEvent(ctx context.Context, in CreateInitiativeEventInput) (InitiativeEvent, error) {
	srcCtxID, err := toOptionalUUID(in.SourceContextID)
	if err != nil {
		return InitiativeEvent{}, ErrNotFound
	}
	row, err := s.queries.CreateInitiativeEvent(ctx, sqlc.CreateInitiativeEventParams{
		SourceContextID:  srcCtxID,
		Priority:         in.Priority,
		Decision:         in.Decision,
		Reason:           in.Reason,
		DedupKey:         in.DedupKey,
		CandidateMessage: in.CandidateMessage,
		CreatedAt:        toTimestamptz(in.CreatedAt),
	})
	if err != nil {
		return InitiativeEvent{}, mapPGError(err)
	}
	return mapInitiativeEvent(row), nil
}

// Control Plane: Agents
func (s *PostgresStore) ListAgents(ctx context.Context) ([]Agent, error) {
	rows, err := s.queries.ListAgents(ctx)
	if err != nil {
		return nil, mapPGError(err)
	}
	out := make([]Agent, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapAgent(r))
	}
	return out, nil
}

func (s *PostgresStore) GetAgentByID(ctx context.Context, id string) (Agent, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return Agent{}, ErrNotFound
	}
	row, err := s.queries.GetAgentByID(ctx, uid)
	if err != nil {
		return Agent{}, mapPGError(err)
	}
	return mapAgent(row), nil
}

func (s *PostgresStore) CreateAgent(ctx context.Context, in CreateAgentInput) (Agent, error) {
	parentID, err := toOptionalUUID(in.ParentAgentID)
	if err != nil {
		return Agent{}, ErrNotFound
	}
	row, err := s.queries.CreateAgent(ctx, sqlc.CreateAgentParams{
		Slug:              in.Slug,
		Name:              in.Name,
		Kind:              in.Kind,
		ParentAgentID:     parentID,
		Purpose:           in.Purpose,
		Status:            in.Status,
		AllowedScopesJson: defaultJSONArray(in.AllowedScopesJSON),
		TokenQuota:        in.TokenQuota,
		TokensUsed:        in.TokensUsed,
		TimeQuotaSeconds:  in.TimeQuotaSeconds,
		UpdatedAt:         toTimestamptz(in.Now),
	})
	if err != nil {
		return Agent{}, mapPGError(err)
	}
	return mapAgent(row), nil
}

func (s *PostgresStore) UpdateAgent(ctx context.Context, in UpdateAgentInput) (Agent, error) {
	uid, err := ParseUUID(in.ID)
	if err != nil {
		return Agent{}, ErrNotFound
	}
	row, err := s.queries.UpdateAgent(ctx, sqlc.UpdateAgentParams{
		ID:                uid,
		Name:              in.Name,
		Purpose:           in.Purpose,
		AllowedScopesJson: defaultJSONArray(in.AllowedScopesJSON),
		TokenQuota:        in.TokenQuota,
		TokensUsed:        in.TokensUsed,
		TimeQuotaSeconds:  in.TimeQuotaSeconds,
		UpdatedAt:         toTimestamptz(in.Now),
	})
	if err != nil {
		return Agent{}, mapPGError(err)
	}
	return mapAgent(row), nil
}

func (s *PostgresStore) UpdateAgentStatus(ctx context.Context, id, status string, now time.Time) (Agent, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return Agent{}, ErrNotFound
	}
	row, err := s.queries.UpdateAgentStatus(ctx, sqlc.UpdateAgentStatusParams{
		ID:        uid,
		Status:    status,
		UpdatedAt: toTimestamptz(now),
	})
	if err != nil {
		return Agent{}, mapPGError(err)
	}
	return mapAgent(row), nil
}

func (s *PostgresStore) PauseRunningAgents(ctx context.Context, now time.Time) (int64, error) {
	n, err := s.queries.PauseRunningAgents(ctx, toTimestamptz(now))
	if err != nil {
		return 0, mapPGError(err)
	}
	return n, nil
}

func (s *PostgresStore) DeleteAgent(ctx context.Context, id string) error {
	uid, err := ParseUUID(id)
	if err != nil {
		return ErrNotFound
	}
	n, err := s.queries.DeleteAgent(ctx, uid)
	if err != nil {
		return mapPGError(err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Control Plane: Background Tasks
func (s *PostgresStore) ListBackgroundTasks(ctx context.Context, statusFilter string, limit, offset int32) ([]BackgroundTask, error) {
	rows, err := s.queries.ListBackgroundTasks(ctx, sqlc.ListBackgroundTasksParams{
		StatusFilter: statusFilter,
		PageLimit:    limit,
		PageOffset:   offset,
	})
	if err != nil {
		return nil, mapPGError(err)
	}
	out := make([]BackgroundTask, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapBackgroundTask(r))
	}
	return out, nil
}

func (s *PostgresStore) GetBackgroundTaskByID(ctx context.Context, id string) (BackgroundTask, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return BackgroundTask{}, ErrNotFound
	}
	row, err := s.queries.GetBackgroundTaskByID(ctx, uid)
	if err != nil {
		return BackgroundTask{}, mapPGError(err)
	}
	return mapBackgroundTask(row), nil
}

func (s *PostgresStore) CreateBackgroundTask(ctx context.Context, in CreateBackgroundTaskInput) (BackgroundTask, error) {
	ownerAgentID, err := toOptionalUUID(in.OwnerAgentID)
	if err != nil {
		return BackgroundTask{}, ErrNotFound
	}
	row, err := s.queries.CreateBackgroundTask(ctx, sqlc.CreateBackgroundTaskParams{
		Title:          in.Title,
		TaskType:       in.TaskType,
		Status:         in.Status,
		ScheduleCron:   toOptionalText(in.ScheduleCron),
		NextRunAt:      toOptionalTimestamptz(in.NextRunAt),
		RetryCount:     in.RetryCount,
		MaxRetries:     in.MaxRetries,
		IdempotencyKey: toOptionalText(in.IdempotencyKey),
		OwnerAgentID:   ownerAgentID,
		PayloadJson:    defaultJSONObject(in.PayloadJSON),
		ResultJson:     defaultJSONObject(in.ResultJSON),
		UpdatedAt:      toTimestamptz(in.Now),
	})
	if err != nil {
		return BackgroundTask{}, mapPGError(err)
	}
	return mapBackgroundTask(row), nil
}

func (s *PostgresStore) UpdateBackgroundTask(ctx context.Context, in UpdateBackgroundTaskInput) (BackgroundTask, error) {
	uid, err := ParseUUID(in.ID)
	if err != nil {
		return BackgroundTask{}, ErrNotFound
	}
	ownerAgentID, err := toOptionalUUID(in.OwnerAgentID)
	if err != nil {
		return BackgroundTask{}, ErrNotFound
	}
	row, err := s.queries.UpdateBackgroundTask(ctx, sqlc.UpdateBackgroundTaskParams{
		ID:           uid,
		Title:        in.Title,
		TaskType:     in.TaskType,
		Status:       in.Status,
		ScheduleCron: toOptionalText(in.ScheduleCron),
		NextRunAt:    toOptionalTimestamptz(in.NextRunAt),
		RetryCount:   in.RetryCount,
		MaxRetries:   in.MaxRetries,
		OwnerAgentID: ownerAgentID,
		PayloadJson:  defaultJSONObject(in.PayloadJSON),
		ResultJson:   defaultJSONObject(in.ResultJSON),
		UpdatedAt:    toTimestamptz(in.Now),
	})
	if err != nil {
		return BackgroundTask{}, mapPGError(err)
	}
	return mapBackgroundTask(row), nil
}

// Control Plane: Tool Integrations
func (s *PostgresStore) ListToolIntegrations(ctx context.Context, kindFilter string) ([]ToolIntegration, error) {
	rows, err := s.queries.ListToolIntegrations(ctx, kindFilter)
	if err != nil {
		return nil, mapPGError(err)
	}
	out := make([]ToolIntegration, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapToolIntegration(r))
	}
	return out, nil
}

func (s *PostgresStore) GetToolIntegrationByID(ctx context.Context, id string) (ToolIntegration, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return ToolIntegration{}, ErrNotFound
	}
	row, err := s.queries.GetToolIntegrationByID(ctx, uid)
	if err != nil {
		return ToolIntegration{}, mapPGError(err)
	}
	return mapToolIntegration(row), nil
}

func (s *PostgresStore) CreateToolIntegration(ctx context.Context, in CreateToolIntegrationInput) (ToolIntegration, error) {
	row, err := s.queries.CreateToolIntegration(ctx, sqlc.CreateToolIntegrationParams{
		Name:                 in.Name,
		Kind:                 in.Kind,
		VersionPin:           in.VersionPin,
		CompatibilityStatus:  in.CompatibilityStatus,
		RiskClass:            in.RiskClass,
		PermissionScopesJson: defaultJSONArray(in.PermissionScopesJSON),
		IsEnabled:            in.IsEnabled,
		RevokedAt:            toOptionalTimestamptz(in.RevokedAt),
		UpdatedAt:            toTimestamptz(in.Now),
	})
	if err != nil {
		return ToolIntegration{}, mapPGError(err)
	}
	return mapToolIntegration(row), nil
}

func (s *PostgresStore) UpdateToolIntegration(ctx context.Context, in UpdateToolIntegrationInput) (ToolIntegration, error) {
	uid, err := ParseUUID(in.ID)
	if err != nil {
		return ToolIntegration{}, ErrNotFound
	}
	row, err := s.queries.UpdateToolIntegration(ctx, sqlc.UpdateToolIntegrationParams{
		ID:                   uid,
		Name:                 in.Name,
		Kind:                 in.Kind,
		VersionPin:           in.VersionPin,
		CompatibilityStatus:  in.CompatibilityStatus,
		RiskClass:            in.RiskClass,
		PermissionScopesJson: defaultJSONArray(in.PermissionScopesJSON),
		IsEnabled:            in.IsEnabled,
		RevokedAt:            toOptionalTimestamptz(in.RevokedAt),
		UpdatedAt:            toTimestamptz(in.Now),
	})
	if err != nil {
		return ToolIntegration{}, mapPGError(err)
	}
	return mapToolIntegration(row), nil
}

func (s *PostgresStore) RevokeToolIntegration(ctx context.Context, id string, now time.Time) (ToolIntegration, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return ToolIntegration{}, ErrNotFound
	}
	row, err := s.queries.RevokeToolIntegration(ctx, sqlc.RevokeToolIntegrationParams{
		ID:        uid,
		RevokedAt: toTimestamptz(now),
	})
	if err != nil {
		return ToolIntegration{}, mapPGError(err)
	}
	return mapToolIntegration(row), nil
}

// Control Plane: Platform Channels
func (s *PostgresStore) ListPlatformChannels(ctx context.Context) ([]PlatformChannel, error) {
	rows, err := s.queries.ListPlatformChannels(ctx)
	if err != nil {
		return nil, mapPGError(err)
	}
	out := make([]PlatformChannel, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapPlatformChannel(r))
	}
	return out, nil
}

func (s *PostgresStore) GetPlatformChannelByID(ctx context.Context, id string) (PlatformChannel, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return PlatformChannel{}, ErrNotFound
	}
	row, err := s.queries.GetPlatformChannelByID(ctx, uid)
	if err != nil {
		return PlatformChannel{}, mapPGError(err)
	}
	return mapPlatformChannel(row), nil
}

func (s *PostgresStore) UpdatePlatformChannel(ctx context.Context, in UpdatePlatformChannelInput) (PlatformChannel, error) {
	uid, err := ParseUUID(in.ID)
	if err != nil {
		return PlatformChannel{}, ErrNotFound
	}
	row, err := s.queries.UpdatePlatformChannel(ctx, sqlc.UpdatePlatformChannelParams{
		ID:                    uid,
		DisplayName:           in.DisplayName,
		Status:                in.Status,
		OwnerIdentityMapped:   in.OwnerIdentityMapped,
		SafetyConfirmRequired: in.SafetyConfirmRequired,
		RateLimitRpm:          in.RateLimitRPM,
		ConfigJson:            defaultJSONObject(in.ConfigJSON),
		UpdatedAt:             toTimestamptz(in.Now),
	})
	if err != nil {
		return PlatformChannel{}, mapPGError(err)
	}
	return mapPlatformChannel(row), nil
}

// Control Plane: Approval Requests
func (s *PostgresStore) ListApprovalRequests(ctx context.Context, statusFilter string, limit, offset int32) ([]ApprovalRequest, error) {
	rows, err := s.queries.ListApprovalRequests(ctx, sqlc.ListApprovalRequestsParams{
		StatusFilter: statusFilter,
		PageLimit:    limit,
		PageOffset:   offset,
	})
	if err != nil {
		return nil, mapPGError(err)
	}
	out := make([]ApprovalRequest, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapApprovalRequest(r))
	}
	return out, nil
}

func (s *PostgresStore) GetApprovalRequestByID(ctx context.Context, id string) (ApprovalRequest, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return ApprovalRequest{}, ErrNotFound
	}
	row, err := s.queries.GetApprovalRequestByID(ctx, uid)
	if err != nil {
		return ApprovalRequest{}, mapPGError(err)
	}
	return mapApprovalRequest(row), nil
}

func (s *PostgresStore) CreateApprovalRequest(ctx context.Context, in CreateApprovalRequestInput) (ApprovalRequest, error) {
	row, err := s.queries.CreateApprovalRequest(ctx, sqlc.CreateApprovalRequestParams{
		RequesterType: in.RequesterType,
		RequesterName: in.RequesterName,
		ActionSummary: in.ActionSummary,
		Target:        in.Target,
		RiskClass:     in.RiskClass,
		Reason:        in.Reason,
	})
	if err != nil {
		return ApprovalRequest{}, mapPGError(err)
	}
	return mapApprovalRequest(row), nil
}

func (s *PostgresStore) DecideApprovalRequest(ctx context.Context, id, status string, decidedAt time.Time) (ApprovalRequest, error) {
	uid, err := ParseUUID(id)
	if err != nil {
		return ApprovalRequest{}, ErrNotFound
	}
	row, err := s.queries.DecideApprovalRequest(ctx, sqlc.DecideApprovalRequestParams{
		ID:        uid,
		Status:    status,
		DecidedAt: toTimestamptz(decidedAt),
	})
	if err != nil {
		return ApprovalRequest{}, mapPGError(err)
	}
	return mapApprovalRequest(row), nil
}

// Mapping helpers
func defaultJSONObject(raw []byte) []byte {
	if len(raw) == 0 {
		return []byte("{}")
	}
	return raw
}

func defaultJSONArray(raw []byte) []byte {
	if len(raw) == 0 {
		return []byte("[]")
	}
	return raw
}

func mapOptionalUUID(u pgtype.UUID) *string {
	if !u.Valid {
		return nil
	}
	s := FormatUUID(u)
	return &s
}

func mapOptionalTime(ts pgtype.Timestamptz) *time.Time {
	if !ts.Valid {
		return nil
	}
	t := ts.Time.UTC()
	return &t
}

func mapOptionalText(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	s := t.String
	return &s
}

func mapRelationshipContext(r sqlc.RelationshipContext) RelationshipContext {
	return RelationshipContext{
		ID:                           r.ID,
		FamiliarityLevel:             r.FamiliarityLevel,
		CommunicationPreferencesJSON: append([]byte(nil), r.CommunicationPreferencesJson...),
		BoundariesJSON:               append([]byte(nil), r.BoundariesJson...),
		ConversationalHabitsJSON:     append([]byte(nil), r.ConversationalHabitsJson...),
		SharedExperiencesJSON:        append([]byte(nil), r.SharedExperiencesJson...),
		InteractionPatternsJSON:      append([]byte(nil), r.InteractionPatternsJson...),
		UpdatedAt:                    r.UpdatedAt.Time.UTC(),
	}
}

func mapEvolutionProposal(r sqlc.PersonalityEvolutionProposal) EvolutionProposal {
	return EvolutionProposal{
		ID:              FormatUUID(r.ID),
		TargetLayer:     r.TargetLayer,
		ProposedChange:  r.ProposedChange,
		Rationale:       r.Rationale,
		Source:          r.Source,
		SourceMessageID: mapOptionalUUID(r.SourceMessageID),
		Status:          r.Status,
		ReviewedAt:      mapOptionalTime(r.ReviewedAt),
		CreatedAt:       r.CreatedAt.Time.UTC(),
	}
}

func mapActivityContext(r sqlc.ActivityContext) ActivityContext {
	return ActivityContext{
		ID:             FormatUUID(r.ID),
		ActivityType:   r.ActivityType,
		Title:          r.Title,
		Status:         r.Status,
		ConversationID: mapOptionalUUID(r.ConversationID),
		Notes:          r.Notes,
		MilestonesJSON: append([]byte(nil), r.MilestonesJson...),
		StartedAt:      r.StartedAt.Time.UTC(),
		EndedAt:        mapOptionalTime(r.EndedAt),
		UpdatedAt:      r.UpdatedAt.Time.UTC(),
	}
}

func mapContextEvent(r sqlc.ContextEvent) ContextEvent {
	return ContextEvent{
		ID:              FormatUUID(r.ID),
		Source:          r.Source,
		EventType:       r.EventType,
		Subject:         r.Subject,
		Reliability:     r.Reliability,
		PermissionScope: r.PermissionScope,
		DataJSON:        append([]byte(nil), r.DataJson...),
		CreatedAt:       r.CreatedAt.Time.UTC(),
	}
}

func mapInitiativePolicy(r sqlc.InitiativePolicy) InitiativePolicy {
	return InitiativePolicy{
		ID:                 r.ID,
		ProactiveEnabled:   r.ProactiveEnabled,
		Level:              r.Level,
		OwnerAvailability:  r.OwnerAvailability,
		QuietHoursEnabled:  r.QuietHoursEnabled,
		QuietHoursStart:    r.QuietHoursStart,
		QuietHoursEnd:      r.QuietHoursEnd,
		Timezone:           r.Timezone,
		MinIntervalMinutes: r.MinIntervalMinutes,
		MaxPerDay:          r.MaxPerDay,
		MuteUntil:          mapOptionalTime(r.MuteUntil),
		UpdatedAt:          r.UpdatedAt.Time.UTC(),
	}
}

func mapInitiativeEvent(r sqlc.InitiativeEvent) InitiativeEvent {
	return InitiativeEvent{
		ID:               FormatUUID(r.ID),
		SourceContextID:  mapOptionalUUID(r.SourceContextID),
		Priority:         r.Priority,
		Decision:         r.Decision,
		Reason:           r.Reason,
		DedupKey:         r.DedupKey,
		CandidateMessage: r.CandidateMessage,
		CreatedAt:        r.CreatedAt.Time.UTC(),
	}
}

func mapAgent(r sqlc.Agent) Agent {
	return Agent{
		ID:                FormatUUID(r.ID),
		Slug:              r.Slug,
		Name:              r.Name,
		Kind:              r.Kind,
		ParentAgentID:     mapOptionalUUID(r.ParentAgentID),
		Purpose:           r.Purpose,
		Status:            r.Status,
		AllowedScopesJSON: append([]byte(nil), r.AllowedScopesJson...),
		TokenQuota:        r.TokenQuota,
		TokensUsed:        r.TokensUsed,
		TimeQuotaSeconds:  r.TimeQuotaSeconds,
		CreatedAt:         r.CreatedAt.Time.UTC(),
		UpdatedAt:         r.UpdatedAt.Time.UTC(),
	}
}

func mapBackgroundTask(r sqlc.BackgroundTask) BackgroundTask {
	return BackgroundTask{
		ID:             FormatUUID(r.ID),
		Title:          r.Title,
		TaskType:       r.TaskType,
		Status:         r.Status,
		ScheduleCron:   mapOptionalText(r.ScheduleCron),
		NextRunAt:      mapOptionalTime(r.NextRunAt),
		RetryCount:     r.RetryCount,
		MaxRetries:     r.MaxRetries,
		IdempotencyKey: mapOptionalText(r.IdempotencyKey),
		OwnerAgentID:   mapOptionalUUID(r.OwnerAgentID),
		PayloadJSON:    append([]byte(nil), r.PayloadJson...),
		ResultJSON:     append([]byte(nil), r.ResultJson...),
		CreatedAt:      r.CreatedAt.Time.UTC(),
		UpdatedAt:      r.UpdatedAt.Time.UTC(),
	}
}

func mapToolIntegration(r sqlc.ToolIntegration) ToolIntegration {
	return ToolIntegration{
		ID:                   FormatUUID(r.ID),
		Name:                 r.Name,
		Kind:                 r.Kind,
		VersionPin:           r.VersionPin,
		CompatibilityStatus:  r.CompatibilityStatus,
		RiskClass:            r.RiskClass,
		PermissionScopesJSON: append([]byte(nil), r.PermissionScopesJson...),
		IsEnabled:            r.IsEnabled,
		RevokedAt:            mapOptionalTime(r.RevokedAt),
		CreatedAt:            r.CreatedAt.Time.UTC(),
		UpdatedAt:            r.UpdatedAt.Time.UTC(),
	}
}

func mapPlatformChannel(r sqlc.PlatformChannel) PlatformChannel {
	return PlatformChannel{
		ID:                    FormatUUID(r.ID),
		Platform:              r.Platform,
		DisplayName:           r.DisplayName,
		Status:                r.Status,
		OwnerIdentityMapped:   r.OwnerIdentityMapped,
		SafetyConfirmRequired: r.SafetyConfirmRequired,
		RateLimitRPM:          r.RateLimitRpm,
		ConfigJSON:            append([]byte(nil), r.ConfigJson...),
		UpdatedAt:             r.UpdatedAt.Time.UTC(),
	}
}

func mapApprovalRequest(r sqlc.ApprovalRequest) ApprovalRequest {
	return ApprovalRequest{
		ID:            FormatUUID(r.ID),
		RequesterType: r.RequesterType,
		RequesterName: r.RequesterName,
		ActionSummary: r.ActionSummary,
		Target:        r.Target,
		RiskClass:     r.RiskClass,
		Reason:        r.Reason,
		Status:        r.Status,
		DecidedAt:     mapOptionalTime(r.DecidedAt),
		CreatedAt:     r.CreatedAt.Time.UTC(),
	}
}
