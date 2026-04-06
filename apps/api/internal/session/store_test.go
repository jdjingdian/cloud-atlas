package session

import (
	"testing"
	"time"
)

func TestCreateAndValidateSession(t *testing.T) {
	current := time.Date(2026, 4, 4, 10, 0, 0, 0, time.UTC)
	store := NewStore(func() time.Time { return current })

	token, err := store.Create("admin", time.Hour)
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	username, ok := store.Validate(token)
	if !ok {
		t.Fatal("expected token to be valid")
	}
	if username != "admin" {
		t.Fatalf("expected username admin, got %q", username)
	}
}

func TestSessionExpires(t *testing.T) {
	current := time.Date(2026, 4, 4, 10, 0, 0, 0, time.UTC)
	store := NewStore(func() time.Time { return current })

	token, err := store.Create("admin", time.Minute)
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	current = current.Add(2 * time.Minute)
	_, ok := store.Validate(token)
	if ok {
		t.Fatal("expected token to be expired")
	}
}
