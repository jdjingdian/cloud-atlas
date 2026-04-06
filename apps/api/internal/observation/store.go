package observation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"cloud-atlas/apps/api/internal/registry"
)

type Observation struct {
	ID           int64     `json:"id"`
	InstanceID   int64     `json:"instanceId"`
	EndpointID   int64     `json:"endpointId"`
	Status       string    `json:"status"`
	PlannedPort  int       `json:"plannedPort"`
	ObservedPort int       `json:"observedPort"`
	Source       string    `json:"source"`
	CollectedAt  time.Time `json:"collectedAt"`
}

type ObservationInput struct {
	InstanceID   int64     `json:"instanceId"`
	EndpointID   int64     `json:"endpointId"`
	Status       string    `json:"status"`
	ObservedPort int       `json:"observedPort"`
	Source       string    `json:"source"`
	CollectedAt  time.Time `json:"collectedAt"`
}

type HealthCheckTarget struct {
	ID              int64      `json:"id"`
	EndpointID      int64      `json:"endpointId"`
	CheckURL        string     `json:"checkUrl"`
	IntervalSeconds int        `json:"intervalSeconds"`
	Enabled         bool       `json:"enabled"`
	LastCheckedAt   *time.Time `json:"lastCheckedAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

type HealthCheckTargetInput struct {
	EndpointID      int64  `json:"endpointId"`
	CheckURL        string `json:"checkUrl"`
	IntervalSeconds int    `json:"intervalSeconds"`
	Enabled         *bool  `json:"enabled"`
}

type CollectorIdentity struct {
	ID            int64      `json:"id"`
	CollectorName string     `json:"collectorName"`
	TokenHash     string     `json:"-"`
	LastSeenAt    *time.Time `json:"lastSeenAt,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

type CollectorInput struct {
	CollectorName string `json:"collectorName"`
	Token         string `json:"token"`
}

type EndpointStatus struct {
	EndpointID   int64      `json:"endpointId"`
	PlannedPort  int        `json:"plannedPort"`
	ObservedPort int        `json:"observedPort"`
	Source       string     `json:"source"`
	LastObserved *time.Time `json:"lastObservedAt,omitempty"`
	Freshness    string     `json:"freshness"`
	Drift        bool       `json:"drift"`
	Health       string     `json:"health"`
}

type InstanceSummary struct {
	InstanceID int64            `json:"instanceId"`
	Endpoints  []EndpointStatus `json:"endpoints"`
}

type ProbeFunc func(ctx context.Context, checkURL string) (status string, err error)

type Store interface {
	WriteObservation(ctx context.Context, input ObservationInput) (Observation, error)
	ListObservations(ctx context.Context, instanceID int64) ([]Observation, error)
	CreateHealthCheckTarget(ctx context.Context, input HealthCheckTargetInput) (HealthCheckTarget, error)
	ListHealthCheckTargets(ctx context.Context) ([]HealthCheckTarget, error)
	RunHealthChecks(ctx context.Context) ([]Observation, error)
	RegisterCollector(ctx context.Context, input CollectorInput) (CollectorIdentity, error)
	IngestCollectorObservation(ctx context.Context, collectorName, token string, input ObservationInput) (Observation, error)
	GetInstanceSummary(ctx context.Context, instanceID int64) (InstanceSummary, error)
}

type MemoryStore struct {
	mu sync.RWMutex

	nextObservationID int64
	nextTargetID      int64
	nextCollectorID   int64

	observations map[int64]Observation
	targets      map[int64]HealthCheckTarget
	collectors   map[string]CollectorIdentity

	registry registry.Store
	probe    ProbeFunc
	now      func() time.Time
}

func NewMemoryStore(reg registry.Store, probe ProbeFunc, now func() time.Time) *MemoryStore {
	if now == nil {
		now = time.Now
	}
	if probe == nil {
		probe = func(_ context.Context, checkURL string) (string, error) {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(checkURL)), "http://") || strings.HasPrefix(strings.ToLower(strings.TrimSpace(checkURL)), "https://") {
				return "up", nil
			}
			return "down", nil
		}
	}
	return &MemoryStore{
		nextObservationID: 1,
		nextTargetID:      1,
		nextCollectorID:   1,
		observations:      make(map[int64]Observation),
		targets:           make(map[int64]HealthCheckTarget),
		collectors:        make(map[string]CollectorIdentity),
		registry:          reg,
		probe:             probe,
		now:               now,
	}
}

