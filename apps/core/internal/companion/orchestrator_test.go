package companion

import (
	"context"
	"errors"
	"testing"
	"time"
)

type intakeStub struct {
	event Event
	err   error
}

func (s intakeStub) Accept(_ context.Context, incoming Event) (Event, error) {
	if s.err != nil {
		return Event{}, s.err
	}
	if s.event.ID != "" {
		return s.event, nil
	}
	incoming.ID = "event-1"
	return incoming, nil
}

type contextStub struct {
	snapshot ContextSnapshot
	err      error
}

func (s contextStub) Build(_ context.Context, event Event) (ContextSnapshot, error) {
	if s.err != nil {
		return ContextSnapshot{}, s.err
	}
	s.snapshot.Event = event
	return s.snapshot, nil
}

type generatorStub struct {
	draft ProactiveDraft
	err   error
}

func (s generatorStub) Generate(context.Context, ContextSnapshot) (ProactiveDraft, error) {
	return s.draft, s.err
}

type initiativeStub struct {
	result EvaluationResult
}

func (s initiativeStub) Authorize(context.Context, ContextSnapshot, ProactiveDraft, time.Time) EvaluationResult {
	return s.result
}

type deliveryStub struct {
	receipt DeliveryReceipt
	calls   int
	err     error
}

func (s *deliveryStub) Deliver(context.Context, DeliveryEnvelope) (DeliveryReceipt, error) {
	s.calls++
	return s.receipt, s.err
}

type recorderStub struct {
	records []DeliveryRecord
	err     error
}

func (s *recorderStub) Record(_ context.Context, record DeliveryRecord) error {
	s.records = append(s.records, record)
	return s.err
}

func TestOrchestratorRecordsAcceptedDelivery(t *testing.T) {
	delivery := &deliveryStub{
		receipt: DeliveryReceipt{
			PlatformMessageID: "platform-123",
			Status:            "accepted",
			OccurredAt:        time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC),
		},
	}
	recorder := &recorderStub{}
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	orchestrator := &Orchestrator{
		Intake:    intakeStub{},
		Context:   contextStub{},
		Generator: generatorStub{draft: ProactiveDraft{Message: "Mau istirahat sebentar?", Priority: "normal", DedupKey: "break-reminder"}},
		Initiative: initiativeStub{
			result: EvaluationResult{Decision: DecisionDeliver, Stage: 13, Reason: "policy approved"},
		},
		Delivery: delivery,
		Recorder: recorder,
		Now:      func() time.Time { return now },
	}

	got, err := orchestrator.Process(context.Background(), Event{
		Source: "dashboard", Type: "focus_checkpoint", Reliability: "verified",
	})
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}
	if got.Status != "accepted" || got.Receipt == nil || got.Receipt.PlatformMessageID != "platform-123" {
		t.Fatalf("unexpected process result: %+v", got)
	}
	if delivery.calls != 1 {
		t.Fatalf("expected one delivery call, got %d", delivery.calls)
	}
	if len(recorder.records) != 2 || recorder.records[0].Status != "sending" || recorder.records[1].Status != "accepted" {
		t.Fatalf("expected sending -> accepted records, got %+v", recorder.records)
	}
}

func TestOrchestratorDoesNotSendWhenInitiativeDefers(t *testing.T) {
	delivery := &deliveryStub{}
	recorder := &recorderStub{}
	orchestrator := &Orchestrator{
		Intake:    intakeStub{},
		Context:   contextStub{},
		Generator: generatorStub{draft: ProactiveDraft{Message: "Ping", Priority: "normal"}},
		Initiative: initiativeStub{
			result: EvaluationResult{Decision: DecisionDefer, Stage: 9, Reason: "quiet hours"},
		},
		Delivery: delivery,
		Recorder: recorder,
	}

	got, err := orchestrator.Process(context.Background(), Event{
		Source: "dashboard", Type: "checkpoint", Reliability: "verified",
	})
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}
	if got.Status != "deferred" || delivery.calls != 0 {
		t.Fatalf("deferred event must not be sent: result=%+v calls=%d", got, delivery.calls)
	}
	if len(recorder.records) != 1 || recorder.records[0].Status != "deferred" {
		t.Fatalf("expected deferred record, got %+v", recorder.records)
	}
}

func TestOrchestratorRejectsUnknownReliabilityValue(t *testing.T) {
	orchestrator := &Orchestrator{}
	_, err := orchestrator.Process(context.Background(), Event{
		Source: "device", Type: "presence", Reliability: "maybe",
	})
	if err == nil {
		t.Fatal("expected invalid reliability to be rejected")
	}
}

func TestOrchestratorSurfacesDeliveryFailure(t *testing.T) {
	delivery := &deliveryStub{err: errors.New("network unavailable")}
	recorder := &recorderStub{}
	orchestrator := &Orchestrator{
		Intake:    intakeStub{},
		Context:   contextStub{},
		Generator: generatorStub{draft: ProactiveDraft{Message: "Ping"}},
		Initiative: initiativeStub{
			result: EvaluationResult{Decision: DecisionDeliver},
		},
		Delivery: delivery,
		Recorder: recorder,
	}

	got, err := orchestrator.Process(context.Background(), Event{
		Source: "dashboard", Type: "checkpoint", Reliability: "verified",
	})
	if err == nil || got.Status != "failed" {
		t.Fatalf("expected surfaced delivery failure, result=%+v err=%v", got, err)
	}
	if len(recorder.records) != 2 || recorder.records[1].Status != "failed" {
		t.Fatalf("expected failed delivery state to be persisted, got %+v", recorder.records)
	}
}
