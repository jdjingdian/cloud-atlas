package bootstrap

import (
	"context"
	"testing"
	"time"
)

type fakeAdminStore struct {
	exists bool
	record AdminRecord
}

func (f *fakeAdminStore) HasAnyAdmin(context.Context) (bool, error) {
	return f.exists, nil
}

func (f *fakeAdminStore) CreateAdmin(_ context.Context, record AdminRecord) error {
	f.record = record
	f.exists = true
	return nil
}

func TestEnsureAdminCreatesRecordWhenMissing(t *testing.T) {
	store := &fakeAdminStore{}
	now := time.Date(2026, 4, 4, 12, 0, 0, 0, time.UTC)

	created, err := EnsureAdmin(
		context.Background(),
		store,
		BootstrapInput{Username: "admin", Password: "pass"},
		func() time.Time { return now },
	)
	if err != nil {
		t.Fatalf("EnsureAdmin returned error: %v", err)
	}
	if !created {
		t.Fatal("expected admin to be created")
	}
	if store.record.Username != "admin" {
		t.Fatalf("expected username admin, got %q", store.record.Username)
	}
	if store.record.CreatedAt != now {
		t.Fatalf("expected creation time %v, got %v", now, store.record.CreatedAt)
	}
}

func TestEnsureAdminSkipsWhenExisting(t *testing.T) {
	store := &fakeAdminStore{exists: true}

	created, err := EnsureAdmin(
		context.Background(),
		store,
		BootstrapInput{Username: "admin", Password: "pass"},
		nil,
	)
	if err != nil {
		t.Fatalf("EnsureAdmin returned error: %v", err)
	}
	if created {
		t.Fatal("expected bootstrap to be skipped")
	}
}
