package auth

import "testing"

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("cloud-atlas-pass")
	if err != nil {
		t.Fatalf("HashPassword returned error: %v", err)
	}

	if !VerifyPassword("cloud-atlas-pass", hash) {
		t.Fatal("expected password to match")
	}
	if VerifyPassword("wrong-pass", hash) {
		t.Fatal("expected password mismatch")
	}
}

func TestHashPasswordRejectsEmpty(t *testing.T) {
	_, err := HashPassword("")
	if err == nil {
		t.Fatal("expected empty password error")
	}
}
