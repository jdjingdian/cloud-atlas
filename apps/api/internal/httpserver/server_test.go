package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"cloud-atlas/apps/api/internal/audit"
	"cloud-atlas/apps/api/internal/auth"
	"cloud-atlas/apps/api/internal/bootstrap"
	"cloud-atlas/apps/api/internal/registry"
	"cloud-atlas/apps/api/internal/session"
)

type fakeAdminSource struct {
	record bootstrap.AdminRecord
}

func (f fakeAdminSource) LoadAdmin(context.Context) (bootstrap.AdminRecord, error) {
	return f.record, nil
}

type fakeAuditSink struct {
	events []audit.Event
}

func (f *fakeAuditSink) Write(_ context.Context, event audit.Event) error {
	f.events = append(f.events, event)
	return nil
}

func TestHealthz(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	NewHandler(Options{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
}

func TestAnonymousCannotAccessPrivatePing(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/private/ping", nil)
	rec := httptest.NewRecorder()

	NewHandler(Options{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", rec.Code)
	}
}

func TestLoginAndAccessPrivateEndpoint(t *testing.T) {
	passwordHash, err := auth.HashPassword("change-me")
	if err != nil {
		t.Fatalf("HashPassword returned error: %v", err)
	}

	auditSink := &fakeAuditSink{}
	auditService, err := audit.NewService(auditSink, func() time.Time { return time.Now().UTC() })
	if err != nil {
		t.Fatalf("NewService returned error: %v", err)
	}

	handler := NewHandler(Options{
		AdminSource: fakeAdminSource{
			record: bootstrap.AdminRecord{
				Username:     "admin",
				PasswordHash: passwordHash,
			},
		},
		Sessions: session.NewStore(nil),
		Audit:    auditService,
	})

	loginBody, _ := json.Marshal(map[string]string{
		"username": "admin",
		"password": "change-me",
	})
	loginReq := httptest.NewRequest(http.MethodPost, "/api/admin/login", bytes.NewReader(loginBody))
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)

	if loginRec.Code != http.StatusNoContent {
		t.Fatalf("expected login status 204, got %d", loginRec.Code)
	}
	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie")
	}

	privateReq := httptest.NewRequest(http.MethodGet, "/api/private/ping", nil)
	privateReq.AddCookie(cookies[0])
	privateRec := httptest.NewRecorder()
	handler.ServeHTTP(privateRec, privateReq)

	if privateRec.Code != http.StatusOK {
		t.Fatalf("expected private ping status 200, got %d", privateRec.Code)
	}
	if len(auditSink.events) == 0 {
		t.Fatal("expected audit event for login")
	}
	if auditSink.events[0].Action != audit.ActionLoginSuccess {
		t.Fatalf("expected audit action %q, got %q", audit.ActionLoginSuccess, auditSink.events[0].Action)
	}
}

func TestRegistryCreateSearchAndDetail(t *testing.T) {
	passwordHash, err := auth.HashPassword("change-me")
	if err != nil {
		t.Fatalf("HashPassword returned error: %v", err)
	}

	handler := NewHandler(Options{
		AdminSource: fakeAdminSource{
			record: bootstrap.AdminRecord{
				Username:     "admin",
				PasswordHash: passwordHash,
			},
		},
		Sessions: session.NewStore(nil),
		Audit:    mustAuditService(t),
		Registry: registry.NewMemoryStore(nil),
	})

	cookie := mustLogin(t, handler)

	serverID := mustCreateResource(t, handler, cookie, "/api/admin/registry/servers", map[string]any{
		"name":        "home-server",
		"environment": "home",
	})
	serviceID := mustCreateResource(t, handler, cookie, "/api/admin/registry/services", map[string]any{
		"name": "plex",
	})
	instanceID := mustCreateResource(t, handler, cookie, "/api/admin/registry/instances", map[string]any{
		"name":        "plex-home",
		"serviceId":   serviceID,
		"serverId":    serverID,
		"environment": "home",
	})

	_ = mustCreateResource(t, handler, cookie, "/api/admin/registry/endpoints", map[string]any{
		"instanceId":  instanceID,
		"protocol":    "https",
		"host":        "media.example.com",
		"plannedPort": 8443,
	})
	_ = mustCreateResource(t, handler, cookie, "/api/admin/registry/access-paths", map[string]any{
		"instanceId": instanceID,
		"name":       "tailscale",
		"pathType":   "private-network",
		"value":      "100.100.100.10",
	})

	searchReq := httptest.NewRequest(http.MethodGet, "/api/admin/registry/search?q=8443", nil)
	searchReq.AddCookie(cookie)
	searchRec := httptest.NewRecorder()
	handler.ServeHTTP(searchRec, searchReq)
	if searchRec.Code != http.StatusOK {
		t.Fatalf("expected search status 200, got %d", searchRec.Code)
	}
	var searchPayload map[string][]map[string]any
	if err := json.NewDecoder(searchRec.Body).Decode(&searchPayload); err != nil {
		t.Fatalf("decode search payload: %v", err)
	}
	if len(searchPayload["hits"]) == 0 {
		t.Fatal("expected search hits")
	}

	detailURL := fmt.Sprintf("/api/admin/registry/instances/%d", instanceID)
	detailReq := httptest.NewRequest(http.MethodGet, detailURL, nil)
	detailReq.AddCookie(cookie)
	detailRec := httptest.NewRecorder()
	handler.ServeHTTP(detailRec, detailReq)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("expected detail status 200, got %d", detailRec.Code)
	}
	var detailPayload map[string]any
	if err := json.NewDecoder(detailRec.Body).Decode(&detailPayload); err != nil {
		t.Fatalf("decode detail payload: %v", err)
	}
	endpoints, ok := detailPayload["endpoints"].([]any)
	if !ok || len(endpoints) != 1 {
		t.Fatalf("expected one endpoint in detail, got %#v", detailPayload["endpoints"])
	}
	accessPaths, ok := detailPayload["accessPaths"].([]any)
	if !ok || len(accessPaths) != 1 {
		t.Fatalf("expected one access path in detail, got %#v", detailPayload["accessPaths"])
	}
}

