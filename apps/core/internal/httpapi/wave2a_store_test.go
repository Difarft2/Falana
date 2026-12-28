package httpapi

import (
	"context"
	"sort"
	"time"

	"fala/core/internal/store"
)

func (m *memoryStore) EnsureWave2ADefaults(_ context.Context, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ts := now.UTC()
	if ts.IsZero() {
		ts = time.Now().UTC()
	}

	if len(m.platforms) == 0 {
		defaults := []store.PlatformChannel{
			{Platform: "web_dashboard", DisplayName: "Web Dashboard (Nginx + Nuxt 3)", Status: "active", OwnerIdentityMapped: true, SafetyConfirmRequired: false, RateLimitRPM: 120, ConfigJSON: []byte(`{"executor_wave":"wave1_live"}`)},
			{Platform: "telegram", DisplayName: "Telegram Bot Adapter", Status: "not_connected", OwnerIdentityMapped: false, SafetyConfirmRequired: true, RateLimitRPM: 30, ConfigJSON: []byte(`{"executor_wave":"wave3_gated"}`)},
			{Platform: "whatsapp", DisplayName: "WhatsApp Gateway", Status: "not_connected", OwnerIdentityMapped: false, SafetyConfirmRequired: true, RateLimitRPM: 20, ConfigJSON: []byte(`{"executor_wave":"wave3_gated"}`)},
			{Platform: "discord", DisplayName: "Discord Companion Bot", Status: "not_connected", OwnerIdentityMapped: false, SafetyConfirmRequired: true, RateLimitRPM: 30, ConfigJSON: []byte(`{"executor_wave":"wave3_gated"}`)},
			{Platform: "smart_home", DisplayName: "Smart Home (Home Assistant)", Status: "not_connected", OwnerIdentityMapped: false, SafetyConfirmRequired: true, RateLimitRPM: 15, ConfigJSON: []byte(`{"executor_wave":"wave3_gated"}`)},
		}
		for _, ch := range defaults {
			ch.ID = m.nextUUID()
			ch.UpdatedAt = ts
			m.platforms[ch.ID] = ch
		}
	}

	if _, ok := m.initiativePolicies[store.DefaultInitiativePolicyID]; !ok {
		m.initiativePolicies[store.DefaultInitiativePolicyID] = store.InitiativePolicy{
			ID:                 store.DefaultInitiativePolicyID,
			ProactiveEnabled:   true,
			Level:              "balanced",
			OwnerAvailability:  "available",
			QuietHoursEnabled:  true,
			QuietHoursStart:    "22:00",
			QuietHoursEnd:      "07:00",
			Timezone:           "Asia/Jakarta",
			MinIntervalMinutes: 60,
			MaxPerDay:          6,
			UpdatedAt:          ts,
		}
	}

	if _, ok := m.relationships[store.DefaultRelationshipContextID]; !ok {
		m.relationships[store.DefaultRelationshipContextID] = store.RelationshipContext{
			ID:                           store.DefaultRelationshipContextID,
			FamiliarityLevel:             "close",
			CommunicationPreferencesJSON: []byte(`{"tone":"natural_warm"}`),
			BoundariesJSON:               []byte(`["Hormati waktu fokus Owner"]`),
			ConversationalHabitsJSON:     []byte(`[]`),
			SharedExperiencesJSON:        []byte(`[]`),
			InteractionPatternsJSON:      []byte(`{}`),
			UpdatedAt:                    ts,
		}
	}
	return nil
}

func (m *memoryStore) GetRelationshipContext(_ context.Context, id string) (store.RelationshipContext, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rc, ok := m.relationships[id]
	if !ok {
		return store.RelationshipContext{}, store.ErrNotFound
	}
	return rc, nil
}

func (m *memoryStore) UpsertRelationshipContext(_ context.Context, in store.RelationshipContext) (store.RelationshipContext, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.relationships[in.ID] = in
	return in, nil
}

