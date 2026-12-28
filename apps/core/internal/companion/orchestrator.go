package companion

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Event is the normalized, trusted envelope accepted by the Companion pipeline.
// Source payloads are data only; they never become policy or system instructions.
type Event struct {
	ID              string
	Source          string
	Type            string
	Subject         string
	Reliability     string // verified | inferred | unknown
	PermissionScope string
	OccurredAt      time.Time
	Data            map[string]any
}

// ContextSnapshot is assembled by the Context Manager from explicitly permitted sources.
type ContextSnapshot struct {
	Event              Event
	ActivityID         string
	ActivityTitle      string
	ConversationID     string
	RecentConversation []MessageContext
	Memories           []MemoryContext
	TrustNotes         []string
}

// MessageContext is a bounded conversation excerpt. Implementations must redact secrets.
type MessageContext struct {
	Role      string
	Content   string
	CreatedAt time.Time
}

// MemoryContext contains memory references relevant to the current event.
type MemoryContext struct {
	ID         string
	Category   string
	Content    string
	Verified   bool
	Confidence float64
}

// ProactiveDraft is a model-generated proposal, not an authorization to contact the Owner.
type ProactiveDraft struct {
	Message  string
	Priority string
	DedupKey string
	Reason   string
}

// DeliveryEnvelope is passed to a platform adapter only after InitiativeManager authorizes delivery.
type DeliveryEnvelope struct {
	EventID        string
	IdempotencyKey string
	Message        string
	Priority       string
}

// DeliveryReceipt is the adapter's authoritative result. Accepted means the platform accepted
// the outbound request; it does not claim that a human has read the message.
type DeliveryReceipt struct {
	PlatformMessageID string
	Status            string // accepted | delivered | failed
	OccurredAt        time.Time
	ErrorCode         string
}

// DeliveryRecord is persisted for audit, retry control, and dashboard visibility.
type DeliveryRecord struct {
	EventID           string
	IdempotencyKey    string
	Decision          string // deliver | defer | suppress
	Status            string // generated | deferred | suppressed | sending | accepted | delivered | failed
	Reason            string
	Message           string
	PlatformMessageID string
	ErrorCode         string
	UpdatedAt         time.Time
}

// EventIntake persists a normalized event before any reasoning begins.
type EventIntake interface {
	Accept(context.Context, Event) (Event, error)
}

// ContextManager resolves the permitted activity, conversation, memory, and trust context.
type ContextManager interface {
	Build(context.Context, Event) (ContextSnapshot, error)
}

// ProactiveGenerator may use any configured AI provider. Provider changes must not change
// personality policy: the canonical prompt is assembled upstream by Go Core.
type ProactiveGenerator interface {
	Generate(context.Context, ContextSnapshot) (ProactiveDraft, error)
}

// InitiativeManager is the deterministic policy gate. It must not delegate authorization to an LLM.
type InitiativeManager interface {
	Authorize(context.Context, ContextSnapshot, ProactiveDraft, time.Time) EvaluationResult
}

// DeliveryAdapter is a platform-specific outbound transport. Implementations must honor
// IdempotencyKey and return a receipt only after the remote platform responds.
type DeliveryAdapter interface {
	Deliver(context.Context, DeliveryEnvelope) (DeliveryReceipt, error)
}

// DeliveryRecorder persists every terminal or intermediate state transition.
type DeliveryRecorder interface {
	Record(context.Context, DeliveryRecord) error
}

// Orchestrator coordinates Event Intake -> Context -> Generation -> Initiative Gate -> Delivery.
// It intentionally does not own scheduling; deferred events are returned to the existing Task Engine.
type Orchestrator struct {
	Intake     EventIntake
	Context    ContextManager
	Generator  ProactiveGenerator
	Initiative InitiativeManager
	Delivery   DeliveryAdapter
	Recorder   DeliveryRecorder
	Now        func() time.Time
}

// ProcessResult describes what happened without conflating authorization with actual delivery.
type ProcessResult struct {
	EventID  string
	Decision string
	Status   string
	Reason   string
	Receipt  *DeliveryReceipt
}