func TestLaunchpadCreateVisibilityAndPreview(t *testing.T) {
	passwordHash, err := auth.HashPassword("change-me")
	if err != nil {
		t.Fatalf("HashPassword returned error: %v", err)
	}

	handler := NewHandler(Options{
		AdminSource: fakeAdminSource{
			record: bootstrap.AdminRecord{
				Username:     "admin",
				PasswordHash: passwordHash,
			},
		},
		Sessions: session.NewStore(nil),
		Audit:    mustAuditService(t),
		Registry: registry.NewMemoryStore(nil),
	})

	cookie := mustLogin(t, handler)
	serverID := mustCreateResource(t, handler, cookie, "/api/admin/registry/servers", map[string]any{"name": "home-node"})
	serviceID := mustCreateResource(t, handler, cookie, "/api/admin/registry/services", map[string]any{"name": "atlas"})
	instanceID := mustCreateResource(t, handler, cookie, "/api/admin/registry/instances", map[string]any{
		"name":      "atlas-home",
		"serviceId": serviceID,
		"serverId":  serverID,
	})

	httpEndpointID := mustCreateResource(t, handler, cookie, "/api/admin/registry/endpoints", map[string]any{
		"instanceId":  instanceID,
		"protocol":    "https",
		"host":        "atlas.example.com",
		"plannedPort": 443,
	})
	tcpEndpointID := mustCreateResource(t, handler, cookie, "/api/admin/registry/endpoints", map[string]any{
		"instanceId":  instanceID,
		"protocol":    "tcp",
		"host":        "atlas.example.com",
		"plannedPort": 22,
	})

	// Launchpad item source must be an existing HTTP/HTTPS endpoint.
	mustCreateWithStatus(t, handler, cookie, "/api/admin/launchpad/items", map[string]any{
		"endpointId": tcpEndpointID,
		"title":      "SSH",
		"visibility": "admin-only",
	}, http.StatusBadRequest)

	mustCreateResource(t, handler, cookie, "/api/admin/launchpad/items", map[string]any{
		"endpointId": httpEndpointID,
		"title":      "Atlas Public",
		"visibility": "public",
		"section":    "services",
		"sortOrder":  1,
	})
	mustCreateResource(t, handler, cookie, "/api/admin/launchpad/items", map[string]any{
		"endpointId": httpEndpointID,
		"title":      "Atlas Admin",
		"visibility": "admin-only",
		"section":    "admin",
		"sortOrder":  2,
	})

	publicReq := httptest.NewRequest(http.MethodGet, "/api/launchpad/items", nil)
	publicRec := httptest.NewRecorder()
	handler.ServeHTTP(publicRec, publicReq)
	if publicRec.Code != http.StatusOK {
		t.Fatalf("public launchpad expected 200, got %d", publicRec.Code)
	}
	var publicPayload map[string][]map[string]any
	if err := json.NewDecoder(publicRec.Body).Decode(&publicPayload); err != nil {
		t.Fatalf("decode public launchpad response: %v", err)
	}
	if len(publicPayload["items"]) != 1 {
		t.Fatalf("expected one public launchpad item, got %#v", publicPayload["items"])
	}
	if _, hasEndpointID := publicPayload["items"][0]["endpointId"]; hasEndpointID {
		t.Fatalf("public payload should not expose endpointId: %#v", publicPayload["items"][0])
	}

	adminReq := httptest.NewRequest(http.MethodGet, "/api/admin/launchpad/items?preview=admin", nil)
	adminReq.AddCookie(cookie)
	adminRec := httptest.NewRecorder()
	handler.ServeHTTP(adminRec, adminReq)
	if adminRec.Code != http.StatusOK {
		t.Fatalf("admin launchpad preview expected 200, got %d", adminRec.Code)
	}
	var adminPayload map[string][]map[string]any
	if err := json.NewDecoder(adminRec.Body).Decode(&adminPayload); err != nil {
		t.Fatalf("decode admin launchpad response: %v", err)
	}
	if len(adminPayload["items"]) != 2 {
		t.Fatalf("expected two admin-visible launchpad items, got %#v", adminPayload["items"])
	}
}