func (m *memoryStore) ListEvolutionProposals(_ context.Context, statusFilter string, limit, offset int32) ([]store.EvolutionProposal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []store.EvolutionProposal
	for _, ev := range m.evolutions {
		if statusFilter != "" && ev.Status != statusFilter {
			continue
		}
		list = append(list, ev)
	}
	sort.Slice(list, func(i, j int) bool {
		if !list[i].CreatedAt.Equal(list[j].CreatedAt) {
			return list[i].CreatedAt.After(list[j].CreatedAt)
		}
		return list[i].ID > list[j].ID
	})
	return slicePage(list, limit, offset), nil
}

func (m *memoryStore) GetEvolutionProposalByID(_ context.Context, id string) (store.EvolutionProposal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ev, ok := m.evolutions[id]
	if !ok {
		return store.EvolutionProposal{}, store.ErrNotFound
	}
	return ev, nil
}

func (m *memoryStore) CreateEvolutionProposal(_ context.Context, in store.CreateEvolutionProposalInput) (store.EvolutionProposal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ev := store.EvolutionProposal{
		ID:              m.nextUUID(),
		TargetLayer:     in.TargetLayer,
		ProposedChange:  in.ProposedChange,
		Rationale:       in.Rationale,
		Source:          in.Source,
		SourceMessageID: cloneStrPtr(in.SourceMessageID),
		Status:          "pending",
		CreatedAt:       time.Now().UTC(),
	}
	m.evolutions[ev.ID] = ev
	return ev, nil
}

func (m *memoryStore) DecideEvolutionProposal(_ context.Context, id, status string, reviewedAt time.Time) (store.EvolutionProposal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ev, ok := m.evolutions[id]
	if !ok || ev.Status != "pending" {
		return store.EvolutionProposal{}, store.ErrNotFound
	}
	ts := reviewedAt.UTC()
	ev.Status = status
	ev.ReviewedAt = &ts
	m.evolutions[id] = ev
	return ev, nil
}

func (m *memoryStore) ListActivityContexts(_ context.Context, statusFilter string, limit, offset int32) ([]store.ActivityContext, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []store.ActivityContext
	for _, a := range m.activities {
		if statusFilter != "" && a.Status != statusFilter {
			continue
		}
		list = append(list, a)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].UpdatedAt.After(list[j].UpdatedAt)
	})
	return slicePage(list, limit, offset), nil
}

func (m *memoryStore) GetActiveActivityContext(_ context.Context) (store.ActivityContext, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var best *store.ActivityContext
	for _, a := range m.activities {
		if a.Status != "active" {
			continue
		}
		if best == nil || a.UpdatedAt.After(best.UpdatedAt) {
			cp := a
			best = &cp
		}
	}
	if best == nil {
		return store.ActivityContext{}, store.ErrNotFound
	}
	return *best, nil
}

func (m *memoryStore) GetActivityContextByID(_ context.Context, id string) (store.ActivityContext, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.activities[id]
	if !ok {
		return store.ActivityContext{}, store.ErrNotFound
	}
	return a, nil
}

func (m *memoryStore) CreateActivityContext(_ context.Context, in store.CreateActivityContextInput) (store.ActivityContext, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := store.ActivityContext{
		ID:             m.nextUUID(),
		ActivityType:   in.ActivityType,
		Title:          in.Title,
		Status:         in.Status,
		ConversationID: cloneStrPtr(in.ConversationID),
		Notes:          in.Notes,
		MilestonesJSON: append([]byte(nil), in.MilestonesJSON...),
		StartedAt:      in.StartedAt.UTC(),
		EndedAt:        in.EndedAt,
		UpdatedAt:      in.Now.UTC(),
	}
	m.activities[a.ID] = a
	return a, nil
}