func (s *MemoryStore) WriteObservation(ctx context.Context, input ObservationInput) (Observation, error) {
	if input.EndpointID <= 0 {
		return Observation{}, fmt.Errorf("endpointId is required")
	}
	endpoint, err := s.registry.GetEndpoint(ctx, input.EndpointID)
	if err != nil {
		return Observation{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	collectedAt := input.CollectedAt.UTC()
	if collectedAt.IsZero() {
		collectedAt = s.now().UTC()
	}
	observation := Observation{
		ID:           s.nextObservationID,
		InstanceID:   endpoint.InstanceID,
		EndpointID:   input.EndpointID,
		Status:       defaultStatus(input.Status),
		PlannedPort:  endpoint.PlannedPort,
		ObservedPort: defaultObservedPort(input.ObservedPort, endpoint),
		Source:       defaultSource(input.Source),
		CollectedAt:  collectedAt,
	}
	s.observations[observation.ID] = observation
	s.nextObservationID++
	return observation, nil
}

func (s *MemoryStore) ListObservations(_ context.Context, instanceID int64) ([]Observation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]Observation, 0)
	for _, observation := range s.observations {
		if instanceID <= 0 || observation.InstanceID == instanceID {
			result = append(result, observation)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CollectedAt.After(result[j].CollectedAt) })
	return result, nil
}

