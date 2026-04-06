package launchpad

import (
	"context"
	"testing"
	"time"

	"cloud-atlas/apps/api/internal/registry"
)

func TestCreateItemOnlyAllowsHTTPEndpoint(t *testing.T) {
	regStore, endpointID := seedRegistryWithEndpoint(t, "tcp")
	store := NewMemoryStore(regStore, nil)

	_, err := store.CreateItem(context.Background(), CreateItemInput{
		EndpointID: endpointID,
		Title:      "SSH",
		Visibility: "public",
	})
	if err == nil {
		t.Fatal("expected validation error for non-http endpoint")
	}
}

func TestListItemsByView(t *testing.T) {
	now := time.Date(2026, 4, 4, 13, 0, 0, 0, time.UTC)
	regStore, endpointID := seedRegistryWithEndpoint(t, "https")
	store := NewMemoryStore(regStore, func() time.Time { return now })

	_, err := store.CreateItem(context.Background(), CreateItemInput{
		EndpointID: endpointID,
		Title:      "Public Card",
		Visibility: "public",
		SortOrder:  10,
	})
	if err != nil {
		t.Fatalf("CreateItem public returned error: %v", err)
	}

	_, err = store.CreateItem(context.Background(), CreateItemInput{
		EndpointID: endpointID,
		Title:      "Admin Card",
		Visibility: "admin-only",
		SortOrder:  20,
	})
	if err != nil {
		t.Fatalf("CreateItem admin returned error: %v", err)
	}

	disabled := false
	_, err = store.CreateItem(context.Background(), CreateItemInput{
		EndpointID: endpointID,
		Title:      "Disabled Card",
		Visibility: "public",
		SortOrder:  30,
		Enabled:    &disabled,
	})
	if err != nil {
		t.Fatalf("CreateItem disabled returned error: %v", err)
	}

	publicItems, err := store.ListItems(context.Background(), ViewPublic)
	if err != nil {
		t.Fatalf("ListItems public returned error: %v", err)
	}
	if len(publicItems) != 1 || publicItems[0].Title != "Public Card" {
		t.Fatalf("expected only enabled public item, got %#v", publicItems)
	}

	adminItems, err := store.ListItems(context.Background(), ViewAdmin)
	if err != nil {
		t.Fatalf("ListItems admin returned error: %v", err)
	}
	if len(adminItems) != 2 {
		t.Fatalf("expected 2 enabled items for admin, got %d", len(adminItems))
	}

	allItems, err := store.ListItems(context.Background(), ViewManage)
	if err != nil {
		t.Fatalf("ListItems manage returned error: %v", err)
	}
	if len(allItems) != 3 {
		t.Fatalf("expected all items in manage mode, got %d", len(allItems))
	}
}

func seedRegistryWithEndpoint(t *testing.T, protocol string) (*registry.MemoryStore, int64) {
	t.Helper()

	regStore := registry.NewMemoryStore(nil)
	server, err := regStore.CreateServer(context.Background(), registry.ServerInput{
		Name: "home-node",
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
	instance, err := regStore.CreateInstance(context.Background(), registry.InstanceInput{
		ServiceID: service.ID,
		ServerID:  server.ID,
		Name:      "atlas-home",
	})
	if err != nil {
		t.Fatalf("CreateInstance returned error: %v", err)
	}
	endpoint, err := regStore.CreateEndpoint(context.Background(), registry.EndpointInput{
		InstanceID:  instance.ID,
		Protocol:    protocol,
		Host:        "atlas.example.com",
		PlannedPort: 443,
	})
	if err != nil {
		t.Fatalf("CreateEndpoint returned error: %v", err)
	}
	return regStore, endpoint.ID
}