func (m *memoryStore) UpdateActivityContext(_ context.Context, in store.UpdateActivityContextInput) (store.ActivityContext, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.activities[in.ID]
	if !ok {
		return store.ActivityContext{}, store.ErrNotFound
	}
	existing.ActivityType = in.ActivityType
	existing.Title = in.Title
	existing.Status = in.Status
	existing.ConversationID = cloneStrPtr(in.ConversationID)
	existing.Notes = in.Notes
	existing.MilestonesJSON = append([]byte(nil), in.MilestonesJSON...)
	existing.EndedAt = in.EndedAt
	existing.UpdatedAt = in.Now.UTC()
	m.activities[existing.ID] = existing
	return existing, nil
}

func (m *memoryStore) DeleteActivityContext(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.activities[id]; !ok {
		return store.ErrNotFound
	}
	delete(m.activities, id)
	return nil
}

func (m *memoryStore) ListContextEvents(_ context.Context, sourceFilter, reliabilityFilter string, limit, offset int32) ([]store.ContextEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []store.ContextEvent
	for _, ev := range m.contextEvents {
		if sourceFilter != "" && ev.Source != sourceFilter {
			continue
		}
		if reliabilityFilter != "" && ev.Reliability != reliabilityFilter {
			continue
		}
		list = append(list, ev)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt.After(list[j].CreatedAt)
	})
	return slicePage(list, limit, offset), nil
}

func (m *memoryStore) GetContextEventByID(_ context.Context, id string) (store.ContextEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ev, ok := m.contextEvents[id]
	if !ok {
		return store.ContextEvent{}, store.ErrNotFound
	}
	return ev, nil
}

func (m *memoryStore) CreateContextEvent(_ context.Context, in store.CreateContextEventInput) (store.ContextEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ev := store.ContextEvent{
		ID:              m.nextUUID(),
		Source:          in.Source,
		EventType:       in.EventType,
		Subject:         in.Subject,
		Reliability:     in.Reliability,
		PermissionScope: in.PermissionScope,
		DataJSON:        append([]byte(nil), in.DataJSON...),
		CreatedAt:       time.Now().UTC(),
	}
	m.contextEvents[ev.ID] = ev
	return ev, nil
}

func (m *memoryStore) GetInitiativePolicy(_ context.Context, id string) (store.InitiativePolicy, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.initiativePolicies[id]
	if !ok {
		return store.InitiativePolicy{}, store.ErrNotFound
	}
	return p, nil
}

func (m *memoryStore) UpsertInitiativePolicy(_ context.Context, in store.InitiativePolicy) (store.InitiativePolicy, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.initiativePolicies[in.ID] = in
	return in, nil
}

func (m *memoryStore) ListInitiativeEvents(_ context.Context, limit, offset int32) ([]store.InitiativeEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := append([]store.InitiativeEvent(nil), m.initiativeEvents...)
	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt.After(list[j].CreatedAt)
	})
	return slicePage(list, limit, offset), nil
}

func (m *memoryStore) ListDeliveredInitiativeEventsSince(_ context.Context, since time.Time) ([]store.InitiativeEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []store.InitiativeEvent
	for _, ev := range m.initiativeEvents {
		if ev.Decision == "deliver" && !ev.CreatedAt.Before(since) {
			out = append(out, ev)
		}
	}
	return out, nil
}

func (m *memoryStore) ExistsRecentInitiativeDedupKey(_ context.Context, dedupKey string, since time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, ev := range m.initiativeEvents {
		if ev.DedupKey == dedupKey && dedupKey != "" && ev.Decision == "deliver" && !ev.CreatedAt.Before(since) {
			return true, nil
		}
	}
	return false, nil
}

func (m *memoryStore) CreateInitiativeEvent(_ context.Context, in store.CreateInitiativeEventInput) (store.InitiativeEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ev := store.InitiativeEvent{
		ID:               m.nextUUID(),
		SourceContextID:  cloneStrPtr(in.SourceContextID),
		Priority:         in.Priority,
		Decision:         in.Decision,
		Reason:           in.Reason,
		DedupKey:         in.DedupKey,
		CandidateMessage: in.CandidateMessage,
		CreatedAt:        in.CreatedAt.UTC(),
	}
	m.initiativeEvents = append(m.initiativeEvents, ev)
	return ev, nil
}