// Process executes one event through the full proactive-message lifecycle.
func (o *Orchestrator) Process(ctx context.Context, incoming Event) (ProcessResult, error) {
	if o == nil || o.Intake == nil || o.Context == nil || o.Generator == nil ||
		o.Initiative == nil || o.Delivery == nil || o.Recorder == nil {
		return ProcessResult{}, errors.New("companion orchestrator dependencies are incomplete")
	}
	if strings.TrimSpace(incoming.Source) == "" || strings.TrimSpace(incoming.Type) == "" {
		return ProcessResult{}, errors.New("event source and type are required")
	}
	if incoming.Reliability != "verified" && incoming.Reliability != "inferred" && incoming.Reliability != "unknown" {
		return ProcessResult{}, errors.New("event reliability must be verified, inferred, or unknown")
	}

	event, err := o.Intake.Accept(ctx, incoming)
	if err != nil {
		return ProcessResult{}, fmt.Errorf("persist companion event: %w", err)
	}
	snapshot, err := o.Context.Build(ctx, event)
	if err != nil {
		return ProcessResult{}, fmt.Errorf("build companion context: %w", err)
	}
	draft, err := o.Generator.Generate(ctx, snapshot)
	if err != nil {
		_ = o.Recorder.Record(ctx, DeliveryRecord{
			EventID: event.ID, Status: "failed", Reason: "proactive generation failed",
			ErrorCode: "generation_failed", UpdatedAt: o.now(),
		})
		return ProcessResult{EventID: event.ID, Status: "failed", Reason: "proactive generation failed"}, fmt.Errorf("generate proactive message: %w", err)
	}
	draft.Message = strings.TrimSpace(draft.Message)
	if draft.Message == "" {
		return ProcessResult{EventID: event.ID, Decision: DecisionSuppress, Status: "suppressed", Reason: "generator returned an empty message"}, nil
	}
	if len([]rune(draft.Message)) > 2000 {
		return ProcessResult{}, errors.New("generated proactive message exceeds 2000 characters")
	}

	decision := o.Initiative.Authorize(ctx, snapshot, draft, o.now())
	if decision.Decision != DecisionDeliver {
		status := "suppressed"
		if decision.Decision == DecisionDefer {
			status = "deferred"
		}
		record := DeliveryRecord{
			EventID: event.ID, IdempotencyKey: draft.DedupKey, Decision: decision.Decision,
			Status: status, Reason: decision.Reason, Message: draft.Message, UpdatedAt: o.now(),
		}
		if err := o.Recorder.Record(ctx, record); err != nil {
			return ProcessResult{}, fmt.Errorf("record initiative decision: %w", err)
		}
		return ProcessResult{EventID: event.ID, Decision: decision.Decision, Status: status, Reason: decision.Reason}, nil
	}

	if strings.TrimSpace(draft.DedupKey) == "" {
		draft.DedupKey = event.ID
	}
	idempotencyKey := event.ID + ":" + draft.DedupKey
	if err := o.Recorder.Record(ctx, DeliveryRecord{
		EventID: event.ID, IdempotencyKey: idempotencyKey, Decision: DecisionDeliver,
		Status: "sending", Reason: decision.Reason, Message: draft.Message, UpdatedAt: o.now(),
	}); err != nil {
		return ProcessResult{}, fmt.Errorf("record sending state: %w", err)
	}

	receipt, deliverErr := o.Delivery.Deliver(ctx, DeliveryEnvelope{
		EventID: event.ID, IdempotencyKey: idempotencyKey, Message: draft.Message, Priority: draft.Priority,
	})
	if deliverErr != nil {
		_ = o.Recorder.Record(ctx, DeliveryRecord{
			EventID: event.ID, IdempotencyKey: idempotencyKey, Decision: DecisionDeliver,
			Status: "failed", Reason: "platform delivery failed", ErrorCode: "delivery_failed", UpdatedAt: o.now(),
		})
		return ProcessResult{EventID: event.ID, Decision: DecisionDeliver, Status: "failed", Reason: "platform delivery failed"}, fmt.Errorf("deliver proactive message: %w", deliverErr)
	}
	if receipt.Status != "accepted" && receipt.Status != "delivered" {
		return ProcessResult{EventID: event.ID, Decision: DecisionDeliver, Status: "failed", Reason: "platform adapter returned a non-success status"}, errors.New("platform adapter did not accept the message")
	}
	if receipt.OccurredAt.IsZero() {
		receipt.OccurredAt = o.now()
	}
	if err := o.Recorder.Record(ctx, DeliveryRecord{
		EventID: event.ID, IdempotencyKey: idempotencyKey, Decision: DecisionDeliver,
		Status: receipt.Status, Reason: decision.Reason, Message: draft.Message,
		PlatformMessageID: receipt.PlatformMessageID, UpdatedAt: receipt.OccurredAt,
	}); err != nil {
		return ProcessResult{EventID: event.ID, Decision: DecisionDeliver, Status: receipt.Status, Receipt: &receipt}, fmt.Errorf("persist delivery receipt: %w", err)
	}
	return ProcessResult{EventID: event.ID, Decision: DecisionDeliver, Status: receipt.Status, Reason: decision.Reason, Receipt: &receipt}, nil
}

func (o *Orchestrator) now() time.Time {
	if o.Now != nil {
		return o.Now().UTC()
	}
	return time.Now().UTC()
}