func TestLaunchpadManageUpdate(t *testing.T) {
	passwordHash, err := auth.HashPassword("change-me")
	if err != nil {
		t.Fatalf("HashPassword returned error: %v", err)
	}

	handler := NewHandler(Options{
		AdminSource: fakeAdminSource{
			record: bootstrap.AdminRecord{
				Username:     "admin",
				PasswordHash: passwordHash,
			},
		},
		Sessions: session.NewStore(nil),
		Audit:    mustAuditService(t),
		Registry: registry.NewMemoryStore(nil),
	})

	cookie := mustLogin(t, handler)
	serverID := mustCreateResource(t, handler, cookie, "/api/admin/registry/servers", map[string]any{"name": "home-node"})
	serviceID := mustCreateResource(t, handler, cookie, "/api/admin/registry/services", map[string]any{"name": "atlas"})
	instanceID := mustCreateResource(t, handler, cookie, "/api/admin/registry/instances", map[string]any{
		"name":      "atlas-home",
		"serviceId": serviceID,
		"serverId":  serverID,
	})
	endpointID := mustCreateResource(t, handler, cookie, "/api/admin/registry/endpoints", map[string]any{
		"instanceId":  instanceID,
		"protocol":    "https",
		"host":        "atlas.example.com",
		"plannedPort": 443,
	})
	itemID := mustCreateResource(t, handler, cookie, "/api/admin/launchpad/items", map[string]any{
		"endpointId": endpointID,
		"title":      "Atlas",
		"visibility": "public",
		"sortOrder":  10,
	})

	updateBody, _ := json.Marshal(map[string]any{
		"enabled":   false,
		"sortOrder": 99,
	})
	updateReq := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/admin/launchpad/items/%d", itemID), bytes.NewReader(updateBody))
	updateReq.AddCookie(cookie)
	updateRec := httptest.NewRecorder()
	handler.ServeHTTP(updateRec, updateReq)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("update launchpad item expected 200, got %d body=%s", updateRec.Code, updateRec.Body.String())
	}

	manageReq := httptest.NewRequest(http.MethodGet, "/api/admin/launchpad/items", nil)
	manageReq.AddCookie(cookie)
	manageRec := httptest.NewRecorder()
	handler.ServeHTTP(manageRec, manageReq)
	if manageRec.Code != http.StatusOK {
		t.Fatalf("manage launchpad expected 200, got %d", manageRec.Code)
	}
	var managePayload map[string][]map[string]any
	if err := json.NewDecoder(manageRec.Body).Decode(&managePayload); err != nil {
		t.Fatalf("decode manage launchpad response: %v", err)
	}
	if len(managePayload["items"]) != 1 {
		t.Fatalf("expected one managed launchpad item, got %#v", managePayload["items"])
	}
	enabled, _ := managePayload["items"][0]["enabled"].(bool)
	if enabled {
		t.Fatalf("expected managed launchpad item to be disabled after update: %#v", managePayload["items"][0])
	}
}

