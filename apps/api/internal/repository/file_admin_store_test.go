package repository

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"cloud-atlas/apps/api/internal/bootstrap"
)

func TestFileAdminStoreCreateAndHasAny(t *testing.T) {
	path := filepath.Join(t.TempDir(), "admin.json")
	store := NewFileAdminStore(path)

	exists, err := store.HasAnyAdmin(context.Background())
	if err != nil {
		t.Fatalf("HasAnyAdmin returned error: %v", err)
	}
	if exists {
		t.Fatal("expected no admin before create")
	}

	err = store.CreateAdmin(context.Background(), bootstrap.AdminRecord{
		Username:     "admin",
		PasswordHash: "hash",
		CreatedAt:    time.Now(),
	})
	if err != nil {
		t.Fatalf("CreateAdmin returned error: %v", err)
	}

	exists, err = store.HasAnyAdmin(context.Background())
	if err != nil {
		t.Fatalf("HasAnyAdmin returned error: %v", err)
	}
	if !exists {
		t.Fatal("expected admin after create")
	}

	record, err := store.LoadAdmin(context.Background())
	if err != nil {
		t.Fatalf("LoadAdmin returned error: %v", err)
	}
	if record.Username != "admin" {
		t.Fatalf("expected admin username, got %q", record.Username)
	}
}
