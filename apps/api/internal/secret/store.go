package secret

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"cloud-atlas/apps/api/internal/registry"
)

type Metadata struct {
	ID        int64     `json:"id"`
	ScopeType string    `json:"scopeType"`
	ScopeID   int64     `json:"scopeId"`
	Name      string    `json:"name"`
	Purpose   string    `json:"purpose"`
	UpdatedAt time.Time `json:"updatedAt"`
	CreatedAt time.Time `json:"createdAt"`
}

type CreateInput struct {
	ScopeType string `json:"scopeType"`
	ScopeID   int64  `json:"scopeId"`
	Name      string `json:"name"`
	Purpose   string `json:"purpose"`
	Value     string `json:"value"`
}

type UpdateInput struct {
	Name    *string `json:"name"`
	Purpose *string `json:"purpose"`
	Value   *string `json:"value"`
}

type Store interface {
	Create(ctx context.Context, input CreateInput) (Metadata, error)
	ListMetadata(ctx context.Context) ([]Metadata, error)
	GetMetadata(ctx context.Context, secretID int64) (Metadata, error)
	Update(ctx context.Context, secretID int64, input UpdateInput) (Metadata, error)
	Reveal(ctx context.Context, secretID int64, confirm bool) (string, error)
	Copy(ctx context.Context, secretID int64, confirm bool) (string, error)
}

type encryptedValue struct {
	nonce      []byte
	ciphertext []byte
}

type MemoryStore struct {
	mu sync.RWMutex

	nextID int64
	meta   map[int64]Metadata
	value  map[int64]encryptedValue

	aead cipher.AEAD
	now  func() time.Time
}

func NewMemoryStore(masterKey []byte, now func() time.Time) *MemoryStore {
	if now == nil {
		now = time.Now
	}
	aead := mustAEAD(masterKey)
	return &MemoryStore{
		nextID: 1,
		meta:   make(map[int64]Metadata),
		value:  make(map[int64]encryptedValue),
		aead:   aead,
		now:    now,
	}
}

func (s *MemoryStore) Create(_ context.Context, input CreateInput) (Metadata, error) {
	if strings.TrimSpace(input.ScopeType) == "" || input.ScopeID <= 0 {
		return Metadata{}, fmt.Errorf("scopeType and scopeId are required")
	}
	if strings.TrimSpace(input.Name) == "" || strings.TrimSpace(input.Value) == "" {
		return Metadata{}, fmt.Errorf("name and value are required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	encrypted, err := s.encrypt(input.Value)
	if err != nil {
		return Metadata{}, err
	}
	meta := Metadata{
		ID:        s.nextID,
		ScopeType: strings.TrimSpace(input.ScopeType),
		ScopeID:   input.ScopeID,
		Name:      strings.TrimSpace(input.Name),
		Purpose:   strings.TrimSpace(input.Purpose),
		CreatedAt: s.now().UTC(),
		UpdatedAt: s.now().UTC(),
	}
	s.meta[meta.ID] = meta
	s.value[meta.ID] = encrypted
	s.nextID++
	return meta, nil
}

func (s *MemoryStore) ListMetadata(_ context.Context) ([]Metadata, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]Metadata, 0, len(s.meta))
	for _, meta := range s.meta {
		result = append(result, meta)
	}
	sortByID(result)
	return result, nil
}

func (s *MemoryStore) GetMetadata(_ context.Context, secretID int64) (Metadata, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	meta, ok := s.meta[secretID]
	if !ok {
		return Metadata{}, registry.ErrNotFound
	}
	return meta, nil
}

func (s *MemoryStore) Update(_ context.Context, secretID int64, input UpdateInput) (Metadata, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	meta, ok := s.meta[secretID]
	if !ok {
		return Metadata{}, registry.ErrNotFound
	}
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" {
			return Metadata{}, fmt.Errorf("name cannot be empty")
		}
		meta.Name = name
	}
	if input.Purpose != nil {
		meta.Purpose = strings.TrimSpace(*input.Purpose)
	}
	if input.Value != nil {
		trimmed := strings.TrimSpace(*input.Value)
		if trimmed == "" {
			return Metadata{}, fmt.Errorf("value cannot be empty")
		}
		encrypted, err := s.encrypt(trimmed)
		if err != nil {
			return Metadata{}, err
		}
		s.value[secretID] = encrypted
	}

	meta.UpdatedAt = s.now().UTC()
	s.meta[secretID] = meta
	return meta, nil
}

func (s *MemoryStore) Reveal(_ context.Context, secretID int64, confirm bool) (string, error) {
	if !confirm {
		return "", fmt.Errorf("explicit confirm is required for reveal")
	}
	return s.reveal(secretID)
}

func (s *MemoryStore) Copy(_ context.Context, secretID int64, confirm bool) (string, error) {
	if !confirm {
		return "", fmt.Errorf("explicit confirm is required for copy")
	}
	return s.reveal(secretID)
}

func (s *MemoryStore) reveal(secretID int64) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, ok := s.meta[secretID]; !ok {
		return "", registry.ErrNotFound
	}
	encrypted, ok := s.value[secretID]
	if !ok {
		return "", registry.ErrNotFound
	}
	plaintext, err := s.decrypt(encrypted)
	if err != nil {
		return "", err
	}
	return plaintext, nil
}

func (s *MemoryStore) encrypt(value string) (encryptedValue, error) {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return encryptedValue{}, fmt.Errorf("generate nonce: %w", err)
	}
	ciphertext := s.aead.Seal(nil, nonce, []byte(value), nil)
	return encryptedValue{
		nonce:      append([]byte{}, nonce...),
		ciphertext: append([]byte{}, ciphertext...),
	}, nil
}

func (s *MemoryStore) decrypt(value encryptedValue) (string, error) {
	plaintext, err := s.aead.Open(nil, value.nonce, value.ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt secret: %w", err)
	}
	return string(plaintext), nil
}

func mustAEAD(masterKey []byte) cipher.AEAD {
	key := append([]byte{}, masterKey...)
	if len(key) != 32 {
		// Fixed fallback for tests/dev runtime when key is not injected.
		decoded, _ := base64.StdEncoding.DecodeString("MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=")
		key = decoded
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return aead
}

func sortByID(values []Metadata) {
	for i := 0; i < len(values); i++ {
		for j := i + 1; j < len(values); j++ {
			if values[j].ID < values[i].ID {
				values[i], values[j] = values[j], values[i]
			}
		}
	}
}
