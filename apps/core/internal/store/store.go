package store

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

var (
	// ErrNotFound indicates a requested record does not exist.
	ErrNotFound = errors.New("record not found")
	// ErrConflict indicates a uniqueness constraint violation (e.g. duplicate provider name).
	ErrConflict = errors.New("resource conflict")
)

// AuthSession represents a row in owner_auth_sessions.
type AuthSession struct {
	ID        string
	TokenHash string
	ExpiresAt time.Time
	RevokedAt *time.Time
	UserAgent string
	CreatedAt time.Time
}

// AuthAttempt represents a row in owner_auth_attempts.
type AuthAttempt struct {
	ID          string
	ClientKey   string
	FailedCount int
	LockedUntil *time.Time
	UpdatedAt   time.Time
}

// AIProvider represents a row in ai_providers.
type AIProvider struct {
	ID              string
	Name            string
	AdapterType     string
	BaseURL         string
	APIKeyEncrypted []byte
	APIKeyLast4     string
	DefaultModel    string
	IsEnabled       bool
	IsDefault       bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// CreateProviderInput holds validated parameters for inserting a provider.
type CreateProviderInput struct {
	Name            string
	AdapterType     string
	BaseURL         string
	APIKeyEncrypted []byte
	APIKeyLast4     string
	DefaultModel    string
	IsEnabled       bool
	IsDefault       bool
	Now             time.Time
}

// UpdateProviderInput holds validated full-row update parameters for a provider.
type UpdateProviderInput struct {
	ID              string
	Name            string
	AdapterType     string
	BaseURL         string
	APIKeyEncrypted []byte
	APIKeyLast4     string
	DefaultModel    string
	IsEnabled       bool
	IsDefault       bool
	Now             time.Time
}

// SystemSetting represents a key/value row in system_settings.
type SystemSetting struct {
	Key       string
	ValueJSON []byte
	UpdatedAt time.Time
}

// AuditLog represents a row in audit_logs.
type AuditLog struct {
	ID           string
	EventType    string
	Actor        string
	TargetType   string
	TargetID     string
	Status       string
	MetadataJSON []byte
	CreatedAt    time.Time
}

// CreateAuditLogInput holds parameters for recording an audit event.
type CreateAuditLogInput struct {
	EventType    string
	Actor        string
	TargetType   string
	TargetID     string
	Status       string
	MetadataJSON []byte
}

// Conversation represents a row in conversations.
type Conversation struct {
	ID                 string
	Title              string
	OverrideProviderID *string
	OverrideModel      *string
	ArchivedAt         *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// CreateConversationInput holds validated parameters for inserting a conversation.
type CreateConversationInput struct {
	Title              string
	OverrideProviderID *string
	OverrideModel      *string
	Now                time.Time
}

// UpdateConversationInput holds validated full-row update parameters for a conversation.
type UpdateConversationInput struct {
	ID                 string
	Title              string
	OverrideProviderID *string
	OverrideModel      *string
	ArchivedAt         *time.Time
	Now                time.Time
}

// Message represents a row in messages.
type Message struct {
	ID             string
	ConversationID string
	Role           string
	Content        string
	ProviderID     *string
	ModelUsed      *string
	UsageJSON      []byte
	LatencyMS      *int32
	Expression     *string
	CreatedAt      time.Time
}

// CreateMessageInput holds validated parameters for inserting a message.
type CreateMessageInput struct {
	ConversationID string
	Role           string
	Content        string
	ProviderID     *string
	ModelUsed      *string
	UsageJSON      []byte
	LatencyMS      *int32
	Expression     *string
}

// Memory represents a row in memories.
type Memory struct {
	ID              string
	Category        string
	Content         string
	Source          string
	Status          string
	Verified        bool
	Confidence      float64
	SourceMessageID *string
	SupersededBy    *string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// ListMemoriesFilter holds optional filters and pagination for listing memories.
type ListMemoriesFilter struct {
	Status   string
	Category string
	Source   string
	Query    string
	Limit    int32
	Offset   int32
}

// CreateMemoryInput holds validated parameters for creating a memory row.
type CreateMemoryInput struct {
	Category        string
	Content         string
	Source          string
	Status          string
	Verified        bool
	Confidence      float64
	SourceMessageID *string
	Now             time.Time
}

// UpdateMemoryInput holds validated parameters for in-place editing a memory row.
type UpdateMemoryInput struct {
	ID       string
	Category string
	Content  string
	Now      time.Time
}

// SupersedeMemoryInput holds parameters for atomically superseding an existing memory.
type SupersedeMemoryInput struct {
	OldID      string
	Category   string
	Content    string
	Source     string
	Verified   bool
	Confidence float64
	Now        time.Time
}

// ApproveMemoryInput holds parameters for approving a pending memory with optional edits.
type ApproveMemoryInput struct {
	ID       string
	Category string
	Content  string
	Now      time.Time
}

// PersonalityVersion represents a versioned personality & expression specification in personality_versions.
type PersonalityVersion struct {
	ID                   string
	VersionLabel         string
	Source               string
	CoreIdentityMarkdown string
	ContentMarkdown      string
	FewShotExamplesJSON  []byte
	ExpressionsJSON      []byte
	AdaptiveModesJSON    []byte
	ContentSHA256        string
	Notes                string
	IsActive             bool
	CreatedAt            time.Time
}

// CreatePersonalityVersionInput holds validated parameters for inserting a personality version.
type CreatePersonalityVersionInput struct {
	VersionLabel         string
	Source               string
	CoreIdentityMarkdown string
	ContentMarkdown      string
	FewShotExamplesJSON  []byte
	ExpressionsJSON      []byte
	AdaptiveModesJSON    []byte
	ContentSHA256        string
	Notes                string
	IsActive             bool
	Now                  time.Time
}

// OverviewMetrics aggregates real PostgreSQL counts for GET /api/v1/overview.
type OverviewMetrics struct {
	ActiveConversations  int64
	PendingMemories      int64
	ActiveMemories       int64
	EnabledProviders     int64
	TotalMessages        int64
	TotalTokensUsed      int64
	ActiveAgents         int64
	QueuedOrRunningTasks int64
	PendingApprovals     int64
	PendingEvolutions    int64
}

// RelationshipContext represents Layer 4 (relationship_contexts) separate from general memories.
type RelationshipContext struct {
	ID                           string
	FamiliarityLevel             string
	CommunicationPreferencesJSON []byte
	BoundariesJSON               []byte
	ConversationalHabitsJSON     []byte
	SharedExperiencesJSON        []byte
	InteractionPatternsJSON      []byte
	UpdatedAt                    time.Time
}

// EvolutionProposal represents Layer 6 (personality_evolution_proposals, Option B).
type EvolutionProposal struct {
	ID              string
	TargetLayer     string
	ProposedChange  string
	Rationale       string
	Source          string
	SourceMessageID *string
	Status          string
	ReviewedAt      *time.Time
	CreatedAt       time.Time
}

// CreateEvolutionProposalInput holds validated parameters for creating an evolution proposal.
type CreateEvolutionProposalInput struct {
	TargetLayer     string
	ProposedChange  string
	Rationale       string
	Source          string
	SourceMessageID *string
}

// ActivityContext represents an optional Owner Activity Context (§6.2).
type ActivityContext struct {
	ID             string
	ActivityType   string
	Title          string
	Status         string
	ConversationID *string
	Notes          string
	MilestonesJSON []byte
	StartedAt      time.Time
	EndedAt        *time.Time
	UpdatedAt      time.Time
}

// CreateActivityContextInput holds parameters for creating an ActivityContext.
type CreateActivityContextInput struct {
	ActivityType   string
	Title          string
	Status         string
	ConversationID *string
	Notes          string
	MilestonesJSON []byte
	StartedAt      time.Time
	EndedAt        *time.Time
	Now            time.Time
}

// UpdateActivityContextInput holds parameters for updating an ActivityContext.
type UpdateActivityContextInput struct {
	ID             string
	ActivityType   string
	Title          string
	Status         string
	ConversationID *string
	Notes          string
	MilestonesJSON []byte
	EndedAt        *time.Time
	Now            time.Time
}

// ContextEvent represents a normalized FALA-CBS-001 §8.2 context event.
type ContextEvent struct {
	ID              string
	Source          string
	EventType       string
	Subject         string
	Reliability     string
	PermissionScope string
	DataJSON        []byte
	CreatedAt       time.Time
}

// CreateContextEventInput holds parameters for inserting a normalized ContextEvent.
type CreateContextEventInput struct {
	Source          string
	EventType       string
	Subject         string
	Reliability     string
	PermissionScope string
	DataJSON        []byte
}

// InitiativePolicy represents the Adaptive Initiative Engine policy row ('default').
type InitiativePolicy struct {
	ID                 string
	ProactiveEnabled   bool
	Level              string
	OwnerAvailability  string
	QuietHoursEnabled  bool
	QuietHoursStart    string
	QuietHoursEnd      string
	Timezone           string
	MinIntervalMinutes int32
	MaxPerDay          int32
	MuteUntil          *time.Time
	UpdatedAt          time.Time
}

// InitiativeEvent represents a persisted decision from the deterministic Adaptive Initiative Engine.
type InitiativeEvent struct {
	ID               string
	SourceContextID  *string
	Priority         string
	Decision         string
	Reason           string
	DedupKey         string
	CandidateMessage string
	CreatedAt        time.Time
}

// CreateInitiativeEventInput holds parameters for recording an InitiativeEvent.
type CreateInitiativeEventInput struct {
	SourceContextID  *string
	Priority         string
	Decision         string
	Reason           string
	DedupKey         string
	CandidateMessage string
	CreatedAt        time.Time
}

// Agent represents a row in the agents control plane table.
type Agent struct {
	ID                string
	Slug              string
	Name              string
	Kind              string
	ParentAgentID     *string
	Purpose           string
	Status            string
	AllowedScopesJSON []byte
	TokenQuota        int32
	TokensUsed        int32
	TimeQuotaSeconds  int32
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// CreateAgentInput holds parameters for creating an agent.
type CreateAgentInput struct {
	Slug              string
	Name              string
	Kind              string
	ParentAgentID     *string
	Purpose           string
	Status            string
	AllowedScopesJSON []byte
	TokenQuota        int32
	TokensUsed        int32
	TimeQuotaSeconds  int32
	Now               time.Time
}

// UpdateAgentInput holds parameters for updating an agent.
type UpdateAgentInput struct {
	ID                string
	Name              string
	Purpose           string
	AllowedScopesJSON []byte
	TokenQuota        int32
	TokensUsed        int32
	TimeQuotaSeconds  int32
	Now               time.Time
}

// BackgroundTask represents a row in the background_tasks control plane table.
type BackgroundTask struct {
	ID             string
	Title          string
	TaskType       string
	Status         string
	ScheduleCron   *string
	NextRunAt      *time.Time
	RetryCount     int32
	MaxRetries     int32
	IdempotencyKey *string
	OwnerAgentID   *string
	PayloadJSON    []byte
	ResultJSON     []byte
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// CreateBackgroundTaskInput holds parameters for inserting a background task.
type CreateBackgroundTaskInput struct {
	Title          string
	TaskType       string
	Status         string
	ScheduleCron   *string
	NextRunAt      *time.Time
	RetryCount     int32
	MaxRetries     int32
	IdempotencyKey *string
	OwnerAgentID   *string
	PayloadJSON    []byte
	ResultJSON     []byte
	Now            time.Time
}

// UpdateBackgroundTaskInput holds parameters for updating a background task.
type UpdateBackgroundTaskInput struct {
	ID           string
	Title        string
	TaskType     string
	Status       string
	ScheduleCron *string
	NextRunAt    *time.Time
	RetryCount   int32
	MaxRetries   int32
	OwnerAgentID *string
	PayloadJSON  []byte
	ResultJSON   []byte
	Now          time.Time
}

// ToolIntegration represents a row in the tool_integrations control plane table.
type ToolIntegration struct {
	ID                   string
	Name                 string
	Kind                 string
	VersionPin           string
	CompatibilityStatus  string
	RiskClass            string
	PermissionScopesJSON []byte
	IsEnabled            bool
	RevokedAt            *time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// CreateToolIntegrationInput holds parameters for registering a tool/skill/plugin/mcp integration.
type CreateToolIntegrationInput struct {
	Name                 string
	Kind                 string
	VersionPin           string
	CompatibilityStatus  string
	RiskClass            string
	PermissionScopesJSON []byte
	IsEnabled            bool
	RevokedAt            *time.Time
	Now                  time.Time
}

// UpdateToolIntegrationInput holds parameters for updating a tool integration.
type UpdateToolIntegrationInput struct {
	ID                   string
	Name                 string
	Kind                 string
	VersionPin           string
	CompatibilityStatus  string
	RiskClass            string
	PermissionScopesJSON []byte
	IsEnabled            bool
	RevokedAt            *time.Time
	Now                  time.Time
}

// PlatformChannel represents a row in the platform_channels control plane table.
type PlatformChannel struct {
	ID                    string
	Platform              string
	DisplayName           string
	Status                string
	OwnerIdentityMapped   bool
	SafetyConfirmRequired bool
	RateLimitRPM          int32
	ConfigJSON            []byte
	UpdatedAt             time.Time
}

// UpdatePlatformChannelInput holds parameters for updating a platform channel policy/config.
type UpdatePlatformChannelInput struct {
	ID                    string
	DisplayName           string
	Status                string
	OwnerIdentityMapped   bool
	SafetyConfirmRequired bool
	RateLimitRPM          int32
	ConfigJSON            []byte
	Now                   time.Time
}

// ApprovalRequest represents a row in the approval_requests control plane table.
type ApprovalRequest struct {
	ID            string
	RequesterType string
	RequesterName string
	ActionSummary string
	Target        string
	RiskClass     string
	Reason        string
	Status        string
	DecidedAt     *time.Time
	CreatedAt     time.Time
}

// CreateApprovalRequestInput holds parameters for creating an approval request.
type CreateApprovalRequestInput struct {
	RequesterType string
	RequesterName string
	ActionSummary string
	Target        string
	RiskClass     string
	Reason        string
}

// Store defines the persistence contract required by FALA Core handlers.
type Store interface {
	// Auth sessions & attempts
	CreateAuthSession(ctx context.Context, tokenHash string, expiresAt time.Time, userAgent string) (AuthSession, error)
	GetActiveAuthSessionByTokenHash(ctx context.Context, tokenHash string, now time.Time) (AuthSession, error)
	RevokeAuthSessionByID(ctx context.Context, id string, revokedAt time.Time) (int64, error)
	RevokeAllAuthSessions(ctx context.Context, revokedAt time.Time) (int64, error)
	GetAuthAttemptByClientKey(ctx context.Context, clientKey string) (AuthAttempt, error)
	UpsertAuthAttempt(ctx context.Context, clientKey string, failedCount int, lockedUntil *time.Time, now time.Time) (AuthAttempt, error)
	ResetAuthAttempt(ctx context.Context, clientKey string, now time.Time) error

	// AI providers
	ListAIProviders(ctx context.Context) ([]AIProvider, error)
	GetAIProviderByID(ctx context.Context, id string) (AIProvider, error)
	GetDefaultEnabledAIProvider(ctx context.Context) (AIProvider, error)
	CreateAIProvider(ctx context.Context, in CreateProviderInput) (AIProvider, error)
	UpdateAIProvider(ctx context.Context, in UpdateProviderInput) (AIProvider, error)
	DeleteAIProvider(ctx context.Context, id string) error

	// System settings
	ListSystemSettings(ctx context.Context) ([]SystemSetting, error)
	UpsertSystemSetting(ctx context.Context, key string, valueJSON []byte, now time.Time) (SystemSetting, error)

	// Audit logs
	CreateAuditLog(ctx context.Context, in CreateAuditLogInput) (AuditLog, error)
	ListAuditLogs(ctx context.Context, eventType string, limit, offset int32) ([]AuditLog, int64, error)

	// Conversations & messages (Phase 3)
	ListConversations(ctx context.Context, archivedFilter string, limit, offset int32) ([]Conversation, int64, error)
	GetConversationByID(ctx context.Context, id string) (Conversation, error)
	CreateConversation(ctx context.Context, in CreateConversationInput) (Conversation, error)
	UpdateConversation(ctx context.Context, in UpdateConversationInput) (Conversation, error)
	TouchConversationUpdatedAt(ctx context.Context, id string, now time.Time) error
	DeleteConversation(ctx context.Context, id string) error

	ListMessagesByConversation(ctx context.Context, conversationID string, limit, offset int32) ([]Message, int64, error)
	ListRecentMessagesForContext(ctx context.Context, conversationID string, limit int32) ([]Message, error)
	CreateMessage(ctx context.Context, in CreateMessageInput) (Message, error)

	// Memories (Phase 4)
	ListMemories(ctx context.Context, filter ListMemoriesFilter) ([]Memory, int64, int64, error)
	GetMemoryByID(ctx context.Context, id string) (Memory, error)
	SearchActiveMemoriesByFTS(ctx context.Context, query string, limit int32) ([]Memory, error)
	ListFallbackVerifiedActiveMemories(ctx context.Context, limit int32) ([]Memory, error)
	ExistsDuplicateActiveOrPendingMemory(ctx context.Context, content string) (bool, error)
	CreateMemory(ctx context.Context, in CreateMemoryInput) (Memory, error)
	UpdateMemory(ctx context.Context, in UpdateMemoryInput) (Memory, error)
	SupersedeMemory(ctx context.Context, in SupersedeMemoryInput) (Memory, Memory, error)
	ApproveMemory(ctx context.Context, in ApproveMemoryInput) (Memory, error)
	DeleteMemory(ctx context.Context, id string) error
	DeletePendingMemory(ctx context.Context, id string) error

	// Personality versions & overview (Wave 1.5)
	ListPersonalityVersions(ctx context.Context) ([]PersonalityVersion, error)
	GetPersonalityVersionByID(ctx context.Context, id string) (PersonalityVersion, error)
	GetActivePersonalityVersion(ctx context.Context) (PersonalityVersion, error)
	CreatePersonalityVersion(ctx context.Context, in CreatePersonalityVersionInput) (PersonalityVersion, error)
	ActivatePersonalityVersion(ctx context.Context, id string) (PersonalityVersion, error)
	GetOverviewMetrics(ctx context.Context) (OverviewMetrics, error)

	// FALA-CBS-001 (Wave 2A): Relationship, Evolution, Activities, Context Events, Initiative
	EnsureWave2ADefaults(ctx context.Context, now time.Time) error
	GetRelationshipContext(ctx context.Context, id string) (RelationshipContext, error)
	UpsertRelationshipContext(ctx context.Context, in RelationshipContext) (RelationshipContext, error)

	ListEvolutionProposals(ctx context.Context, statusFilter string, limit, offset int32) ([]EvolutionProposal, error)
	GetEvolutionProposalByID(ctx context.Context, id string) (EvolutionProposal, error)
	CreateEvolutionProposal(ctx context.Context, in CreateEvolutionProposalInput) (EvolutionProposal, error)
	DecideEvolutionProposal(ctx context.Context, id, status string, reviewedAt time.Time) (EvolutionProposal, error)

	ListActivityContexts(ctx context.Context, statusFilter string, limit, offset int32) ([]ActivityContext, error)
	GetActiveActivityContext(ctx context.Context) (ActivityContext, error)
	GetActivityContextByID(ctx context.Context, id string) (ActivityContext, error)
	CreateActivityContext(ctx context.Context, in CreateActivityContextInput) (ActivityContext, error)
	UpdateActivityContext(ctx context.Context, in UpdateActivityContextInput) (ActivityContext, error)
	DeleteActivityContext(ctx context.Context, id string) error

	ListContextEvents(ctx context.Context, sourceFilter, reliabilityFilter string, limit, offset int32) ([]ContextEvent, error)
	GetContextEventByID(ctx context.Context, id string) (ContextEvent, error)
	CreateContextEvent(ctx context.Context, in CreateContextEventInput) (ContextEvent, error)

	GetInitiativePolicy(ctx context.Context, id string) (InitiativePolicy, error)
	UpsertInitiativePolicy(ctx context.Context, in InitiativePolicy) (InitiativePolicy, error)
	ListInitiativeEvents(ctx context.Context, limit, offset int32) ([]InitiativeEvent, error)
	ListDeliveredInitiativeEventsSince(ctx context.Context, since time.Time) ([]InitiativeEvent, error)
	ExistsRecentInitiativeDedupKey(ctx context.Context, dedupKey string, since time.Time) (bool, error)
	CreateInitiativeEvent(ctx context.Context, in CreateInitiativeEventInput) (InitiativeEvent, error)

	// Control Plane (Wave 2A): Agents, Background Tasks, Tool Integrations, Platform Channels, Approvals
	ListAgents(ctx context.Context) ([]Agent, error)
	GetAgentByID(ctx context.Context, id string) (Agent, error)
	CreateAgent(ctx context.Context, in CreateAgentInput) (Agent, error)
	UpdateAgent(ctx context.Context, in UpdateAgentInput) (Agent, error)
	UpdateAgentStatus(ctx context.Context, id, status string, now time.Time) (Agent, error)
	PauseRunningAgents(ctx context.Context, now time.Time) (int64, error)
	DeleteAgent(ctx context.Context, id string) error

	ListBackgroundTasks(ctx context.Context, statusFilter string, limit, offset int32) ([]BackgroundTask, error)
	GetBackgroundTaskByID(ctx context.Context, id string) (BackgroundTask, error)
	CreateBackgroundTask(ctx context.Context, in CreateBackgroundTaskInput) (BackgroundTask, error)
	UpdateBackgroundTask(ctx context.Context, in UpdateBackgroundTaskInput) (BackgroundTask, error)

	ListToolIntegrations(ctx context.Context, kindFilter string) ([]ToolIntegration, error)
	GetToolIntegrationByID(ctx context.Context, id string) (ToolIntegration, error)
	CreateToolIntegration(ctx context.Context, in CreateToolIntegrationInput) (ToolIntegration, error)
	UpdateToolIntegration(ctx context.Context, in UpdateToolIntegrationInput) (ToolIntegration, error)
	RevokeToolIntegration(ctx context.Context, id string, now time.Time) (ToolIntegration, error)

	ListPlatformChannels(ctx context.Context) ([]PlatformChannel, error)
	GetPlatformChannelByID(ctx context.Context, id string) (PlatformChannel, error)
	UpdatePlatformChannel(ctx context.Context, in UpdatePlatformChannelInput) (PlatformChannel, error)

	ListApprovalRequests(ctx context.Context, statusFilter string, limit, offset int32) ([]ApprovalRequest, error)
	GetApprovalRequestByID(ctx context.Context, id string) (ApprovalRequest, error)
	CreateApprovalRequest(ctx context.Context, in CreateApprovalRequestInput) (ApprovalRequest, error)
	DecideApprovalRequest(ctx context.Context, id, status string, decidedAt time.Time) (ApprovalRequest, error)
}

// ParseUUID validates and converts a canonical UUID string into pgtype.UUID.
func ParseUUID(raw string) (pgtype.UUID, error) {
	cleaned := strings.TrimSpace(raw)
	if len(cleaned) != 36 ||
		cleaned[8] != '-' || cleaned[13] != '-' || cleaned[18] != '-' || cleaned[23] != '-' {
		return pgtype.UUID{}, fmt.Errorf("invalid UUID")
	}
	hexStr := strings.ReplaceAll(cleaned, "-", "")
	decoded, err := hex.DecodeString(hexStr)
	if err != nil || len(decoded) != 16 {
		return pgtype.UUID{}, fmt.Errorf("invalid UUID")
	}
	var out pgtype.UUID
	copy(out.Bytes[:], decoded)
	out.Valid = true
	return out, nil
}

// FormatUUID converts a pgtype.UUID into canonical lowercase dashed string form.
func FormatUUID(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	b := u.Bytes
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
