package audit

import (
	"context"
	"testing"
	"time"
)

type fakeSink struct {
	events []Event
}

func (f *fakeSink) Write(_ context.Context, event Event) error {
	f.events = append(f.events, event)
	return nil
}

func TestRecordWritesEvent(t *testing.T) {
	now := time.Date(2026, 4, 4, 11, 0, 0, 0, time.UTC)
	sink := &fakeSink{}

	service, err := NewService(sink, func() time.Time { return now })
	if err != nil {
		t.Fatalf("NewService returned error: %v", err)
	}

	err = service.Record(
		context.Background(),
		"admin",
		ActionObjectChange,
		"service",
		"123",
		map[string]any{"operation": "create"},
	)
	if err != nil {
		t.Fatalf("Record returned error: %v", err)
	}

	if len(sink.events) != 1 {
		t.Fatalf("expected one event, got %d", len(sink.events))
	}
	if sink.events[0].Action != ActionObjectChange {
		t.Fatalf("expected action %q, got %q", ActionObjectChange, sink.events[0].Action)
	}
}