func (s *MemoryStore) CreateHealthCheckTarget(ctx context.Context, input HealthCheckTargetInput) (HealthCheckTarget, error) {
	if input.EndpointID <= 0 {
		return HealthCheckTarget{}, fmt.Errorf("endpointId is required")
	}
	if strings.TrimSpace(input.CheckURL) == "" {
		return HealthCheckTarget{}, fmt.Errorf("checkUrl is required")
	}
	if _, err := s.registry.GetEndpoint(ctx, input.EndpointID); err != nil {
		return HealthCheckTarget{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	target := HealthCheckTarget{
		ID:              s.nextTargetID,
		EndpointID:      input.EndpointID,
		CheckURL:        strings.TrimSpace(input.CheckURL),
		IntervalSeconds: defaultInterval(input.IntervalSeconds),
		Enabled:         enabled,
		CreatedAt:       s.now().UTC(),
		UpdatedAt:       s.now().UTC(),
	}
	s.targets[target.ID] = target
	s.nextTargetID++
	return target, nil
}

func (s *MemoryStore) ListHealthCheckTargets(_ context.Context) ([]HealthCheckTarget, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]HealthCheckTarget, 0, len(s.targets))
	for _, target := range s.targets {
		result = append(result, target)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

func (s *MemoryStore) RunHealthChecks(ctx context.Context) ([]Observation, error) {
	targets, err := s.ListHealthCheckTargets(ctx)
	if err != nil {
		return nil, err
	}

	written := make([]Observation, 0)
	for _, target := range targets {
		if !target.Enabled {
			continue
		}

		status, probeErr := s.probe(ctx, target.CheckURL)
		if probeErr != nil {
			status = "down"
		}
		observation, writeErr := s.WriteObservation(ctx, ObservationInput{
			EndpointID: target.EndpointID,
			Status:     status,
			Source:     "health-check",
		})
		if writeErr != nil {
			return nil, writeErr
		}
		written = append(written, observation)

		s.mu.Lock()
		current := s.targets[target.ID]
		now := s.now().UTC()
		current.LastCheckedAt = &now
		current.UpdatedAt = now
		s.targets[target.ID] = current
		s.mu.Unlock()
	}

	return written, nil
}

func (s *MemoryStore) RegisterCollector(_ context.Context, input CollectorInput) (CollectorIdentity, error) {
	name := strings.TrimSpace(input.CollectorName)
	token := strings.TrimSpace(input.Token)
	if name == "" || token == "" {
		return CollectorIdentity{}, fmt.Errorf("collectorName and token are required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now().UTC()
	identity := CollectorIdentity{
		ID:            s.nextCollectorID,
		CollectorName: name,
		TokenHash:     hashToken(token),
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	s.collectors[strings.ToLower(name)] = identity
	s.nextCollectorID++
	return identity, nil
}

func (s *MemoryStore) IngestCollectorObservation(ctx context.Context, collectorName, token string, input ObservationInput) (Observation, error) {
	name := strings.ToLower(strings.TrimSpace(collectorName))
	if name == "" || strings.TrimSpace(token) == "" {
		return Observation{}, fmt.Errorf("collector name/token are required")
	}

	s.mu.Lock()
	collector, ok := s.collectors[name]
	if !ok || collector.TokenHash != hashToken(token) {
		s.mu.Unlock()
		return Observation{}, fmt.Errorf("collector identity validation failed")
	}
	now := s.now().UTC()
	collector.LastSeenAt = &now
	collector.UpdatedAt = now
	s.collectors[name] = collector
	s.mu.Unlock()

	input.Source = fmt.Sprintf("collector:%s", collector.CollectorName)
	return s.WriteObservation(ctx, input)
}

func (s *MemoryStore) GetInstanceSummary(ctx context.Context, instanceID int64) (InstanceSummary, error) {
	if instanceID <= 0 {
		return InstanceSummary{}, fmt.Errorf("instanceId is required")
	}
	detail, err := s.registry.GetInstanceDetail(ctx, instanceID)
	if err != nil {
		return InstanceSummary{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	latestByEndpoint := map[int64]Observation{}
	for _, obs := range s.observations {
		if obs.InstanceID != instanceID {
			continue
		}
		current, ok := latestByEndpoint[obs.EndpointID]
		if !ok || obs.CollectedAt.After(current.CollectedAt) {
			latestByEndpoint[obs.EndpointID] = obs
		}
	}

	now := s.now().UTC()
	statuses := make([]EndpointStatus, 0, len(detail.Endpoints))
	for _, endpoint := range detail.Endpoints {
		latest, ok := latestByEndpoint[endpoint.ID]
		status := EndpointStatus{
			EndpointID:   endpoint.ID,
			PlannedPort:  endpoint.PlannedPort,
			ObservedPort: endpoint.ObservedPort,
			Source:       "registry",
			Freshness:    "unknown",
			Drift:        endpoint.PlannedPort > 0 && endpoint.ObservedPort > 0 && endpoint.PlannedPort != endpoint.ObservedPort,
			Health:       "unknown",
		}
		if ok {
			status.ObservedPort = latest.ObservedPort
			status.Source = latest.Source
			status.LastObserved = &latest.CollectedAt
			status.Freshness = freshness(now, latest.CollectedAt)
			status.Drift = latest.PlannedPort > 0 && latest.ObservedPort > 0 && latest.PlannedPort != latest.ObservedPort
			status.Health = latest.Status
		}
		statuses = append(statuses, status)
	}
	sort.Slice(statuses, func(i, j int) bool { return statuses[i].EndpointID < statuses[j].EndpointID })
	return InstanceSummary{
		InstanceID: instanceID,
		Endpoints:  statuses,
	}, nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func defaultStatus(value string) string {
	if strings.TrimSpace(value) == "" {
		return "up"
	}
	return strings.ToLower(strings.TrimSpace(value))
}

func defaultSource(value string) string {
	if strings.TrimSpace(value) == "" {
		return "manual"
	}
	return strings.TrimSpace(value)
}

func defaultObservedPort(observedPort int, endpoint registry.Endpoint) int {
	if observedPort > 0 {
		return observedPort
	}
	if endpoint.ObservedPort > 0 {
		return endpoint.ObservedPort
	}
	return endpoint.PlannedPort
}

func defaultInterval(value int) int {
	if value <= 0 {
		return 60
	}
	return value
}

func freshness(now time.Time, observedAt time.Time) string {
	if now.Sub(observedAt) <= 10*time.Minute {
		return "fresh"
	}
	return "stale"
}
