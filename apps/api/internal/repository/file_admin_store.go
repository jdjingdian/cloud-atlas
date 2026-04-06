package repository

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"cloud-atlas/apps/api/internal/bootstrap"
)

var ErrAdminNotFound = errors.New("admin not found")

type FileAdminStore struct {
	path string
}

func NewFileAdminStore(path string) *FileAdminStore {
	return &FileAdminStore{path: path}
}

func (s *FileAdminStore) HasAnyAdmin(ctx context.Context) (bool, error) {
	record, err := s.LoadAdmin(ctx)
	if errors.Is(err, ErrAdminNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return record.Username != "", nil
}

func (s *FileAdminStore) CreateAdmin(_ context.Context, record bootstrap.AdminRecord) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o750); err != nil {
		return err
	}

	content, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(s.path, content, 0o600)
}

func (s *FileAdminStore) LoadAdmin(_ context.Context) (bootstrap.AdminRecord, error) {
	content, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return bootstrap.AdminRecord{}, ErrAdminNotFound
	}
	if err != nil {
		return bootstrap.AdminRecord{}, err
	}

	var record bootstrap.AdminRecord
	if err := json.Unmarshal(content, &record); err != nil {
		return bootstrap.AdminRecord{}, err
	}
	if record.Username == "" || record.PasswordHash == "" {
		return bootstrap.AdminRecord{}, ErrAdminNotFound
	}

	return record, nil
}
