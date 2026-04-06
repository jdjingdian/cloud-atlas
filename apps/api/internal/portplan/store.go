package portplan

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"cloud-atlas/apps/api/internal/registry"
)

type PortPool struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Environment string    `json:"environment"`
	RangeStart  int       `json:"rangeStart"`
	RangeEnd    int       `json:"rangeEnd"`
	Exclusions  []int     `json:"exclusions"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type PortRule struct {
	ID               int64     `json:"id"`
	PoolID           int64     `json:"poolId"`
	RuleName         string    `json:"ruleName"`
	MatchService     string    `json:"matchService"`
	MatchServerGroup string    `json:"matchServerGroup"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type PortReservation struct {
	ID           int64     `json:"id"`
	PoolID       int64     `json:"poolId"`
	InstanceID   int64     `json:"instanceId"`
	ReservedPort int       `json:"reservedPort"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type CandidatePort struct {
	PoolID int64 `json:"poolId"`
	Port   int   `json:"port"`
}

type InstancePortStatus struct {
	InstanceID       int64 `json:"instanceId"`
	PlannedPorts     []int `json:"plannedPorts"`
	ReservedPorts    []int `json:"reservedPorts"`
	ConflictingPorts []int `json:"conflictingPorts"`
}

type PortPoolInput struct {
	Name        string `json:"name"`
	Environment string `json:"environment"`
	RangeStart  int    `json:"rangeStart"`
	RangeEnd    int    `json:"rangeEnd"`
	Exclusions  []int  `json:"exclusions"`
}

type PortRuleInput struct {
	PoolID           int64  `json:"poolId"`
	RuleName         string `json:"ruleName"`
	MatchService     string `json:"matchService"`
	MatchServerGroup string `json:"matchServerGroup"`
}

type PortReservationInput struct {
	PoolID       int64 `json:"poolId"`
	InstanceID   int64 `json:"instanceId"`
	ReservedPort int   `json:"reservedPort"`
}

type Store interface {
	CreatePool(ctx context.Context, input PortPoolInput) (PortPool, error)
	ListPools(ctx context.Context) ([]PortPool, error)
	CreateRule(ctx context.Context, input PortRuleInput) (PortRule, error)
	ListRules(ctx context.Context) ([]PortRule, error)
	CreateReservation(ctx context.Context, input PortReservationInput) (PortReservation, error)
	ListReservations(ctx context.Context) ([]PortReservation, error)
	GenerateCandidates(ctx context.Context, instanceID int64, limit int) ([]CandidatePort, error)
	GetInstanceStatus(ctx context.Context, instanceID int64) (InstancePortStatus, error)
}

type MemoryStore struct {
	mu sync.RWMutex

	nextPoolID        int64
	nextRuleID        int64
	nextReservationID int64

	pools        map[int64]PortPool
	rules        map[int64]PortRule
	reservations map[int64]PortReservation

	registry registry.Store
	now      func() time.Time
}

func NewMemoryStore(reg registry.Store, now func() time.Time) *MemoryStore {
	if now == nil {
		now = time.Now
	}
	return &MemoryStore{
		nextPoolID:        1,
		nextRuleID:        1,
		nextReservationID: 1,
		pools:             make(map[int64]PortPool),
		rules:             make(map[int64]PortRule),
		reservations:      make(map[int64]PortReservation),
		registry:          reg,
		now:               now,
	}
}

func (s *MemoryStore) CreatePool(_ context.Context, input PortPoolInput) (PortPool, error) {
	if strings.TrimSpace(input.Name) == "" {
		return PortPool{}, fmt.Errorf("pool name is required")
	}
	if input.RangeStart <= 0 || input.RangeEnd <= 0 || input.RangeStart > input.RangeEnd {
		return PortPool{}, fmt.Errorf("invalid port range")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	pool := PortPool{
		ID:          s.nextPoolID,
		Name:        strings.TrimSpace(input.Name),
		Environment: strings.TrimSpace(input.Environment),
		RangeStart:  input.RangeStart,
		RangeEnd:    input.RangeEnd,
		Exclusions:  uniqueSortedPorts(input.Exclusions),
		CreatedAt:   s.now().UTC(),
		UpdatedAt:   s.now().UTC(),
	}
	s.pools[pool.ID] = pool
	s.nextPoolID++
	return pool, nil
}

func (s *MemoryStore) ListPools(_ context.Context) ([]PortPool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]PortPool, 0, len(s.pools))
	for _, pool := range s.pools {
		result = append(result, pool)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

func (s *MemoryStore) CreateRule(_ context.Context, input PortRuleInput) (PortRule, error) {
	if strings.TrimSpace(input.RuleName) == "" {
		return PortRule{}, fmt.Errorf("rule name is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.pools[input.PoolID]; !ok {
		return PortRule{}, registry.ErrNotFound
	}
	rule := PortRule{
		ID:               s.nextRuleID,
		PoolID:           input.PoolID,
		RuleName:         strings.TrimSpace(input.RuleName),
		MatchService:     strings.TrimSpace(input.MatchService),
		MatchServerGroup: strings.TrimSpace(input.MatchServerGroup),
		CreatedAt:        s.now().UTC(),
		UpdatedAt:        s.now().UTC(),
	}
	s.rules[rule.ID] = rule
	s.nextRuleID++
	return rule, nil
}

func (s *MemoryStore) ListRules(_ context.Context) ([]PortRule, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]PortRule, 0, len(s.rules))
	for _, rule := range s.rules {
		result = append(result, rule)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

func (s *MemoryStore) CreateReservation(ctx context.Context, input PortReservationInput) (PortReservation, error) {
	if input.PoolID <= 0 || input.InstanceID <= 0 {
		return PortReservation{}, fmt.Errorf("poolId and instanceId are required")
	}
	if input.ReservedPort <= 0 {
		return PortReservation{}, fmt.Errorf("reservedPort is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	pool, ok := s.pools[input.PoolID]
	if !ok {
		return PortReservation{}, registry.ErrNotFound
	}
	if input.ReservedPort < pool.RangeStart || input.ReservedPort > pool.RangeEnd {
		return PortReservation{}, fmt.Errorf("reserved port out of pool range")
	}

	status := "reserved"
	if s.isPortUnavailableLocked(ctx, input.ReservedPort, input.InstanceID) {
		status = "conflict"
	}

	reservation := PortReservation{
		ID:           s.nextReservationID,
		PoolID:       input.PoolID,
		InstanceID:   input.InstanceID,
		ReservedPort: input.ReservedPort,
		Status:       status,
		CreatedAt:    s.now().UTC(),
		UpdatedAt:    s.now().UTC(),
	}
	s.reservations[reservation.ID] = reservation
	s.nextReservationID++
	return reservation, nil
}

func (s *MemoryStore) ListReservations(_ context.Context) ([]PortReservation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]PortReservation, 0, len(s.reservations))
	for _, reservation := range s.reservations {
		result = append(result, reservation)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

func (s *MemoryStore) GenerateCandidates(ctx context.Context, instanceID int64, limit int) ([]CandidatePort, error) {
	if instanceID <= 0 {
		return nil, fmt.Errorf("instanceId is required")
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	detail, err := s.registry.GetInstanceDetail(ctx, instanceID)
	if err != nil {
		return nil, err
	}

	poolIDs := s.matchPoolIDs(detail)
	if len(poolIDs) == 0 {
		return []CandidatePort{}, nil
	}

	candidates := make([]CandidatePort, 0, limit)
	for _, poolID := range poolIDs {
		pool := s.pools[poolID]
		exclusion := map[int]bool{}
		for _, excluded := range pool.Exclusions {
			exclusion[excluded] = true
		}

		for port := pool.RangeStart; port <= pool.RangeEnd && len(candidates) < limit; port++ {
			if exclusion[port] {
				continue
			}
			if s.isPortUnavailableLocked(ctx, port, instanceID) {
				continue
			}
			candidates = append(candidates, CandidatePort{PoolID: poolID, Port: port})
		}
	}

	return candidates, nil
}

func (s *MemoryStore) GetInstanceStatus(ctx context.Context, instanceID int64) (InstancePortStatus, error) {
	if instanceID <= 0 {
		return InstancePortStatus{}, fmt.Errorf("instanceId is required")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	detail, err := s.registry.GetInstanceDetail(ctx, instanceID)
	if err != nil {
		return InstancePortStatus{}, err
	}

	plannedSet := map[int]bool{}
	for _, endpoint := range detail.Endpoints {
		if endpoint.PlannedPort > 0 {
			plannedSet[endpoint.PlannedPort] = true
		}
	}

	reservedSet := map[int]bool{}
	for _, reservation := range s.reservations {
		if reservation.InstanceID == instanceID {
			reservedSet[reservation.ReservedPort] = true
		}
	}

	conflictingSet := map[int]bool{}
	for port := range plannedSet {
		if s.isPortUnavailableLocked(ctx, port, instanceID) {
			conflictingSet[port] = true
		}
	}
	for port := range reservedSet {
		if s.isPortUnavailableLocked(ctx, port, instanceID) {
			conflictingSet[port] = true
		}
	}

	return InstancePortStatus{
		InstanceID:       instanceID,
		PlannedPorts:     keysAsSortedSlice(plannedSet),
		ReservedPorts:    keysAsSortedSlice(reservedSet),
		ConflictingPorts: keysAsSortedSlice(conflictingSet),
	}, nil
}

func (s *MemoryStore) matchPoolIDs(detail registry.InstanceDetail) []int64 {
	matched := map[int64]bool{}
	service := strings.ToLower(strings.TrimSpace(detail.Service.Name))
	serverTags := make([]string, 0, len(detail.Server.Tags))
	for _, tag := range detail.Server.Tags {
		serverTags = append(serverTags, strings.ToLower(strings.TrimSpace(tag)))
	}

	for _, rule := range s.rules {
		if !matchesRuleService(rule, service) {
			continue
		}
		if !matchesRuleServerGroup(rule, serverTags) {
			continue
		}
		matched[rule.PoolID] = true
	}

	if len(matched) == 0 {
		environment := strings.ToLower(strings.TrimSpace(detail.Instance.Environment))
		for _, pool := range s.pools {
			if environment == "" || strings.ToLower(strings.TrimSpace(pool.Environment)) == environment {
				matched[pool.ID] = true
			}
		}
	}

	ids := make([]int64, 0, len(matched))
	for poolID := range matched {
		ids = append(ids, poolID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func matchesRuleService(rule PortRule, service string) bool {
	expected := strings.ToLower(strings.TrimSpace(rule.MatchService))
	if expected == "" {
		return true
	}
	return service == expected
}

func matchesRuleServerGroup(rule PortRule, serverTags []string) bool {
	expected := strings.ToLower(strings.TrimSpace(rule.MatchServerGroup))
	if expected == "" {
		return true
	}
	return slices.Contains(serverTags, expected)
}

func (s *MemoryStore) isPortUnavailableLocked(ctx context.Context, port int, instanceID int64) bool {
	if port <= 0 {
		return false
	}
	for _, reservation := range s.reservations {
		if reservation.ReservedPort == port && reservation.InstanceID != instanceID {
			return true
		}
	}
	endpoints, err := s.registry.ListEndpoints(ctx)
	if err != nil {
		return true
	}
	for _, endpoint := range endpoints {
		if endpoint.InstanceID == instanceID {
			continue
		}
		if endpoint.PlannedPort == port || endpoint.ObservedPort == port {
			return true
		}
	}
	return false
}

func keysAsSortedSlice(set map[int]bool) []int {
	ports := make([]int, 0, len(set))
	for port := range set {
		ports = append(ports, port)
	}
	sort.Ints(ports)
	return ports
}

func uniqueSortedPorts(values []int) []int {
	seen := map[string]bool{}
	ports := make([]int, 0, len(values))
	for _, value := range values {
		if value <= 0 {
			continue
		}
		key := strconv.Itoa(value)
		if seen[key] {
			continue
		}
		seen[key] = true
		ports = append(ports, value)
	}
	sort.Ints(ports)
	return ports
}
