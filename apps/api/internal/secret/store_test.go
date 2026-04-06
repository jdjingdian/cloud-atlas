package secret

import (
	"context"
	"testing"
)

var testMasterKey = []byte("0123456789abcdef0123456789abcdef")

func TestCreateListAndRevealSecret(t *testing.T) {
	store := NewMemoryStore(testMasterKey, nil)

	meta, err := store.Create(context.Background(), CreateInput{
		ScopeType: "instance",
		ScopeID:   1,
		Name:      "db-password",
		Purpose:   "postgres login",
		Value:     "super-secret",
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	metas, err := store.ListMetadata(context.Background())
	if err != nil {
		t.Fatalf("ListMetadata returned error: %v", err)
	}
	if len(metas) != 1 {
		t.Fatalf("expected one metadata item, got %d", len(metas))
	}
	if metas[0].Name != "db-password" {
		t.Fatalf("unexpected metadata content: %#v", metas[0])
	}

	value, err := store.Reveal(context.Background(), meta.ID, true)
	if err != nil {
		t.Fatalf("Reveal returned error: %v", err)
	}
	if value != "super-secret" {
		t.Fatalf("expected decrypted secret value, got %q", value)
	}
}

func TestRevealRequiresExplicitConfirm(t *testing.T) {
	store := NewMemoryStore(testMasterKey, nil)
	meta, err := store.Create(context.Background(), CreateInput{
		ScopeType: "instance",
		ScopeID:   1,
		Name:      "token",
		Value:     "top-secret-token",
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	_, err = store.Reveal(context.Background(), meta.ID, false)
	if err == nil {
		t.Fatal("expected explicit confirm validation error")
	}

	_, err = store.Copy(context.Background(), meta.ID, false)
	if err == nil {
		t.Fatal("expected explicit confirm validation error on copy")
	}
}

func TestUpdateSecretReencryptsValue(t *testing.T) {
	store := NewMemoryStore(testMasterKey, nil)
	meta, err := store.Create(context.Background(), CreateInput{
		ScopeType: "instance",
		ScopeID:   1,
		Name:      "token",
		Value:     "token-v1",
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	updatedValue := "token-v2"
	_, err = store.Update(context.Background(), meta.ID, UpdateInput{
		Value: &updatedValue,
	})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}

	value, err := store.Reveal(context.Background(), meta.ID, true)
	if err != nil {
		t.Fatalf("Reveal returned error: %v", err)
	}
	if value != "token-v2" {
		t.Fatalf("expected updated value token-v2, got %q", value)
	}
}