func (m *memoryStore) ListAgents(_ context.Context) ([]store.Agent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []store.Agent
	for _, a := range m.agents {
		list = append(list, a)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt.After(list[j].CreatedAt)
	})
	return list, nil
}

func (m *memoryStore) GetAgentByID(_ context.Context, id string) (store.Agent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.agents[id]
	if !ok {
		return store.Agent{}, store.ErrNotFound
	}
	return a, nil
}

func (m *memoryStore) CreateAgent(_ context.Context, in store.CreateAgentInput) (store.Agent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.agents {
		if existing.Slug == in.Slug {
			return store.Agent{}, store.ErrConflict
		}
	}
	now := in.Now.UTC()
	a := store.Agent{
		ID:                m.nextUUID(),
		Slug:              in.Slug,
		Name:              in.Name,
		Kind:              in.Kind,
		ParentAgentID:     cloneStrPtr(in.ParentAgentID),
		Purpose:           in.Purpose,
		Status:            in.Status,
		AllowedScopesJSON: append([]byte(nil), in.AllowedScopesJSON...),
		TokenQuota:        in.TokenQuota,
		TokensUsed:        in.TokensUsed,
		TimeQuotaSeconds:  in.TimeQuotaSeconds,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	m.agents[a.ID] = a
	return a, nil
}

func (m *memoryStore) UpdateAgent(_ context.Context, in store.UpdateAgentInput) (store.Agent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.agents[in.ID]
	if !ok {
		return store.Agent{}, store.ErrNotFound
	}
	a.Name = in.Name
	a.Purpose = in.Purpose
	a.AllowedScopesJSON = append([]byte(nil), in.AllowedScopesJSON...)
	a.TokenQuota = in.TokenQuota
	a.TokensUsed = in.TokensUsed
	a.TimeQuotaSeconds = in.TimeQuotaSeconds
	a.UpdatedAt = in.Now.UTC()
	m.agents[a.ID] = a
	return a, nil
}

func (m *memoryStore) UpdateAgentStatus(_ context.Context, id, status string, now time.Time) (store.Agent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.agents[id]
	if !ok {
		return store.Agent{}, store.ErrNotFound
	}
	a.Status = status
	a.UpdatedAt = now.UTC()
	m.agents[a.ID] = a
	return a, nil
}

func (m *memoryStore) PauseRunningAgents(_ context.Context, now time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var count int64
	for id, a := range m.agents {
		if a.Status == "running" {
			a.Status = "paused"
			a.UpdatedAt = now.UTC()
			m.agents[id] = a
			count++
		}
	}
	return count, nil
}

func (m *memoryStore) DeleteAgent(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.agents[id]; !ok {
		return store.ErrNotFound
	}
	delete(m.agents, id)
	return nil
}

func (m *memoryStore) ListBackgroundTasks(_ context.Context, statusFilter string, limit, offset int32) ([]store.BackgroundTask, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []store.BackgroundTask
	for _, t := range m.tasks {
		if statusFilter != "" && t.Status != statusFilter {
			continue
		}
		list = append(list, t)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt.After(list[j].CreatedAt)
	})
	return slicePage(list, limit, offset), nil
}

func (m *memoryStore) GetBackgroundTaskByID(_ context.Context, id string) (store.BackgroundTask, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[id]
	if !ok {
		return store.BackgroundTask{}, store.ErrNotFound
	}
	return t, nil
}