func TestPortPlanningCreateGenerateAndStatus(t *testing.T) {
	passwordHash, err := auth.HashPassword("change-me")
	if err != nil {
		t.Fatalf("HashPassword returned error: %v", err)
	}

	handler := NewHandler(Options{
		AdminSource: fakeAdminSource{
			record: bootstrap.AdminRecord{
				Username:     "admin",
				PasswordHash: passwordHash,
			},
		},
		Sessions: session.NewStore(nil),
		Audit:    mustAuditService(t),
		Registry: registry.NewMemoryStore(nil),
	})

	cookie := mustLogin(t, handler)
	serverID := mustCreateResource(t, handler, cookie, "/api/admin/registry/servers", map[string]any{
		"name":        "home-node",
		"environment": "home",
		"tags":        []string{"home-group"},
	})
	serviceID := mustCreateResource(t, handler, cookie, "/api/admin/registry/services", map[string]any{"name": "atlas"})
	instanceID := mustCreateResource(t, handler, cookie, "/api/admin/registry/instances", map[string]any{
		"name":        "atlas-home",
		"serviceId":   serviceID,
		"serverId":    serverID,
		"environment": "home",
	})
	otherInstanceID := mustCreateResource(t, handler, cookie, "/api/admin/registry/instances", map[string]any{
		"name":        "atlas-other",
		"serviceId":   serviceID,
		"serverId":    serverID,
		"environment": "home",
	})
	_ = mustCreateResource(t, handler, cookie, "/api/admin/registry/endpoints", map[string]any{
		"instanceId":  otherInstanceID,
		"protocol":    "https",
		"host":        "other.example.com",
		"plannedPort": 8080,
	})

	poolID := mustCreateResource(t, handler, cookie, "/api/admin/ports/pools", map[string]any{
		"name":        "home-pool",
		"environment": "home",
		"rangeStart":  8080,
		"rangeEnd":    8085,
		"exclusions":  []int{8082},
	})

	_ = mustCreateResource(t, handler, cookie, "/api/admin/ports/rules", map[string]any{
		"poolId":       poolID,
		"ruleName":     "atlas-home-rule",
		"matchService": "atlas",
	})

	_ = mustCreateResource(t, handler, cookie, "/api/admin/ports/reservations", map[string]any{
		"poolId":       poolID,
		"instanceId":   otherInstanceID,
		"reservedPort": 8083,
	})

	candidateReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/admin/ports/candidates?instanceId=%d&limit=4", instanceID), nil)
	candidateReq.AddCookie(cookie)
	candidateRec := httptest.NewRecorder()
	handler.ServeHTTP(candidateRec, candidateReq)
	if candidateRec.Code != http.StatusOK {
		t.Fatalf("expected candidate status 200, got %d body=%s", candidateRec.Code, candidateRec.Body.String())
	}
	var candidatePayload map[string][]map[string]any
	if err := json.NewDecoder(candidateRec.Body).Decode(&candidatePayload); err != nil {
		t.Fatalf("decode candidates payload: %v", err)
	}
	ports := extractPorts(candidatePayload["items"])
	if containsPortInt(ports, 8080) || containsPortInt(ports, 8082) || containsPortInt(ports, 8083) {
		t.Fatalf("expected unavailable ports excluded from candidates, got %v", ports)
	}

	// Reserve a conflicting port for current instance and verify status shows conflict.
	_ = mustCreateResource(t, handler, cookie, "/api/admin/ports/reservations", map[string]any{
		"poolId":       poolID,
		"instanceId":   instanceID,
		"reservedPort": 8080,
	})
	statusReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/admin/ports/status?instanceId=%d", instanceID), nil)
	statusReq.AddCookie(cookie)
	statusRec := httptest.NewRecorder()
	handler.ServeHTTP(statusRec, statusReq)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("expected status endpoint 200, got %d body=%s", statusRec.Code, statusRec.Body.String())
	}
	var statusPayload map[string]any
	if err := json.NewDecoder(statusRec.Body).Decode(&statusPayload); err != nil {
		t.Fatalf("decode status payload: %v", err)
	}
	conflicts, ok := statusPayload["conflictingPorts"].([]any)
	if !ok {
		t.Fatalf("expected conflictingPorts field, got %#v", statusPayload)
	}
	if len(conflicts) == 0 {
		t.Fatalf("expected at least one conflicting port, got %#v", statusPayload)
	}
}

