package observation

import (
	"context"
	"testing"
	"time"

	"cloud-atlas/apps/api/internal/registry"
)

func TestWriteObservationAndDriftSummary(t *testing.T) {
	now := time.Date(2026, 4, 4, 10, 0, 0, 0, time.UTC)
	regStore, instanceID, endpointID := seedRegistryForObservationTests(t)
	store := NewMemoryStore(regStore, nil, func() time.Time { return now })

	_, err := store.WriteObservation(context.Background(), ObservationInput{
		EndpointID:   endpointID,
		ObservedPort: 9090,
		Status:       "up",
		Source:       "manual",
		CollectedAt:  now,
	})
	if err != nil {
		t.Fatalf("WriteObservation returned error: %v", err)
	}

	summary, err := store.GetInstanceSummary(context.Background(), instanceID)
	if err != nil {
		t.Fatalf("GetInstanceSummary returned error: %v", err)
	}
	if len(summary.Endpoints) != 1 {
		t.Fatalf("expected one endpoint summary, got %d", len(summary.Endpoints))
	}
	if !summary.Endpoints[0].Drift {
		t.Fatalf("expected drift=true when planned and observed ports differ: %#v", summary.Endpoints[0])
	}
	if summary.Endpoints[0].Freshness != "fresh" {
		t.Fatalf("expected freshness=fresh, got %q", summary.Endpoints[0].Freshness)
	}
}

func TestRunHealthChecksWritesObservation(t *testing.T) {
	regStore, _, endpointID := seedRegistryForObservationTests(t)
	store := NewMemoryStore(regStore, func(_ context.Context, _ string) (string, error) {
		return "up", nil
	}, nil)

	_, err := store.CreateHealthCheckTarget(context.Background(), HealthCheckTargetInput{
		EndpointID:      endpointID,
		CheckURL:        "https://atlas.example.com/health",
		IntervalSeconds: 30,
	})
	if err != nil {
		t.Fatalf("CreateHealthCheckTarget returned error: %v", err)
	}

	written, err := store.RunHealthChecks(context.Background())
	if err != nil {
		t.Fatalf("RunHealthChecks returned error: %v", err)
	}
	if len(written) != 1 {
		t.Fatalf("expected one observation from health check, got %d", len(written))
	}
}

func TestCollectorIdentityValidation(t *testing.T) {
	regStore, _, endpointID := seedRegistryForObservationTests(t)
	store := NewMemoryStore(regStore, nil, nil)

	_, err := store.RegisterCollector(context.Background(), CollectorInput{
		CollectorName: "home-agent",
		Token:         "collector-token",
	})
	if err != nil {
		t.Fatalf("RegisterCollector returned error: %v", err)
	}

	_, err = store.IngestCollectorObservation(context.Background(), "home-agent", "bad-token", ObservationInput{
		EndpointID: endpointID,
	})
	if err == nil {
		t.Fatal("expected identity validation error")
	}

	_, err = store.IngestCollectorObservation(context.Background(), "home-agent", "collector-token", ObservationInput{
		EndpointID: endpointID,
		Status:     "up",
	})
	if err != nil {
		t.Fatalf("IngestCollectorObservation returned error: %v", err)
	}
}

func seedRegistryForObservationTests(t *testing.T) (*registry.MemoryStore, int64, int64) {
	t.Helper()

	regStore := registry.NewMemoryStore(nil)
	server, err := regStore.CreateServer(context.Background(), registry.ServerInput{Name: "home-node"})
	if err != nil {
		t.Fatalf("CreateServer error: %v", err)
	}
	service, err := regStore.CreateService(context.Background(), registry.ServiceInput{Name: "atlas"})
	if err != nil {
		t.Fatalf("CreateService error: %v", err)
	}
	instance, err := regStore.CreateInstance(context.Background(), registry.InstanceInput{
		ServiceID:   service.ID,
		ServerID:    server.ID,
		Name:        "atlas-home",
		Environment: "home",
	})
	if err != nil {
		t.Fatalf("CreateInstance error: %v", err)
	}
	endpoint, err := regStore.CreateEndpoint(context.Background(), registry.EndpointInput{
		InstanceID:  instance.ID,
		Protocol:    "https",
		Host:        "atlas.example.com",
		PlannedPort: 8080,
	})
	if err != nil {
		t.Fatalf("CreateEndpoint error: %v", err)
	}
	return regStore, instance.ID, endpoint.ID
}
