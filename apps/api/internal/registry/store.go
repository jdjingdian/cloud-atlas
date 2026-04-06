package registry

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotFound = errors.New("registry resource not found")
)

type Server struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Provider    string    `json:"provider"`
	Region      string    `json:"region"`
	PrivateIP   string    `json:"privateIp"`
	PublicIP    string    `json:"publicIp"`
	Environment string    `json:"environment"`
	Tags        []string  `json:"tags"`
	CreatedAt   time.Time `json:"createdAt"`
}

type Service struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Owner       string    `json:"owner"`
	Tags        []string  `json:"tags"`
	CreatedAt   time.Time `json:"createdAt"`
}

type Instance struct {
	ID             int64      `json:"id"`
	ServiceID      int64      `json:"serviceId"`
	ServerID       int64      `json:"serverId"`
	Name           string     `json:"name"`
	Environment    string     `json:"environment"`
	RunbookSummary string     `json:"runbookSummary"`
	SourceType     string     `json:"sourceType"`
	LastVerifiedAt *time.Time `json:"lastVerifiedAt,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
}

type Endpoint struct {
	ID             int64      `json:"id"`
	InstanceID     int64      `json:"instanceId"`
	Protocol       string     `json:"protocol"`
	Host           string     `json:"host"`
	PlannedPort    int        `json:"plannedPort"`
	ObservedPort   int        `json:"observedPort"`
	PublicURL      string     `json:"publicUrl"`
	SourceType     string     `json:"sourceType"`
	LastVerifiedAt *time.Time `json:"lastVerifiedAt,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
}

type AccessPath struct {
	ID         int64     `json:"id"`
	InstanceID int64     `json:"instanceId"`
	Name       string    `json:"name"`
	PathType   string    `json:"pathType"`
	Value      string    `json:"value"`
	CreatedAt  time.Time `json:"createdAt"`
}

type ServerInput struct {
	Name        string   `json:"name"`
	Provider    string   `json:"provider"`
	Region      string   `json:"region"`
	PrivateIP   string   `json:"privateIp"`
	PublicIP    string   `json:"publicIp"`
	Environment string   `json:"environment"`
	Tags        []string `json:"tags"`
}

type ServiceInput struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Owner       string   `json:"owner"`
	Tags        []string `json:"tags"`
}

type InstanceInput struct {
	ServiceID      int64   `json:"serviceId"`
	ServerID       int64   `json:"serverId"`
	Name           string  `json:"name"`
	Environment    string  `json:"environment"`
	RunbookSummary string  `json:"runbookSummary"`
	SourceType     string  `json:"sourceType"`
	LastVerifiedAt *string `json:"lastVerifiedAt"`
}

type EndpointInput struct {
	InstanceID     int64   `json:"instanceId"`
	Protocol       string  `json:"protocol"`
	Host           string  `json:"host"`
	PlannedPort    int     `json:"plannedPort"`
	ObservedPort   int     `json:"observedPort"`
	PublicURL      string  `json:"publicUrl"`
	SourceType     string  `json:"sourceType"`
	LastVerifiedAt *string `json:"lastVerifiedAt"`
}

type AccessPathInput struct {
	InstanceID int64  `json:"instanceId"`
	Name       string `json:"name"`
	PathType   string `json:"pathType"`
	Value      string `json:"value"`
}

type SearchHit struct {
	Kind    string `json:"kind"`
	ID      int64  `json:"id"`
	Label   string `json:"label"`
	Context string `json:"context"`
}

type InstanceDetail struct {
	Instance    Instance       `json:"instance"`
	Server      Server         `json:"server"`
	Service     Service        `json:"service"`
	Endpoints   []Endpoint     `json:"endpoints"`
	AccessPaths []AccessPath   `json:"accessPaths"`
	Meta        map[string]any `json:"meta"`
}

type Store interface {
	CreateServer(ctx context.Context, input ServerInput) (Server, error)
	CreateService(ctx context.Context, input ServiceInput) (Service, error)
	CreateInstance(ctx context.Context, input InstanceInput) (Instance, error)
	CreateEndpoint(ctx context.Context, input EndpointInput) (Endpoint, error)
	CreateAccessPath(ctx context.Context, input AccessPathInput) (AccessPath, error)
	GetEndpoint(ctx context.Context, endpointID int64) (Endpoint, error)
	ListEndpoints(ctx context.Context) ([]Endpoint, error)
	Search(ctx context.Context, query string) ([]SearchHit, error)
	GetInstanceDetail(ctx context.Context, instanceID int64) (InstanceDetail, error)
}

