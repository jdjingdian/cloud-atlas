# Cloud Atlas Development

This repository uses a split app layout:

- `apps/web`: Next.js + TypeScript web app
- `apps/api`: Go API service

## Testing First Workflow

Before implementing feature logic:

1. Write unit tests for the intended behavior.
2. Implement the smallest code to make tests pass.
3. Run self-check for changed behavior and record uncovered risks.

## Test Directory Conventions

- Web tests: `apps/web/tests/*.test.mjs`
- API tests: `apps/api/internal/**/**/*_test.go`

## Local Commands

- API tests: `cd apps/api && go test ./...`
- Web tests: `cd apps/web && node --test tests/**/*.test.mjs`
- Run API locally:
  - `cd apps/api`
  - `CLOUD_ATLAS_ADMIN_USERNAME=admin`
  - `CLOUD_ATLAS_ADMIN_PASSWORD=change-me`
  - `CLOUD_ATLAS_MASTER_KEY_HEX=<64-hex>`
  - `go run ./cmd/server`