func (m *memoryStore) CreateBackgroundTask(_ context.Context, in store.CreateBackgroundTaskInput) (store.BackgroundTask, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if in.IdempotencyKey != nil {
		for _, existing := range m.tasks {
			if existing.IdempotencyKey != nil && *existing.IdempotencyKey == *in.IdempotencyKey {
				return store.BackgroundTask{}, store.ErrConflict
			}
		}
	}
	now := in.Now.UTC()
	t := store.BackgroundTask{
		ID:             m.nextUUID(),
		Title:          in.Title,
		TaskType:       in.TaskType,
		Status:         in.Status,
		ScheduleCron:   cloneStrPtr(in.ScheduleCron),
		NextRunAt:      in.NextRunAt,
		RetryCount:     in.RetryCount,
		MaxRetries:     in.MaxRetries,
		IdempotencyKey: cloneStrPtr(in.IdempotencyKey),
		OwnerAgentID:   cloneStrPtr(in.OwnerAgentID),
		PayloadJSON:    append([]byte(nil), in.PayloadJSON...),
		ResultJSON:     append([]byte(nil), in.ResultJSON...),
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	m.tasks[t.ID] = t
	return t, nil
}

func (m *memoryStore) UpdateBackgroundTask(_ context.Context, in store.UpdateBackgroundTaskInput) (store.BackgroundTask, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[in.ID]
	if !ok {
		return store.BackgroundTask{}, store.ErrNotFound
	}
	t.Title = in.Title
	t.TaskType = in.TaskType
	t.Status = in.Status
	t.ScheduleCron = cloneStrPtr(in.ScheduleCron)
	t.NextRunAt = in.NextRunAt
	t.RetryCount = in.RetryCount
	t.MaxRetries = in.MaxRetries
	t.OwnerAgentID = cloneStrPtr(in.OwnerAgentID)
	t.PayloadJSON = append([]byte(nil), in.PayloadJSON...)
	t.ResultJSON = append([]byte(nil), in.ResultJSON...)
	t.UpdatedAt = in.Now.UTC()
	m.tasks[t.ID] = t
	return t, nil
}

func (m *memoryStore) ListToolIntegrations(_ context.Context, kindFilter string) ([]store.ToolIntegration, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []store.ToolIntegration
	for _, t := range m.tools {
		if kindFilter != "" && t.Kind != kindFilter {
			continue
		}
		list = append(list, t)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt.After(list[j].CreatedAt)
	})
	return list, nil
}

func (m *memoryStore) GetToolIntegrationByID(_ context.Context, id string) (store.ToolIntegration, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tools[id]
	if !ok {
		return store.ToolIntegration{}, store.ErrNotFound
	}
	return t, nil
}

func (m *memoryStore) CreateToolIntegration(_ context.Context, in store.CreateToolIntegrationInput) (store.ToolIntegration, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := in.Now.UTC()
	t := store.ToolIntegration{
		ID:                   m.nextUUID(),
		Name:                 in.Name,
		Kind:                 in.Kind,
		VersionPin:           in.VersionPin,
		CompatibilityStatus:  in.CompatibilityStatus,
		RiskClass:            in.RiskClass,
		PermissionScopesJSON: append([]byte(nil), in.PermissionScopesJSON...),
		IsEnabled:            in.IsEnabled,
		RevokedAt:            in.RevokedAt,
		CreatedAt:            now,
		UpdatedAt:            now,
	}
	m.tools[t.ID] = t
	return t, nil
}

func (m *memoryStore) UpdateToolIntegration(_ context.Context, in store.UpdateToolIntegrationInput) (store.ToolIntegration, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tools[in.ID]
	if !ok {
		return store.ToolIntegration{}, store.ErrNotFound
	}
	t.Name = in.Name
	t.Kind = in.Kind
	t.VersionPin = in.VersionPin
	t.CompatibilityStatus = in.CompatibilityStatus
	t.RiskClass = in.RiskClass
	t.PermissionScopesJSON = append([]byte(nil), in.PermissionScopesJSON...)
	t.IsEnabled = in.IsEnabled
	t.RevokedAt = in.RevokedAt
	t.UpdatedAt = in.Now.UTC()
	m.tools[t.ID] = t
	return t, nil
}