type MemoryStore struct {
	mu sync.RWMutex

	nextServerID     int64
	nextServiceID    int64
	nextInstanceID   int64
	nextEndpointID   int64
	nextAccessPathID int64

	servers     map[int64]Server
	services    map[int64]Service
	instances   map[int64]Instance
	endpoints   map[int64]Endpoint
	accessPaths map[int64]AccessPath

	now func() time.Time
}

func NewMemoryStore(now func() time.Time) *MemoryStore {
	if now == nil {
		now = time.Now
	}

	return &MemoryStore{
		servers:          make(map[int64]Server),
		services:         make(map[int64]Service),
		instances:        make(map[int64]Instance),
		endpoints:        make(map[int64]Endpoint),
		accessPaths:      make(map[int64]AccessPath),
		nextServerID:     1,
		nextServiceID:    1,
		nextInstanceID:   1,
		nextEndpointID:   1,
		nextAccessPathID: 1,
		now:              now,
	}
}

func (s *MemoryStore) CreateServer(_ context.Context, input ServerInput) (Server, error) {
	if strings.TrimSpace(input.Name) == "" {
		return Server{}, fmt.Errorf("server name is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	server := Server{
		ID:          s.nextServerID,
		Name:        input.Name,
		Provider:    input.Provider,
		Region:      input.Region,
		PrivateIP:   input.PrivateIP,
		PublicIP:    input.PublicIP,
		Environment: input.Environment,
		Tags:        append([]string{}, input.Tags...),
		CreatedAt:   s.now().UTC(),
	}
	s.nextServerID++
	s.servers[server.ID] = server
	return server, nil
}

func (s *MemoryStore) CreateService(_ context.Context, input ServiceInput) (Service, error) {
	if strings.TrimSpace(input.Name) == "" {
		return Service{}, fmt.Errorf("service name is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	service := Service{
		ID:          s.nextServiceID,
		Name:        input.Name,
		Description: input.Description,
		Owner:       input.Owner,
		Tags:        append([]string{}, input.Tags...),
		CreatedAt:   s.now().UTC(),
	}
	s.nextServiceID++
	s.services[service.ID] = service
	return service, nil
}

func (s *MemoryStore) CreateInstance(_ context.Context, input InstanceInput) (Instance, error) {
	if input.ServiceID <= 0 || input.ServerID <= 0 {
		return Instance{}, fmt.Errorf("serviceId and serverId are required")
	}
	if strings.TrimSpace(input.Name) == "" {
		return Instance{}, fmt.Errorf("instance name is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.services[input.ServiceID]; !ok {
		return Instance{}, ErrNotFound
	}
	if _, ok := s.servers[input.ServerID]; !ok {
		return Instance{}, ErrNotFound
	}

	instance := Instance{
		ID:             s.nextInstanceID,
		ServiceID:      input.ServiceID,
		ServerID:       input.ServerID,
		Name:           input.Name,
		Environment:    input.Environment,
		RunbookSummary: input.RunbookSummary,
		SourceType:     defaultSource(input.SourceType),
		CreatedAt:      s.now().UTC(),
	}
	instance.LastVerifiedAt = parseOptionalTime(input.LastVerifiedAt)
	s.nextInstanceID++
	s.instances[instance.ID] = instance
	return instance, nil
}

func (s *MemoryStore) CreateEndpoint(_ context.Context, input EndpointInput) (Endpoint, error) {
	if input.InstanceID <= 0 {
		return Endpoint{}, fmt.Errorf("instanceId is required")
	}
	if strings.TrimSpace(input.Protocol) == "" || strings.TrimSpace(input.Host) == "" {
		return Endpoint{}, fmt.Errorf("protocol and host are required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.instances[input.InstanceID]; !ok {
		return Endpoint{}, ErrNotFound
	}

	endpoint := Endpoint{
		ID:           s.nextEndpointID,
		InstanceID:   input.InstanceID,
		Protocol:     strings.ToLower(input.Protocol),
		Host:         input.Host,
		PlannedPort:  input.PlannedPort,
		ObservedPort: input.ObservedPort,
		PublicURL:    input.PublicURL,
		SourceType:   defaultSource(input.SourceType),
		CreatedAt:    s.now().UTC(),
	}
	endpoint.LastVerifiedAt = parseOptionalTime(input.LastVerifiedAt)
	s.nextEndpointID++
	s.endpoints[endpoint.ID] = endpoint
	return endpoint, nil
}

func (s *MemoryStore) CreateAccessPath(_ context.Context, input AccessPathInput) (AccessPath, error) {
	if input.InstanceID <= 0 {
		return AccessPath{}, fmt.Errorf("instanceId is required")
	}
	if strings.TrimSpace(input.Name) == "" || strings.TrimSpace(input.PathType) == "" || strings.TrimSpace(input.Value) == "" {
		return AccessPath{}, fmt.Errorf("name, pathType and value are required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.instances[input.InstanceID]; !ok {
		return AccessPath{}, ErrNotFound
	}

	accessPath := AccessPath{
		ID:         s.nextAccessPathID,
		InstanceID: input.InstanceID,
		Name:       input.Name,
		PathType:   input.PathType,
		Value:      input.Value,
		CreatedAt:  s.now().UTC(),
	}
	s.nextAccessPathID++
	s.accessPaths[accessPath.ID] = accessPath
	return accessPath, nil
}

func (s *MemoryStore) GetEndpoint(_ context.Context, endpointID int64) (Endpoint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	endpoint, ok := s.endpoints[endpointID]
	if !ok {
		return Endpoint{}, ErrNotFound
	}
	return endpoint, nil
}

func (s *MemoryStore) ListEndpoints(_ context.Context) ([]Endpoint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]Endpoint, 0, len(s.endpoints))
	for _, endpoint := range s.endpoints {
		result = append(result, endpoint)
	}
	return result, nil
}

func (s *MemoryStore) Search(_ context.Context, query string) ([]SearchHit, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return []SearchHit{}, nil
	}

	hits := make([]SearchHit, 0)
	for _, server := range s.servers {
		if containsAny(q, server.Name, server.PrivateIP, server.PublicIP, strings.Join(server.Tags, ",")) {
			hits = append(hits, SearchHit{
				Kind:    "server",
				ID:      server.ID,
				Label:   server.Name,
				Context: server.Environment,
			})
		}
	}
	for _, service := range s.services {
		if containsAny(q, service.Name, service.Description, service.Owner, strings.Join(service.Tags, ",")) {
			hits = append(hits, SearchHit{
				Kind:    "service",
				ID:      service.ID,
				Label:   service.Name,
				Context: service.Description,
			})
		}
	}
	for _, instance := range s.instances {
		if containsAny(q, instance.Name, instance.Environment, instance.RunbookSummary, instance.SourceType) {
			hits = append(hits, SearchHit{
				Kind:    "instance",
				ID:      instance.ID,
				Label:   instance.Name,
				Context: instance.Environment,
			})
		}
	}
	for _, endpoint := range s.endpoints {
		ports := []string{
			strconv.Itoa(endpoint.PlannedPort),
			strconv.Itoa(endpoint.ObservedPort),
		}
		if containsAny(q, endpoint.Host, endpoint.PublicURL, endpoint.Protocol, strings.Join(ports, ",")) {
			hits = append(hits, SearchHit{
				Kind:    "endpoint",
				ID:      endpoint.ID,
				Label:   endpoint.Host,
				Context: fmt.Sprintf("%s/%d", endpoint.Protocol, endpoint.PlannedPort),
			})
		}
	}

	return hits, nil
}

func (s *MemoryStore) GetInstanceDetail(_ context.Context, instanceID int64) (InstanceDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	instance, ok := s.instances[instanceID]
	if !ok {
		return InstanceDetail{}, ErrNotFound
	}
	service, ok := s.services[instance.ServiceID]
	if !ok {
		return InstanceDetail{}, ErrNotFound
	}
	server, ok := s.servers[instance.ServerID]
	if !ok {
		return InstanceDetail{}, ErrNotFound
	}

	endpoints := make([]Endpoint, 0)
	for _, endpoint := range s.endpoints {
		if endpoint.InstanceID == instance.ID {
			endpoints = append(endpoints, endpoint)
		}
	}

	paths := make([]AccessPath, 0)
	for _, path := range s.accessPaths {
		if path.InstanceID == instance.ID {
			paths = append(paths, path)
		}
	}

	return InstanceDetail{
		Instance:    instance,
		Service:     service,
		Server:      server,
		Endpoints:   endpoints,
		AccessPaths: paths,
		Meta: map[string]any{
			"sourceType":     instance.SourceType,
			"lastVerifiedAt": instance.LastVerifiedAt,
		},
	}, nil
}

func defaultSource(source string) string {
	if strings.TrimSpace(source) == "" {
		return "manual"
	}
	return source
}

func parseOptionalTime(value *string) *time.Time {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339, trimmed)
	if err != nil {
		return nil
	}
	return &parsed
}

func containsAny(query string, candidates ...string) bool {
	for _, candidate := range candidates {
		if strings.Contains(strings.ToLower(candidate), query) {
			return true
		}
	}
	return false
}
