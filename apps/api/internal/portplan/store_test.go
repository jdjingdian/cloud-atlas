package portplan

import (
	"context"
	"testing"

	"cloud-atlas/apps/api/internal/registry"
)

func TestGenerateCandidatesExcludeReservedAndRegistryConflicts(t *testing.T) {
	regStore, targetInstanceID, otherInstanceID := seedRegistryForPortTests(t)
	store := NewMemoryStore(regStore, nil)

	pool, err := store.CreatePool(context.Background(), PortPoolInput{
		Name:        "home-web",
		Environment: "home",
		RangeStart:  8080,
		RangeEnd:    8086,
		Exclusions:  []int{8082},
	})
	if err != nil {
		t.Fatalf("CreatePool returned error: %v", err)
	}
	_, err = store.CreateRule(context.Background(), PortRuleInput{
		PoolID:       pool.ID,
		RuleName:     "atlas-service",
		MatchService: "atlas",
	})
	if err != nil {
		t.Fatalf("CreateRule returned error: %v", err)
	}

	_, err = store.CreateReservation(context.Background(), PortReservationInput{
		PoolID:       pool.ID,
		InstanceID:   otherInstanceID,
		ReservedPort: 8083,
	})
	if err != nil {
		t.Fatalf("CreateReservation returned error: %v", err)
	}

	candidates, err := store.GenerateCandidates(context.Background(), targetInstanceID, 4)
	if err != nil {
		t.Fatalf("GenerateCandidates returned error: %v", err)
	}

	if len(candidates) == 0 {
		t.Fatal("expected generated candidates")
	}
	ports := make([]int, 0, len(candidates))
	for _, candidate := range candidates {
		ports = append(ports, candidate.Port)
	}
	// 8080 is used by another registered endpoint, 8082 is excluded, 8083 is reserved.
	if containsPort(ports, 8080) || containsPort(ports, 8082) || containsPort(ports, 8083) {
		t.Fatalf("expected unavailable ports to be excluded, got %v", ports)
	}
}

func TestCreateReservationMarksConflict(t *testing.T) {
	regStore, targetInstanceID, _ := seedRegistryForPortTests(t)
	store := NewMemoryStore(regStore, nil)

	pool, err := store.CreatePool(context.Background(), PortPoolInput{
		Name:        "home-web",
		Environment: "home",
		RangeStart:  8080,
		RangeEnd:    8090,
	})
	if err != nil {
		t.Fatalf("CreatePool returned error: %v", err)
	}

	reservation, err := store.CreateReservation(context.Background(), PortReservationInput{
		PoolID:       pool.ID,
		InstanceID:   targetInstanceID,
		ReservedPort: 8080,
	})
	if err != nil {
		t.Fatalf("CreateReservation returned error: %v", err)
	}
	if reservation.Status != "conflict" {
		t.Fatalf("expected reservation status conflict, got %q", reservation.Status)
	}
}

func TestGetInstanceStatusIncludesReservedAndConflicts(t *testing.T) {
	regStore, targetInstanceID, otherInstanceID := seedRegistryForPortTests(t)
	store := NewMemoryStore(regStore, nil)

	pool, err := store.CreatePool(context.Background(), PortPoolInput{
		Name:        "home-web",
		Environment: "home",
		RangeStart:  8080,
		RangeEnd:    8090,
	})
	if err != nil {
		t.Fatalf("CreatePool returned error: %v", err)
	}
	_, err = store.CreateReservation(context.Background(), PortReservationInput{
		PoolID:       pool.ID,
		InstanceID:   targetInstanceID,
		ReservedPort: 8085,
	})
	if err != nil {
		t.Fatalf("CreateReservation target returned error: %v", err)
	}
	_, err = store.CreateReservation(context.Background(), PortReservationInput{
		PoolID:       pool.ID,
		InstanceID:   otherInstanceID,
		ReservedPort: 8081,
	})
	if err != nil {
		t.Fatalf("CreateReservation other returned error: %v", err)
	}

	status, err := store.GetInstanceStatus(context.Background(), targetInstanceID)
	if err != nil {
		t.Fatalf("GetInstanceStatus returned error: %v", err)
	}
	if !containsPort(status.PlannedPorts, 8081) {
		t.Fatalf("expected planned port in status, got %v", status.PlannedPorts)
	}
	if !containsPort(status.ReservedPorts, 8085) {
		t.Fatalf("expected reserved port in status, got %v", status.ReservedPorts)
	}
	if !containsPort(status.ConflictingPorts, 8081) {
		t.Fatalf("expected conflicting port in status, got %v", status.ConflictingPorts)
	}
}

func seedRegistryForPortTests(t *testing.T) (*registry.MemoryStore, int64, int64) {
	t.Helper()

	regStore := registry.NewMemoryStore(nil)
	server, err := regStore.CreateServer(context.Background(), registry.ServerInput{
		Name:        "home-node",
		Environment: "home",
		Tags:        []string{"home-group"},
	})
	if err != nil {
		t.Fatalf("CreateServer returned error: %v", err)
	}
	service, err := regStore.CreateService(context.Background(), registry.ServiceInput{
		Name: "atlas",
	})
	if err != nil {
		t.Fatalf("CreateService returned error: %v", err)
	}
	targetInstance, err := regStore.CreateInstance(context.Background(), registry.InstanceInput{
		ServiceID:   service.ID,
		ServerID:    server.ID,
		Name:        "atlas-home",
		Environment: "home",
	})
	if err != nil {
		t.Fatalf("CreateInstance target returned error: %v", err)
	}
	otherInstance, err := regStore.CreateInstance(context.Background(), registry.InstanceInput{
		ServiceID:   service.ID,
		ServerID:    server.ID,
		Name:        "atlas-other",
		Environment: "home",
	})
	if err != nil {
		t.Fatalf("CreateInstance other returned error: %v", err)
	}
	_, err = regStore.CreateEndpoint(context.Background(), registry.EndpointInput{
		InstanceID:  targetInstance.ID,
		Protocol:    "https",
		Host:        "target.example.com",
		PlannedPort: 8081,
	})
	if err != nil {
		t.Fatalf("CreateEndpoint target returned error: %v", err)
	}
	_, err = regStore.CreateEndpoint(context.Background(), registry.EndpointInput{
		InstanceID:  otherInstance.ID,
		Protocol:    "https",
		Host:        "other.example.com",
		PlannedPort: 8080,
	})
	if err != nil {
		t.Fatalf("CreateEndpoint other returned error: %v", err)
	}

	return regStore, targetInstance.ID, otherInstance.ID
}

func containsPort(values []int, target int) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
