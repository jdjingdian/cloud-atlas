package bootstrap

import (
	"context"
	"errors"
	"strings"
	"time"

	"cloud-atlas/apps/api/internal/auth"
)

type AdminRecord struct {
	Username     string    `json:"username"`
	PasswordHash string    `json:"passwordHash"`
	CreatedAt    time.Time `json:"createdAt"`
}

type AdminStore interface {
	HasAnyAdmin(ctx context.Context) (bool, error)
	CreateAdmin(ctx context.Context, record AdminRecord) error
}

type BootstrapInput struct {
	Username string
	Password string
}

func EnsureAdmin(
	ctx context.Context,
	store AdminStore,
	input BootstrapInput,
	now func() time.Time,
) (bool, error) {
	if store == nil {
		return false, errors.New("store is required")
	}
	if now == nil {
		now = time.Now
	}

	username := strings.TrimSpace(input.Username)
	password := strings.TrimSpace(input.Password)
	if username == "" {
		return false, errors.New("username is required")
	}
	if password == "" {
		return false, errors.New("password is required")
	}

	exists, err := store.HasAnyAdmin(ctx)
	if err != nil {
		return false, err
	}
	if exists {
		return false, nil
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return false, err
	}

	record := AdminRecord{
		Username:     username,
		PasswordHash: hash,
		CreatedAt:    now().UTC(),
	}

	if err := store.CreateAdmin(ctx, record); err != nil {
		return false, err
	}

	return true, nil
}
