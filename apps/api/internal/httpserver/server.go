package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cloud-atlas/apps/api/internal/audit"
	"cloud-atlas/apps/api/internal/auth"
	"cloud-atlas/apps/api/internal/bootstrap"
	"cloud-atlas/apps/api/internal/launchpad"
	"cloud-atlas/apps/api/internal/observation"
	"cloud-atlas/apps/api/internal/portplan"
	"cloud-atlas/apps/api/internal/registry"
	"cloud-atlas/apps/api/internal/secret"
	"cloud-atlas/apps/api/internal/session"
)

type healthResponse struct {
	Status string `json:"status"`
}

const sessionCookieName = "cloud_atlas_session"

type AdminSource interface {
	LoadAdmin(ctx context.Context) (bootstrap.AdminRecord, error)
}

type Options struct {
	AdminSource  AdminSource
	Sessions     *session.Store
	Audit        *audit.Service
	Registry     registry.Store
	Launchpad    launchpad.Store
	Ports        portplan.Store
	Secrets      secret.Store
	Observations observation.Store
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type objectChangeRequest struct {
	ResourceType string `json:"resourceType"`
	ResourceID   string `json:"resourceId"`
	Operation    string `json:"operation"`
}

type launchpadCreateRequest struct {
	EndpointID int64  `json:"endpointId"`
	Title      string `json:"title"`
	Icon       string `json:"icon"`
	Summary    string `json:"summary"`
	Section    string `json:"section"`
	SortOrder  int    `json:"sortOrder"`
	Visibility string `json:"visibility"`
	Enabled    *bool  `json:"enabled"`
}

type launchpadUpdateRequest struct {
	Title      *string `json:"title"`
	Icon       *string `json:"icon"`
	Summary    *string `json:"summary"`
	Section    *string `json:"section"`
	SortOrder  *int    `json:"sortOrder"`
	Visibility *string `json:"visibility"`
	Enabled    *bool   `json:"enabled"`
}

type portPoolRequest struct {
	Name        string `json:"name"`
	Environment string `json:"environment"`
	RangeStart  int    `json:"rangeStart"`
	RangeEnd    int    `json:"rangeEnd"`
	Exclusions  []int  `json:"exclusions"`
}

type portRuleRequest struct {
	PoolID           int64  `json:"poolId"`
	RuleName         string `json:"ruleName"`
	MatchService     string `json:"matchService"`
	MatchServerGroup string `json:"matchServerGroup"`
}

type portReservationRequest struct {
	PoolID       int64 `json:"poolId"`
	InstanceID   int64 `json:"instanceId"`
	ReservedPort int   `json:"reservedPort"`
}

type secretCreateRequest struct {
	ScopeType string `json:"scopeType"`
	ScopeID   int64  `json:"scopeId"`
	Name      string `json:"name"`
	Purpose   string `json:"purpose"`
	Value     string `json:"value"`
}

type secretUpdateRequest struct {
	Name    *string `json:"name"`
	Purpose *string `json:"purpose"`
	Value   *string `json:"value"`
}

type secretConfirmRequest struct {
	Confirm bool `json:"confirm"`
}

type observationWriteRequest struct {
	EndpointID   int64  `json:"endpointId"`
	ObservedPort int    `json:"observedPort"`
	Status       string `json:"status"`
	Source       string `json:"source"`
}

type healthCheckTargetRequest struct {
	EndpointID      int64  `json:"endpointId"`
	CheckURL        string `json:"checkUrl"`
	IntervalSeconds int    `json:"intervalSeconds"`
	Enabled         *bool  `json:"enabled"`
}

type collectorRegisterRequest struct {
	CollectorName string `json:"collectorName"`
	Token         string `json:"token"`
}

type staticAdminSource struct {
	err error
}

func (s staticAdminSource) LoadAdmin(context.Context) (bootstrap.AdminRecord, error) {
	return bootstrap.AdminRecord{}, s.err
}

type noopSink struct{}

func (n noopSink) Write(context.Context, audit.Event) error { return nil }

func NewHandler(opts Options) http.Handler {
	if opts.Sessions == nil {
		opts.Sessions = session.NewStore(nil)
	}
	if opts.AdminSource == nil {
		opts.AdminSource = staticAdminSource{err: errors.New("admin source is not configured")}
	}
	if opts.Audit == nil {
		service, _ := audit.NewService(noopSink{}, time.Now)
		opts.Audit = service
	}
	if opts.Registry == nil {
		opts.Registry = registry.NewMemoryStore(time.Now)
	}
	if opts.Launchpad == nil {
		opts.Launchpad = launchpad.NewMemoryStore(opts.Registry, time.Now)
	}
	if opts.Ports == nil {
		opts.Ports = portplan.NewMemoryStore(opts.Registry, time.Now)
	}
	if opts.Secrets == nil {
		opts.Secrets = secret.NewMemoryStore([]byte("0123456789abcdef0123456789abcdef"), time.Now)
	}
	if opts.Observations == nil {
		opts.Observations = observation.NewMemoryStore(opts.Registry, nil, time.Now)
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("Cloud Atlas API"))
	})

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(healthResponse{Status: "ok"})
	})

	mux.HandleFunc("/api/admin/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req loginRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}

		adminRecord, err := opts.AdminSource.LoadAdmin(r.Context())
		if err != nil || req.Username != adminRecord.Username || !auth.VerifyPassword(req.Password, adminRecord.PasswordHash) {
			_ = opts.Audit.Record(
				r.Context(),
				req.Username,
				audit.ActionLoginFailure,
				"admin",
				req.Username,
				map[string]any{"reason": "invalid_credentials"},
			)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		token, err := opts.Sessions.Create(adminRecord.Username, 24*time.Hour)
		if err != nil {
			http.Error(w, "unable to create session", http.StatusInternalServerError)
			return
		}

		http.SetCookie(w, &http.Cookie{
			Name:     sessionCookieName,
			Value:    token,
			HttpOnly: true,
			Path:     "/",
			SameSite: http.SameSiteLaxMode,
		})
		_ = opts.Audit.Record(
			r.Context(),
			adminRecord.Username,
			audit.ActionLoginSuccess,
			"admin",
			adminRecord.Username,
			nil,
		)

		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("/api/admin/session", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"username": username})
	}))

	mux.HandleFunc("/api/admin/logout", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		cookie, _ := r.Cookie(sessionCookieName)
		if cookie != nil {
			opts.Sessions.Revoke(cookie.Value)
		}

		http.SetCookie(w, &http.Cookie{
			Name:     sessionCookieName,
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})
		_ = opts.Audit.Record(
			r.Context(),
			username,
			"logout",
			"admin",
			username,
			nil,
		)
		w.WriteHeader(http.StatusNoContent)
	}))

	mux.HandleFunc("/api/private/ping", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, _ string) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "private-ok"})
	}))

	mux.HandleFunc("/api/launchpad/items", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		items, err := opts.Launchpad.ListItems(r.Context(), launchpad.ViewPublic)
		if err != nil {
			http.Error(w, "unable to list launchpad items", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"items": launchpad.ToPublicItems(items),
		})
	})

	mux.HandleFunc("/api/admin/audit/object-change", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req objectChangeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}

		err := opts.Audit.Record(
			r.Context(),
			username,
			audit.ActionObjectChange,
			req.ResourceType,
			req.ResourceID,
			map[string]any{"operation": req.Operation},
		)
		if err != nil {
			http.Error(w, "audit failed", http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}))

	mux.HandleFunc("/api/admin/audit/secret-reveal", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		err := opts.Audit.Record(
			r.Context(),
			username,
			audit.ActionSecretReveal,
			"secret",
			"redacted",
			nil,
		)
		if err != nil {
			http.Error(w, "audit failed", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	mux.HandleFunc("/api/admin/registry/servers", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var input registry.ServerInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		server, err := opts.Registry.CreateServer(r.Context(), input)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "server", strconv.FormatInt(server.ID, 10), map[string]any{"operation": "create"})
		writeJSON(w, http.StatusCreated, server)
	}))

	mux.HandleFunc("/api/admin/registry/services", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var input registry.ServiceInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		service, err := opts.Registry.CreateService(r.Context(), input)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "service", strconv.FormatInt(service.ID, 10), map[string]any{"operation": "create"})
		writeJSON(w, http.StatusCreated, service)
	}))

	mux.HandleFunc("/api/admin/registry/instances", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var input registry.InstanceInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		instance, err := opts.Registry.CreateInstance(r.Context(), input)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, registry.ErrNotFound) {
				status = http.StatusNotFound
			}
			http.Error(w, err.Error(), status)
			return
		}
		_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "instance", strconv.FormatInt(instance.ID, 10), map[string]any{"operation": "create"})
		writeJSON(w, http.StatusCreated, instance)
	}))

	mux.HandleFunc("/api/admin/registry/endpoints", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var input registry.EndpointInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		endpoint, err := opts.Registry.CreateEndpoint(r.Context(), input)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, registry.ErrNotFound) {
				status = http.StatusNotFound
			}
			http.Error(w, err.Error(), status)
			return
		}
		_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "endpoint", strconv.FormatInt(endpoint.ID, 10), map[string]any{"operation": "create"})
		writeJSON(w, http.StatusCreated, endpoint)
	}))

	mux.HandleFunc("/api/admin/registry/access-paths", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var input registry.AccessPathInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		path, err := opts.Registry.CreateAccessPath(r.Context(), input)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, registry.ErrNotFound) {
				status = http.StatusNotFound
			}
			http.Error(w, err.Error(), status)
			return
		}
		_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "access-path", strconv.FormatInt(path.ID, 10), map[string]any{"operation": "create"})
		writeJSON(w, http.StatusCreated, path)
	}))

	mux.HandleFunc("/api/admin/registry/search", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, _ string) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		q := r.URL.Query().Get("q")
		hits, err := opts.Registry.Search(r.Context(), q)
		if err != nil {
			http.Error(w, "search failed", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"hits": hits})
	}))

	mux.HandleFunc("/api/admin/registry/instances/", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, _ string) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		id, err := parseIDFromPath(r.URL.Path, "/api/admin/registry/instances/")
		if err != nil {
			http.Error(w, "invalid instance id", http.StatusBadRequest)
			return
		}
		detail, err := opts.Registry.GetInstanceDetail(r.Context(), id)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, registry.ErrNotFound) {
				status = http.StatusNotFound
			}
			http.Error(w, err.Error(), status)
			return
		}
		writeJSON(w, http.StatusOK, detail)
	}))

	mux.HandleFunc("/api/admin/launchpad/items", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		switch r.Method {
		case http.MethodPost:
			var req launchpadCreateRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
			item, err := opts.Launchpad.CreateItem(r.Context(), launchpad.CreateItemInput{
				EndpointID: req.EndpointID,
				Title:      req.Title,
				Icon:       req.Icon,
				Summary:    req.Summary,
				Section:    req.Section,
				SortOrder:  req.SortOrder,
				Visibility: req.Visibility,
				Enabled:    req.Enabled,
			})
			if err != nil {
				status := http.StatusBadRequest
				if errors.Is(err, registry.ErrNotFound) {
					status = http.StatusNotFound
				}
				http.Error(w, err.Error(), status)
				return
			}
			_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "launchpad-item", strconv.FormatInt(item.ID, 10), map[string]any{"operation": "create"})
			writeJSON(w, http.StatusCreated, item)
		case http.MethodGet:
			view := launchpad.ViewManage
			switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("preview"))) {
			case "public":
				view = launchpad.ViewPublic
			case "admin":
				view = launchpad.ViewAdmin
			}

			items, err := opts.Launchpad.ListItems(r.Context(), view)
			if err != nil {
				http.Error(w, "unable to list launchpad items", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": items})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	mux.HandleFunc("/api/admin/launchpad/items/", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		if r.Method != http.MethodPatch {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		itemID, err := parseIDFromPath(r.URL.Path, "/api/admin/launchpad/items/")
		if err != nil {
			http.Error(w, "invalid launchpad item id", http.StatusBadRequest)
			return
		}
		var req launchpadUpdateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		item, err := opts.Launchpad.UpdateItem(r.Context(), itemID, launchpad.UpdateItemInput{
			Title:      req.Title,
			Icon:       req.Icon,
			Summary:    req.Summary,
			Section:    req.Section,
			SortOrder:  req.SortOrder,
			Visibility: req.Visibility,
			Enabled:    req.Enabled,
		})
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, registry.ErrNotFound) {
				status = http.StatusNotFound
			}
			http.Error(w, err.Error(), status)
			return
		}

		_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "launchpad-item", strconv.FormatInt(item.ID, 10), map[string]any{"operation": "update"})
		writeJSON(w, http.StatusOK, item)
	}))

	mux.HandleFunc("/api/admin/secrets", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		switch r.Method {
		case http.MethodPost:
			var req secretCreateRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
			meta, err := opts.Secrets.Create(r.Context(), secret.CreateInput{
				ScopeType: req.ScopeType,
				ScopeID:   req.ScopeID,
				Name:      req.Name,
				Purpose:   req.Purpose,
				Value:     req.Value,
			})
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "secret", strconv.FormatInt(meta.ID, 10), map[string]any{"operation": "create"})
			writeJSON(w, http.StatusCreated, meta)
		case http.MethodGet:
			items, err := opts.Secrets.ListMetadata(r.Context())
			if err != nil {
				http.Error(w, "unable to list secrets", http.StatusInternalServerError)
				return
			}
			_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "secret", "*", map[string]any{"operation": "list"})
			writeJSON(w, http.StatusOK, map[string]any{"items": items})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	mux.HandleFunc("/api/admin/secrets/", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		trimmed := strings.TrimPrefix(r.URL.Path, "/api/admin/secrets/")
		trimmed = strings.Trim(trimmed, "/")
		if trimmed == "" {
			http.Error(w, "invalid secret id", http.StatusBadRequest)
			return
		}

		if strings.HasSuffix(trimmed, "/reveal") || strings.HasSuffix(trimmed, "/copy") {
			if r.Method != http.MethodPost {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}

			parts := strings.Split(trimmed, "/")
			if len(parts) != 2 {
				http.Error(w, "invalid secret action path", http.StatusBadRequest)
				return
			}
			secretID, err := strconv.ParseInt(parts[0], 10, 64)
			if err != nil {
				http.Error(w, "invalid secret id", http.StatusBadRequest)
				return
			}

			var req secretConfirmRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}

			var value string
			if parts[1] == "reveal" {
				value, err = opts.Secrets.Reveal(r.Context(), secretID, req.Confirm)
			} else {
				value, err = opts.Secrets.Copy(r.Context(), secretID, req.Confirm)
			}
			if err != nil {
				status := http.StatusBadRequest
				if errors.Is(err, registry.ErrNotFound) {
					status = http.StatusNotFound
				}
				http.Error(w, err.Error(), status)
				return
			}

			_ = opts.Audit.Record(r.Context(), username, audit.ActionSecretReveal, "secret", strconv.FormatInt(secretID, 10), map[string]any{"operation": parts[1]})
			writeJSON(w, http.StatusOK, map[string]any{"value": value})
			return
		}

		secretID, err := strconv.ParseInt(trimmed, 10, 64)
		if err != nil {
			http.Error(w, "invalid secret id", http.StatusBadRequest)
			return
		}

		switch r.Method {
		case http.MethodGet:
			meta, err := opts.Secrets.GetMetadata(r.Context(), secretID)
			if err != nil {
				status := http.StatusBadRequest
				if errors.Is(err, registry.ErrNotFound) {
					status = http.StatusNotFound
				}
				http.Error(w, err.Error(), status)
				return
			}
			_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "secret", strconv.FormatInt(secretID, 10), map[string]any{"operation": "view"})
			writeJSON(w, http.StatusOK, meta)
		case http.MethodPatch:
			var req secretUpdateRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
			meta, err := opts.Secrets.Update(r.Context(), secretID, secret.UpdateInput{
				Name:    req.Name,
				Purpose: req.Purpose,
				Value:   req.Value,
			})
			if err != nil {
				status := http.StatusBadRequest
				if errors.Is(err, registry.ErrNotFound) {
					status = http.StatusNotFound
				}
				http.Error(w, err.Error(), status)
				return
			}
			_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "secret", strconv.FormatInt(secretID, 10), map[string]any{"operation": "update"})
			writeJSON(w, http.StatusOK, meta)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	mux.HandleFunc("/api/admin/ports/pools", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		switch r.Method {
		case http.MethodPost:
			var req portPoolRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
			pool, err := opts.Ports.CreatePool(r.Context(), portplan.PortPoolInput{
				Name:        req.Name,
				Environment: req.Environment,
				RangeStart:  req.RangeStart,
				RangeEnd:    req.RangeEnd,
				Exclusions:  req.Exclusions,
			})
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "port-pool", strconv.FormatInt(pool.ID, 10), map[string]any{"operation": "create"})
			writeJSON(w, http.StatusCreated, pool)
		case http.MethodGet:
			pools, err := opts.Ports.ListPools(r.Context())
			if err != nil {
				http.Error(w, "unable to list pools", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": pools})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	mux.HandleFunc("/api/admin/ports/rules", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		switch r.Method {
		case http.MethodPost:
			var req portRuleRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
			rule, err := opts.Ports.CreateRule(r.Context(), portplan.PortRuleInput{
				PoolID:           req.PoolID,
				RuleName:         req.RuleName,
				MatchService:     req.MatchService,
				MatchServerGroup: req.MatchServerGroup,
			})
			if err != nil {
				status := http.StatusBadRequest
				if errors.Is(err, registry.ErrNotFound) {
					status = http.StatusNotFound
				}
				http.Error(w, err.Error(), status)
				return
			}
			_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "port-rule", strconv.FormatInt(rule.ID, 10), map[string]any{"operation": "create"})
			writeJSON(w, http.StatusCreated, rule)
		case http.MethodGet:
			rules, err := opts.Ports.ListRules(r.Context())
			if err != nil {
				http.Error(w, "unable to list rules", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": rules})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	mux.HandleFunc("/api/admin/ports/reservations", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		switch r.Method {
		case http.MethodPost:
			var req portReservationRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
			reservation, err := opts.Ports.CreateReservation(r.Context(), portplan.PortReservationInput{
				PoolID:       req.PoolID,
				InstanceID:   req.InstanceID,
				ReservedPort: req.ReservedPort,
			})
			if err != nil {
				status := http.StatusBadRequest
				if errors.Is(err, registry.ErrNotFound) {
					status = http.StatusNotFound
				}
				http.Error(w, err.Error(), status)
				return
			}
			_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "port-reservation", strconv.FormatInt(reservation.ID, 10), map[string]any{"operation": "create"})
			writeJSON(w, http.StatusCreated, reservation)
		case http.MethodGet:
			reservations, err := opts.Ports.ListReservations(r.Context())
			if err != nil {
				http.Error(w, "unable to list reservations", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": reservations})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	mux.HandleFunc("/api/admin/ports/candidates", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, _ string) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		instanceID, err := parseInt64Query(r, "instanceId")
		if err != nil || instanceID <= 0 {
			http.Error(w, "instanceId is required", http.StatusBadRequest)
			return
		}
		limit := 10
		if r.URL.Query().Get("limit") != "" {
			parsedLimit, parseErr := parseIntQuery(r, "limit")
			if parseErr != nil || parsedLimit <= 0 {
				http.Error(w, "limit must be positive", http.StatusBadRequest)
				return
			}
			limit = parsedLimit
		}
		candidates, err := opts.Ports.GenerateCandidates(r.Context(), instanceID, limit)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, registry.ErrNotFound) {
				status = http.StatusNotFound
			}
			http.Error(w, err.Error(), status)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": candidates})
	}))

	mux.HandleFunc("/api/admin/ports/status", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, _ string) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		instanceID, err := parseInt64Query(r, "instanceId")
		if err != nil || instanceID <= 0 {
			http.Error(w, "instanceId is required", http.StatusBadRequest)
			return
		}
		status, err := opts.Ports.GetInstanceStatus(r.Context(), instanceID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, status)
	}))

	mux.HandleFunc("/api/admin/observations", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		switch r.Method {
		case http.MethodPost:
			var req observationWriteRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
			observationRecord, err := opts.Observations.WriteObservation(r.Context(), observation.ObservationInput{
				EndpointID:   req.EndpointID,
				ObservedPort: req.ObservedPort,
				Status:       req.Status,
				Source:       req.Source,
			})
			if err != nil {
				status := http.StatusBadRequest
				if errors.Is(err, registry.ErrNotFound) {
					status = http.StatusNotFound
				}
				http.Error(w, err.Error(), status)
				return
			}
			_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "observation", strconv.FormatInt(observationRecord.ID, 10), map[string]any{"operation": "write"})
			writeJSON(w, http.StatusCreated, observationRecord)
		case http.MethodGet:
			var instanceID int64
			if r.URL.Query().Get("instanceId") != "" {
				parsed, err := parseInt64Query(r, "instanceId")
				if err != nil {
					http.Error(w, "invalid instanceId", http.StatusBadRequest)
					return
				}
				instanceID = parsed
			}
			records, err := opts.Observations.ListObservations(r.Context(), instanceID)
			if err != nil {
				http.Error(w, "unable to list observations", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": records})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	mux.HandleFunc("/api/admin/observations/summary", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, _ string) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		instanceID, err := parseInt64Query(r, "instanceId")
		if err != nil || instanceID <= 0 {
			http.Error(w, "instanceId is required", http.StatusBadRequest)
			return
		}
		summary, err := opts.Observations.GetInstanceSummary(r.Context(), instanceID)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, registry.ErrNotFound) {
				status = http.StatusNotFound
			}
			http.Error(w, err.Error(), status)
			return
		}
		writeJSON(w, http.StatusOK, summary)
	}))

	mux.HandleFunc("/api/admin/health-check-targets", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		switch r.Method {
		case http.MethodPost:
			var req healthCheckTargetRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
			target, err := opts.Observations.CreateHealthCheckTarget(r.Context(), observation.HealthCheckTargetInput{
				EndpointID:      req.EndpointID,
				CheckURL:        req.CheckURL,
				IntervalSeconds: req.IntervalSeconds,
				Enabled:         req.Enabled,
			})
			if err != nil {
				status := http.StatusBadRequest
				if errors.Is(err, registry.ErrNotFound) {
					status = http.StatusNotFound
				}
				http.Error(w, err.Error(), status)
				return
			}
			_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "health-check-target", strconv.FormatInt(target.ID, 10), map[string]any{"operation": "create"})
			writeJSON(w, http.StatusCreated, target)
		case http.MethodGet:
			targets, err := opts.Observations.ListHealthCheckTargets(r.Context())
			if err != nil {
				http.Error(w, "unable to list health check targets", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": targets})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	mux.HandleFunc("/api/admin/health-check-targets/run", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		written, err := opts.Observations.RunHealthChecks(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "health-check-target", "run", map[string]any{"operation": "run", "count": len(written)})
		writeJSON(w, http.StatusOK, map[string]any{"items": written})
	}))

	mux.HandleFunc("/api/admin/collectors", requireAdmin(opts.Sessions, func(w http.ResponseWriter, r *http.Request, username string) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req collectorRegisterRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		collector, err := opts.Observations.RegisterCollector(r.Context(), observation.CollectorInput{
			CollectorName: req.CollectorName,
			Token:         req.Token,
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_ = opts.Audit.Record(r.Context(), username, audit.ActionObjectChange, "collector", strconv.FormatInt(collector.ID, 10), map[string]any{"operation": "register"})
		writeJSON(w, http.StatusCreated, map[string]any{
			"id":            collector.ID,
			"collectorName": collector.CollectorName,
			"createdAt":     collector.CreatedAt,
		})
	}))

	mux.HandleFunc("/api/collector/observations", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		collectorName := strings.TrimSpace(r.Header.Get("X-Collector-Name"))
		token := strings.TrimSpace(r.Header.Get("X-Collector-Token"))
		var req observationWriteRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		record, err := opts.Observations.IngestCollectorObservation(r.Context(), collectorName, token, observation.ObservationInput{
			EndpointID:   req.EndpointID,
			ObservedPort: req.ObservedPort,
			Status:       req.Status,
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		writeJSON(w, http.StatusCreated, record)
	})

	return mux
}

func requireAdmin(sessions *session.Store, next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		username, ok := sessions.Validate(cookie.Value)
		if !ok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		next(w, r, username)
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func parseIDFromPath(path, prefix string) (int64, error) {
	trimmed := strings.TrimPrefix(path, prefix)
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		return 0, errors.New("missing id")
	}
	return strconv.ParseInt(trimmed, 10, 64)
}

func parseInt64Query(r *http.Request, key string) (int64, error) {
	return strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get(key)), 10, 64)
}

func parseIntQuery(r *http.Request, key string) (int, error) {
	return strconv.Atoi(strings.TrimSpace(r.URL.Query().Get(key)))
}