func TestSecretMetadataRevealAndCopy(t *testing.T) {
	passwordHash, err := auth.HashPassword("change-me")
	if err != nil {
		t.Fatalf("HashPassword returned error: %v", err)
	}

	handler := NewHandler(Options{
		AdminSource: fakeAdminSource{
			record: bootstrap.AdminRecord{
				Username:     "admin",
				PasswordHash: passwordHash,
			},
		},
		Sessions: session.NewStore(nil),
		Audit:    mustAuditService(t),
		Registry: registry.NewMemoryStore(nil),
	})

	cookie := mustLogin(t, handler)
	secretID := mustCreateResource(t, handler, cookie, "/api/admin/secrets", map[string]any{
		"scopeType": "instance",
		"scopeId":   1001,
		"name":      "db-password",
		"purpose":   "postgres",
		"value":     "super-secret",
	})

	listReq := httptest.NewRequest(http.MethodGet, "/api/admin/secrets", nil)
	listReq.AddCookie(cookie)
	listRec := httptest.NewRecorder()
	handler.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list secrets expected 200, got %d", listRec.Code)
	}
	var listPayload map[string][]map[string]any
	if err := json.NewDecoder(listRec.Body).Decode(&listPayload); err != nil {
		t.Fatalf("decode list secrets payload: %v", err)
	}
	if len(listPayload["items"]) != 1 {
		t.Fatalf("expected one secret metadata item, got %#v", listPayload["items"])
	}
	if _, ok := listPayload["items"][0]["value"]; ok {
		t.Fatalf("secret list should not expose value: %#v", listPayload["items"][0])
	}

	confirmMissingBody, _ := json.Marshal(map[string]any{"confirm": false})
	revealReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/admin/secrets/%d/reveal", secretID), bytes.NewReader(confirmMissingBody))
	revealReq.AddCookie(cookie)
	revealRec := httptest.NewRecorder()
	handler.ServeHTTP(revealRec, revealReq)
	if revealRec.Code != http.StatusBadRequest {
		t.Fatalf("reveal without confirm expected 400, got %d", revealRec.Code)
	}

	confirmBody, _ := json.Marshal(map[string]any{"confirm": true})
	revealReq = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/admin/secrets/%d/reveal", secretID), bytes.NewReader(confirmBody))
	revealReq.AddCookie(cookie)
	revealRec = httptest.NewRecorder()
	handler.ServeHTTP(revealRec, revealReq)
	if revealRec.Code != http.StatusOK {
		t.Fatalf("reveal with confirm expected 200, got %d body=%s", revealRec.Code, revealRec.Body.String())
	}
	var revealPayload map[string]string
	if err := json.NewDecoder(revealRec.Body).Decode(&revealPayload); err != nil {
		t.Fatalf("decode reveal payload: %v", err)
	}
	if revealPayload["value"] != "super-secret" {
		t.Fatalf("unexpected revealed value: %#v", revealPayload)
	}

	copyReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/admin/secrets/%d/copy", secretID), bytes.NewReader(confirmBody))
	copyReq.AddCookie(cookie)
	copyRec := httptest.NewRecorder()
	handler.ServeHTTP(copyRec, copyReq)
	if copyRec.Code != http.StatusOK {
		t.Fatalf("copy with confirm expected 200, got %d body=%s", copyRec.Code, copyRec.Body.String())
	}
}

