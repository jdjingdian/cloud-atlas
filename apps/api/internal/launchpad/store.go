package launchpad

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"cloud-atlas/apps/api/internal/registry"
)

type View string

const (
	ViewManage View = "manage"
	ViewPublic View = "public"
	ViewAdmin  View = "admin"
)

type Item struct {
	ID         int64      `json:"id"`
	EndpointID int64      `json:"endpointId"`
	Title      string     `json:"title"`
	Icon       string     `json:"icon"`
	Summary    string     `json:"summary"`
	Section    string     `json:"section"`
	SortOrder  int        `json:"sortOrder"`
	Visibility string     `json:"visibility"`
	Enabled    bool       `json:"enabled"`
	TargetURL  string     `json:"targetUrl"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  *time.Time `json:"updatedAt,omitempty"`
}

type PublicItem struct {
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	Icon       string `json:"icon"`
	Summary    string `json:"summary"`
	Section    string `json:"section"`
	SortOrder  int    `json:"sortOrder"`
	Visibility string `json:"visibility"`
	TargetURL  string `json:"targetUrl"`
}

type CreateItemInput struct {
	EndpointID int64  `json:"endpointId"`
	Title      string `json:"title"`
	Icon       string `json:"icon"`
	Summary    string `json:"summary"`
	Section    string `json:"section"`
	SortOrder  int    `json:"sortOrder"`
	Visibility string `json:"visibility"`
	Enabled    *bool  `json:"enabled"`
}

type UpdateItemInput struct {
	Title      *string `json:"title"`
	Icon       *string `json:"icon"`
	Summary    *string `json:"summary"`
	Section    *string `json:"section"`
	SortOrder  *int    `json:"sortOrder"`
	Visibility *string `json:"visibility"`
	Enabled    *bool   `json:"enabled"`
}

type Store interface {
	CreateItem(ctx context.Context, input CreateItemInput) (Item, error)
	UpdateItem(ctx context.Context, itemID int64, input UpdateItemInput) (Item, error)
	ListItems(ctx context.Context, view View) ([]Item, error)
}

type MemoryStore struct {
	mu sync.RWMutex

	nextID int64
	items  map[int64]Item

	registry registry.Store
	now      func() time.Time
}

func NewMemoryStore(reg registry.Store, now func() time.Time) *MemoryStore {
	if now == nil {
		now = time.Now
	}
	return &MemoryStore{
		nextID:   1,
		items:    make(map[int64]Item),
		registry: reg,
		now:      now,
	}
}

func (s *MemoryStore) CreateItem(ctx context.Context, input CreateItemInput) (Item, error) {
	if s.registry == nil {
		return Item{}, fmt.Errorf("registry store is required")
	}
	if input.EndpointID <= 0 {
		return Item{}, fmt.Errorf("endpointId is required")
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return Item{}, fmt.Errorf("title is required")
	}
	visibility := normalizeVisibility(input.Visibility)
	if !isSupportedVisibility(visibility) {
		return Item{}, fmt.Errorf("visibility must be public or admin-only")
	}
	endpoint, err := s.registry.GetEndpoint(ctx, input.EndpointID)
	if err != nil {
		return Item{}, err
	}
	if !isHTTPProtocol(endpoint.Protocol) {
		return Item{}, fmt.Errorf("only http/https endpoint can be added to launchpad")
	}
	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	item := Item{
		ID:         s.nextID,
		EndpointID: input.EndpointID,
		Title:      title,
		Icon:       strings.TrimSpace(input.Icon),
		Summary:    strings.TrimSpace(input.Summary),
		Section:    strings.TrimSpace(input.Section),
		SortOrder:  input.SortOrder,
		Visibility: visibility,
		Enabled:    enabled,
		TargetURL:  deriveTargetURL(endpoint),
		CreatedAt:  s.now().UTC(),
	}
	s.items[item.ID] = item
	s.nextID++
	return item, nil
}

func (s *MemoryStore) UpdateItem(_ context.Context, itemID int64, input UpdateItemInput) (Item, error) {
	if itemID <= 0 {
		return Item{}, fmt.Errorf("item id is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	item, ok := s.items[itemID]
	if !ok {
		return Item{}, registry.ErrNotFound
	}

	if input.Title != nil {
		title := strings.TrimSpace(*input.Title)
		if title == "" {
			return Item{}, fmt.Errorf("title cannot be empty")
		}
		item.Title = title
	}
	if input.Icon != nil {
		item.Icon = strings.TrimSpace(*input.Icon)
	}
	if input.Summary != nil {
		item.Summary = strings.TrimSpace(*input.Summary)
	}
	if input.Section != nil {
		item.Section = strings.TrimSpace(*input.Section)
	}
	if input.SortOrder != nil {
		item.SortOrder = *input.SortOrder
	}
	if input.Visibility != nil {
		visibility := normalizeVisibility(*input.Visibility)
		if !isSupportedVisibility(visibility) {
			return Item{}, fmt.Errorf("visibility must be public or admin-only")
		}
		item.Visibility = visibility
	}
	if input.Enabled != nil {
		item.Enabled = *input.Enabled
	}

	updatedAt := s.now().UTC()
	item.UpdatedAt = &updatedAt
	s.items[item.ID] = item
	return item, nil
}

func (s *MemoryStore) ListItems(_ context.Context, view View) ([]Item, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]Item, 0, len(s.items))
	for _, item := range s.items {
		switch view {
		case ViewPublic:
			if item.Enabled && item.Visibility == "public" {
				items = append(items, item)
			}
		case ViewAdmin:
			if item.Enabled && (item.Visibility == "public" || item.Visibility == "admin-only") {
				items = append(items, item)
			}
		default:
			items = append(items, item)
		}
	}
	sortItems(items)
	return items, nil
}

func ToPublicItems(items []Item) []PublicItem {
	result := make([]PublicItem, 0, len(items))
	for _, item := range items {
		result = append(result, PublicItem{
			ID:         item.ID,
			Title:      item.Title,
			Icon:       item.Icon,
			Summary:    item.Summary,
			Section:    item.Section,
			SortOrder:  item.SortOrder,
			Visibility: item.Visibility,
			TargetURL:  item.TargetURL,
		})
	}
	return result
}

func isSupportedVisibility(v string) bool {
	return v == "public" || v == "admin-only"
}

func normalizeVisibility(v string) string {
	trimmed := strings.ToLower(strings.TrimSpace(v))
	if trimmed == "" {
		return "public"
	}
	return trimmed
}

func isHTTPProtocol(protocol string) bool {
	normalized := strings.ToLower(strings.TrimSpace(protocol))
	return normalized == "http" || normalized == "https"
}

func deriveTargetURL(endpoint registry.Endpoint) string {
	if strings.TrimSpace(endpoint.PublicURL) != "" {
		return endpoint.PublicURL
	}
	protocol := strings.ToLower(strings.TrimSpace(endpoint.Protocol))
	if protocol == "" {
		protocol = "https"
	}
	port := endpoint.ObservedPort
	if port <= 0 {
		port = endpoint.PlannedPort
	}
	if port <= 0 || (protocol == "https" && port == 443) || (protocol == "http" && port == 80) {
		return fmt.Sprintf("%s://%s", protocol, endpoint.Host)
	}
	return fmt.Sprintf("%s://%s:%d", protocol, endpoint.Host, port)
}

func sortItems(items []Item) {
	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			if less(items[j], items[i]) {
				items[i], items[j] = items[j], items[i]
			}
		}
	}
}

func less(a, b Item) bool {
	aSection := strings.ToLower(strings.TrimSpace(a.Section))
	bSection := strings.ToLower(strings.TrimSpace(b.Section))
	if aSection != bSection {
		return aSection < bSection
	}
	if a.SortOrder != b.SortOrder {
		return a.SortOrder < b.SortOrder
	}
	return a.ID < b.ID
}
