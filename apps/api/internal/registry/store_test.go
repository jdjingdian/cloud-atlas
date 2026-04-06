package registry

import (
	"context"
	"testing"
	"time"
)

func TestCreateRelationsAndDetail(t *testing.T) {
	now := time.Date(2026, 4, 4, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore(func() time.Time { return now })

	server, err := store.CreateServer(context.Background(), ServerInput{
		Name:        "home-node-01",
		Environment: "home",
	})
	if err != nil {
		t.Fatalf("CreateServer error: %v", err)
	}

	service, err := store.CreateService(context.Background(), ServiceInput{
		Name: "plex",
	})
	if err != nil {
		t.Fatalf("CreateService error: %v", err)
	}

	instance, err := store.CreateInstance(context.Background(), InstanceInput{
		ServiceID:      service.ID,
		ServerID:       server.ID,
		Name:           "plex-home",
		Environment:    "home",
		RunbookSummary: "compose up -d",
	})
	if err != nil {
		t.Fatalf("CreateInstance error: %v", err)
	}

	_, err = store.CreateEndpoint(context.Background(), EndpointInput{
		InstanceID:  instance.ID,
		Protocol:    "https",
		Host:        "media.example.com",
		PlannedPort: 32400,
	})
	if err != nil {
		t.Fatalf("CreateEndpoint error: %v", err)
	}

	_, err = store.CreateAccessPath(context.Background(), AccessPathInput{
		InstanceID: instance.ID,
		Name:       "tailscale",
		PathType:   "private-network",
		Value:      "100.64.0.10",
	})
	if err != nil {
		t.Fatalf("CreateAccessPath error: %v", err)
	}

	detail, err := store.GetInstanceDetail(context.Background(), instance.ID)
	if err != nil {
		t.Fatalf("GetInstanceDetail error: %v", err)
	}
	if detail.Server.ID != server.ID || detail.Service.ID != service.ID {
		t.Fatal("detail relationships mismatch")
	}
	if len(detail.Endpoints) != 1 || len(detail.AccessPaths) != 1 {
		t.Fatal("expected one endpoint and one access path in detail")
	}
}

func TestSearchByPortAndHost(t *testing.T) {
	store := NewMemoryStore(nil)
	server, _ := store.CreateServer(context.Background(), ServerInput{Name: "cloud-01"})
	service, _ := store.CreateService(context.Background(), ServiceInput{Name: "gitea"})
	instance, _ := store.CreateInstance(context.Background(), InstanceInput{
		ServiceID: service.ID,
		ServerID:  server.ID,
		Name:      "gitea-prod",
	})

	_, _ = store.CreateEndpoint(context.Background(), EndpointInput{
		InstanceID:   instance.ID,
		Protocol:     "https",
		Host:         "git.example.com",
		PlannedPort:  8443,
		ObservedPort: 30443,
	})

	hits, err := store.Search(context.Background(), "8443")
	if err != nil {
		t.Fatalf("Search error: %v", err)
	}
	if len(hits) == 0 {
		t.Fatal("expected at least one search hit for port")
	}
}

func TestCreateInstanceRequiresExistingRelations(t *testing.T) {
	store := NewMemoryStore(nil)

	_, err := store.CreateInstance(context.Background(), InstanceInput{
		ServiceID: 99,
		ServerID:  88,
		Name:      "missing",
	})
	if err == nil {
		t.Fatal("expected relation validation error")
	}
}