func TestObservationHealthCheckAndCollectorIngestion(t *testing.T) {
	passwordHash, err := auth.HashPassword("change-me")
	if err != nil {
		t.Fatalf("HashPassword returned error: %v", err)
	}

	handler := NewHandler(Options{
		AdminSource: fakeAdminSource{
			record: bootstrap.AdminRecord{
				Username:     "admin",
				PasswordHash: passwordHash,
			},
		},
		Sessions: session.NewStore(nil),
		Audit:    mustAuditService(t),
		Registry: registry.NewMemoryStore(nil),
	})

	cookie := mustLogin(t, handler)
	serverID := mustCreateResource(t, handler, cookie, "/api/admin/registry/servers", map[string]any{"name": "home-node"})
	serviceID := mustCreateResource(t, handler, cookie, "/api/admin/registry/services", map[string]any{"name": "atlas"})
	instanceID := mustCreateResource(t, handler, cookie, "/api/admin/registry/instances", map[string]any{
		"name":      "atlas-home",
		"serviceId": serviceID,
		"serverId":  serverID,
	})
	endpointID := mustCreateResource(t, handler, cookie, "/api/admin/registry/endpoints", map[string]any{
		"instanceId":  instanceID,
		"protocol":    "https",
		"host":        "atlas.example.com",
		"plannedPort": 8080,
	})

	_ = mustCreateResource(t, handler, cookie, "/api/admin/health-check-targets", map[string]any{
		"endpointId": endpointID,
		"checkUrl":   "https://atlas.example.com/healthz",
	})

	runReq := httptest.NewRequest(http.MethodPost, "/api/admin/health-check-targets/run", nil)
	runReq.AddCookie(cookie)
	runRec := httptest.NewRecorder()
	handler.ServeHTTP(runRec, runReq)
	if runRec.Code != http.StatusOK {
		t.Fatalf("run health checks expected 200, got %d body=%s", runRec.Code, runRec.Body.String())
	}

	_ = mustCreateResource(t, handler, cookie, "/api/admin/collectors", map[string]any{
		"collectorName": "home-agent",
		"token":         "collector-token",
	})

	collectorBody, _ := json.Marshal(map[string]any{
		"endpointId":   endpointID,
		"observedPort": 9090,
		"status":       "up",
	})
	collectorReq := httptest.NewRequest(http.MethodPost, "/api/collector/observations", bytes.NewReader(collectorBody))
	collectorReq.Header.Set("X-Collector-Name", "home-agent")
	collectorReq.Header.Set("X-Collector-Token", "wrong-token")
	collectorRec := httptest.NewRecorder()
	handler.ServeHTTP(collectorRec, collectorReq)
	if collectorRec.Code != http.StatusUnauthorized {
		t.Fatalf("collector ingestion with wrong token expected 401, got %d", collectorRec.Code)
	}

	collectorReq = httptest.NewRequest(http.MethodPost, "/api/collector/observations", bytes.NewReader(collectorBody))
	collectorReq.Header.Set("X-Collector-Name", "home-agent")
	collectorReq.Header.Set("X-Collector-Token", "collector-token")
	collectorRec = httptest.NewRecorder()
	handler.ServeHTTP(collectorRec, collectorReq)
	if collectorRec.Code != http.StatusCreated {
		t.Fatalf("collector ingestion expected 201, got %d body=%s", collectorRec.Code, collectorRec.Body.String())
	}

	summaryReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/admin/observations/summary?instanceId=%d", instanceID), nil)
	summaryReq.AddCookie(cookie)
	summaryRec := httptest.NewRecorder()
	handler.ServeHTTP(summaryRec, summaryReq)
	if summaryRec.Code != http.StatusOK {
		t.Fatalf("observation summary expected 200, got %d body=%s", summaryRec.Code, summaryRec.Body.String())
	}
	var summaryPayload map[string]any
	if err := json.NewDecoder(summaryRec.Body).Decode(&summaryPayload); err != nil {
		t.Fatalf("decode summary payload: %v", err)
	}
	endpoints, ok := summaryPayload["endpoints"].([]any)
	if !ok || len(endpoints) != 1 {
		t.Fatalf("expected one endpoint status, got %#v", summaryPayload)
	}
}

func mustAuditService(t *testing.T) *audit.Service {
	t.Helper()
	svc, err := audit.NewService(&fakeAuditSink{}, func() time.Time { return time.Now().UTC() })
	if err != nil {
		t.Fatalf("audit.NewService error: %v", err)
	}
	return svc
}

func mustLogin(t *testing.T, handler http.Handler) *http.Cookie {
	t.Helper()
	loginBody, _ := json.Marshal(map[string]string{
		"username": "admin",
		"password": "change-me",
	})
	loginReq := httptest.NewRequest(http.MethodPost, "/api/admin/login", bytes.NewReader(loginBody))
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusNoContent {
		t.Fatalf("expected login status 204, got %d", loginRec.Code)
	}
	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected login cookie")
	}
	return cookies[0]
}

func mustCreateResource(t *testing.T, handler http.Handler, cookie *http.Cookie, path string, payload map[string]any) int64 {
	t.Helper()
	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %s expected 201, got %d body=%s", path, rec.Code, rec.Body.String())
	}
	var created map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	id, ok := created["id"].(float64)
	if !ok {
		t.Fatalf("expected id field in create response, got %#v", created)
	}
	return int64(id)
}

func mustCreateWithStatus(t *testing.T, handler http.Handler, cookie *http.Cookie, path string, payload map[string]any, status int) {
	t.Helper()
	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != status {
		t.Fatalf("create %s expected %d, got %d body=%s", path, status, rec.Code, rec.Body.String())
	}
}

func extractPorts(items []map[string]any) []int {
	ports := make([]int, 0, len(items))
	for _, item := range items {
		if value, ok := item["port"].(float64); ok {
			ports = append(ports, int(value))
		}
	}
	return ports
}

func containsPortInt(values []int, target int) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
