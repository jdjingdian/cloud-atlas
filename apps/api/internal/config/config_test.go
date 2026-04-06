package config

import "testing"

func TestLoadFromEnvDefaultsAndRequiredFields(t *testing.T) {
	env := map[string]string{
		"CLOUD_ATLAS_ADMIN_USERNAME": "atlas-admin",
		"CLOUD_ATLAS_ADMIN_PASSWORD": "secret-pass",
		"CLOUD_ATLAS_MASTER_KEY_HEX": "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff",
	}

	cfg, err := LoadFromEnv(func(key string) string { return env[key] })
	if err != nil {
		t.Fatalf("LoadFromEnv returned error: %v", err)
	}

	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("expected default http addr, got %q", cfg.HTTPAddr)
	}
	if cfg.DataDir != "./data" {
		t.Fatalf("expected default data dir, got %q", cfg.DataDir)
	}
	if cfg.MigrationDir != "./migrations" {
		t.Fatalf("expected default migration dir, got %q", cfg.MigrationDir)
	}
}

func TestLoadFromEnvMissingRequired(t *testing.T) {
	_, err := LoadFromEnv(func(string) string { return "" })
	if err == nil {
		t.Fatal("expected error for missing required env vars")
	}
}
