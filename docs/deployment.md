# Cloud Atlas Deployment Guide

## 1. Prerequisites

- OS with Go toolchain and Node.js installed.
- A private host/network location (home lab, private VPS, or intranet) preferred.
- Reverse proxy (Caddy/Nginx/Traefik) recommended for HTTPS termination.

## 2. Required Environment Variables

API runtime:

- `CLOUD_ATLAS_HTTP_ADDR` (example: `:8080`)
- `CLOUD_ATLAS_DATA_DIR` (example: `./apps/api/data`)
- `CLOUD_ATLAS_ADMIN_USERNAME`
- `CLOUD_ATLAS_ADMIN_PASSWORD`
- `CLOUD_ATLAS_MASTER_KEY_HEX` (64 hex chars, 32-byte key)

Web runtime should point requests to the API service through the same trusted domain/reverse proxy path.

## 3. HTTPS and Private-Network Recommendations

- Prefer private network exposure first (Tailscale/WireGuard/intranet).
- If exposing to the public internet, require HTTPS and disable plain HTTP.
- Place API and Web behind one reverse proxy domain with TLS certificates.
- Keep admin routes restricted to authenticated users only.

## 4. Master Key Management

- Never store `CLOUD_ATLAS_MASTER_KEY_HEX` in source control.
- Store key in deployment secret manager / environment secret file.
- Back up the key out-of-band (offline password manager or encrypted vault).
- If key is lost, encrypted secret values cannot be decrypted.
- Rotation strategy (MVP):
  1. Export + decrypt secrets using old key in controlled maintenance window.
  2. Re-encrypt and re-import with new key.
  3. Update runtime env and restart services.

## 5. Data Backup and Restore

Current MVP writes runtime artifacts under `apps/api/data` (or configured `CLOUD_ATLAS_DATA_DIR`).

Back up at minimum:

- `admin.json`
- `audit.log`
- database/data files when SQLite persistence is enabled in runtime configuration

Recommended backup routine:

1. Stop write traffic briefly (or run with consistent snapshot strategy).
2. Copy data directory to timestamped backup.
3. Verify backup checksum and restore test in a staging environment.

Restore steps:

1. Stop API process.
2. Replace data directory with selected backup snapshot.
3. Restore same master key (`CLOUD_ATLAS_MASTER_KEY_HEX`) used at backup time.
4. Start API and run smoke tests (`healthz`, admin login, key feature endpoints).

## 6. Post-Deploy Smoke Checklist

1. `GET /healthz` returns `200`.
2. Admin login succeeds with bootstrap credentials.
3. Registry create/search/detail APIs work.
4. Launchpad public/admin views behave as expected.
5. Port planning candidate generation excludes conflicts.
6. Secret list is masked; reveal requires explicit confirm.
7. Observation summary exposes freshness + drift status.
