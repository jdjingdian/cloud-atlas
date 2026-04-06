# Cloud Atlas Test Coverage Summary

## Scope

This summary focuses on MVP core logic required by OpenSpec change `add-infra-service-registry`.

## API Unit/Integration Coverage

- Auth/session/audit baseline:
  - `apps/api/internal/httpserver/server_test.go`
  - `apps/api/internal/session/store_test.go`
  - `apps/api/internal/audit/service_test.go`
- Registry:
  - `apps/api/internal/registry/store_test.go`
  - server flow checks in `apps/api/internal/httpserver/server_test.go`
- Launchpad:
  - `apps/api/internal/launchpad/store_test.go`
  - API boundary tests in `apps/api/internal/httpserver/server_test.go`
- Port planning:
  - `apps/api/internal/portplan/store_test.go`
  - API boundary tests in `apps/api/internal/httpserver/server_test.go`
- Secret governance:
  - `apps/api/internal/secret/store_test.go`
  - metadata/reveal/copy permission + audit path checks in `apps/api/internal/httpserver/server_test.go`
- Runtime observation:
  - `apps/api/internal/observation/store_test.go`
  - health-check run + collector ingestion contract checks in `apps/api/internal/httpserver/server_test.go`

## Web Behavior Coverage

- Launchpad visibility and grouping:
  - `apps/web/tests/launchpad-visibility.test.mjs`
- Homepage dual-mode model:
  - `apps/web/tests/homepage-mode.test.mjs`

## Gaps To Track

- No browser E2E tests yet (current checks are API tests + unit behavior tests).
- No load/performance tests for observation ingestion bursts.
- No persistence-level tests against SQLite tables yet (current stores are in-memory MVP stores).