func (m *memoryStore) RevokeToolIntegration(_ context.Context, id string, now time.Time) (store.ToolIntegration, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tools[id]
	if !ok {
		return store.ToolIntegration{}, store.ErrNotFound
	}
	ts := now.UTC()
	t.IsEnabled = false
	t.RevokedAt = &ts
	t.UpdatedAt = ts
	m.tools[t.ID] = t
	return t, nil
}

func (m *memoryStore) ListPlatformChannels(_ context.Context) ([]store.PlatformChannel, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []store.PlatformChannel
	for _, p := range m.platforms {
		list = append(list, p)
	}
	order := map[string]int{"web_dashboard": 0, "telegram": 1, "whatsapp": 2, "discord": 3, "smart_home": 4}
	sort.Slice(list, func(i, j int) bool {
		return order[list[i].Platform] < order[list[j].Platform]
	})
	return list, nil
}

func (m *memoryStore) GetPlatformChannelByID(_ context.Context, id string) (store.PlatformChannel, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.platforms[id]
	if !ok {
		return store.PlatformChannel{}, store.ErrNotFound
	}
	return p, nil
}

func (m *memoryStore) UpdatePlatformChannel(_ context.Context, in store.UpdatePlatformChannelInput) (store.PlatformChannel, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.platforms[in.ID]
	if !ok {
		return store.PlatformChannel{}, store.ErrNotFound
	}
	p.DisplayName = in.DisplayName
	p.Status = in.Status
	p.OwnerIdentityMapped = in.OwnerIdentityMapped
	p.SafetyConfirmRequired = in.SafetyConfirmRequired
	p.RateLimitRPM = in.RateLimitRPM
	p.ConfigJSON = append([]byte(nil), in.ConfigJSON...)
	p.UpdatedAt = in.Now.UTC()
	m.platforms[p.ID] = p
	return p, nil
}

func (m *memoryStore) ListApprovalRequests(_ context.Context, statusFilter string, limit, offset int32) ([]store.ApprovalRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []store.ApprovalRequest
	for _, a := range m.approvals {
		if statusFilter != "" && a.Status != statusFilter {
			continue
		}
		list = append(list, a)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt.After(list[j].CreatedAt)
	})
	return slicePage(list, limit, offset), nil
}

func (m *memoryStore) GetApprovalRequestByID(_ context.Context, id string) (store.ApprovalRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.approvals[id]
	if !ok {
		return store.ApprovalRequest{}, store.ErrNotFound
	}
	return a, nil
}

func (m *memoryStore) CreateApprovalRequest(_ context.Context, in store.CreateApprovalRequestInput) (store.ApprovalRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := store.ApprovalRequest{
		ID:            m.nextUUID(),
		RequesterType: in.RequesterType,
		RequesterName: in.RequesterName,
		ActionSummary: in.ActionSummary,
		Target:        in.Target,
		RiskClass:     in.RiskClass,
		Reason:        in.Reason,
		Status:        "pending",
		CreatedAt:     time.Now().UTC(),
	}
	m.approvals[a.ID] = a
	return a, nil
}

func (m *memoryStore) DecideApprovalRequest(_ context.Context, id, status string, decidedAt time.Time) (store.ApprovalRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.approvals[id]
	if !ok || a.Status != "pending" {
		return store.ApprovalRequest{}, store.ErrNotFound
	}
	ts := decidedAt.UTC()
	a.Status = status
	a.DecidedAt = &ts
	m.approvals[id] = a
	return a, nil
}

func slicePage[T any](items []T, limit, offset int32) []T {
	start := int(offset)
	if start >= len(items) {
		return []T{}
	}
	end := start + int(limit)
	if end > len(items) {
		end = len(items)
	}
	return items[start:end]
}
