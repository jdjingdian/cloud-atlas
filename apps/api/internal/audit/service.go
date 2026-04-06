package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

const (
	ActionLoginSuccess = "login.success"
	ActionLoginFailure = "login.failure"
	ActionObjectChange = "object.change"
	ActionSecretReveal = "secret.reveal"
)

type Event struct {
	Actor        string          `json:"actor"`
	Action       string          `json:"action"`
	ResourceType string          `json:"resourceType"`
	ResourceID   string          `json:"resourceId"`
	Details      json.RawMessage `json:"details"`
	CreatedAt    time.Time       `json:"createdAt"`
}

type Sink interface {
	Write(ctx context.Context, event Event) error
}

type Service struct {
	sink Sink
	now  func() time.Time
}

func NewService(sink Sink, now func() time.Time) (*Service, error) {
	if sink == nil {
		return nil, fmt.Errorf("audit sink is required")
	}
	if now == nil {
		now = time.Now
	}
	return &Service{sink: sink, now: now}, nil
}

func (s *Service) Record(
	ctx context.Context,
	actor, action, resourceType, resourceID string,
	details any,
) error {
	if action == "" {
		return fmt.Errorf("action is required")
	}

	payload := []byte("{}")
	if details != nil {
		marshaled, err := json.Marshal(details)
		if err != nil {
			return fmt.Errorf("marshal details: %w", err)
		}
		payload = marshaled
	}

	return s.sink.Write(ctx, Event{
		Actor:        actor,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Details:      payload,
		CreatedAt:    s.now().UTC(),
	})
}
