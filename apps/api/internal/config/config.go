package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

type Config struct {
	Env           string
	HTTPAddr      string
	DataDir       string
	MigrationDir  string
	AdminUsername string
	AdminPassword string
	MasterKeyHex  string
}

func LoadFromEnv(getenv func(string) string) (Config, error) {
	if getenv == nil {
		getenv = os.Getenv
	}

	cfg := Config{
		Env:           defaultString(getenv("CLOUD_ATLAS_ENV"), "development"),
		HTTPAddr:      defaultString(getenv("CLOUD_ATLAS_HTTP_ADDR"), ":8080"),
		DataDir:       defaultString(getenv("CLOUD_ATLAS_DATA_DIR"), "./data"),
		MigrationDir:  defaultString(getenv("CLOUD_ATLAS_MIGRATION_DIR"), "./migrations"),
		AdminUsername: strings.TrimSpace(getenv("CLOUD_ATLAS_ADMIN_USERNAME")),
		AdminPassword: strings.TrimSpace(getenv("CLOUD_ATLAS_ADMIN_PASSWORD")),
		MasterKeyHex:  strings.TrimSpace(getenv("CLOUD_ATLAS_MASTER_KEY_HEX")),
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) Validate() error {
	if c.AdminUsername == "" {
		return errors.New("CLOUD_ATLAS_ADMIN_USERNAME is required")
	}
	if c.AdminPassword == "" {
		return errors.New("CLOUD_ATLAS_ADMIN_PASSWORD is required")
	}
	if c.MasterKeyHex == "" {
		return errors.New("CLOUD_ATLAS_MASTER_KEY_HEX is required")
	}
	if strings.TrimSpace(c.HTTPAddr) == "" {
		return fmt.Errorf("CLOUD_ATLAS_HTTP_ADDR must not be empty")
	}
	return nil
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
