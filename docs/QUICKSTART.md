# Quick Start Guide

Get Goscratch running locally in 5 minutes.

## Prerequisites

- Go 1.27+
- Docker and Docker Compose
- make

## Steps

### 1. Clone the repository

```bash
git clone https://github.com/14mdzk/goscratch.git
cd goscratch
```

### 2. Install development tools

```bash
make install-tools
```

This installs: air (hot-reload), golangci-lint, sqlc, and golang-migrate.

### 3. Start PostgreSQL

```bash
make docker-up
```

Waits for PostgreSQL to be ready via `pg_isready`.

### 4. Run database migrations

```bash
make migrate-up
```

Creates the `users`, `audit_logs`, and `casbin_rules` tables.

### 5. Seed test data

```bash
make seed
```

Creates three test users with roles:

| Email | Password | Role |
|-------|----------|------|
| `superadmin@example.com` | `password123` | superadmin |
| `admin@example.com` | `password123` | admin |
| `user@example.com` | `password123` | viewer |

Also seeds 17 default permissions for RBAC.

### 6. Configure `.env` and start the API server

```bash
cp .env.example .env
# Edit .env and set a random 32+ byte JWT_SECRET (openssl rand -base64 48).
# Note: .env.example sets REDIS_ENABLED=false for Postgres-only local dev.
make dev
```

The server starts at http://localhost:8080 with hot-reload enabled.

### 7. Verify it works

```bash
curl http://localhost:8080/healthz/live
```

Expected response:
```json
{"status":"alive","timestamp":"..."}
```

### 8. Browse the API docs

Open http://localhost:8080/docs in your browser. This loads the Scalar API reference with all 34 endpoints documented.

### 9. Try logging in

```bash
curl -s -X POST http://localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"admin@example.com","password":"password123"}' | jq .
```

Copy the `access_token` from the response.

### 10. Make an authenticated request

```bash
curl -s http://localhost:8080/users/me \
  -H "Authorization: Bearer <your-access-token>" | jq .
```

## Optional: Enable additional services

To start Redis and RabbitMQ alongside PostgreSQL:

```bash
make docker-full
```

Then set the feature flags in `.env`:

```bash
cp .env.example .env
# Edit .env:
# REDIS_ENABLED=true
# QUEUE_BACKEND=rabbitmq  # durable tier (needs a broker)
# RABBITMQ_ENABLED=true
```

Restart the server to pick up the changes.

## Optional: Start the background worker

In a separate terminal:

```bash
make dev-worker
```

Requires RabbitMQ to be enabled and running.

## Secure-defaults checklist

Required for any non-local environment (staging, production) and for anyone upgrading from v1.0 → v1.1. The application **fails to boot** if items 1–4 are not satisfied. The remaining items prevent silent security regressions.

| # | Setting | Required value | Why |
|---|---------|---------------|-----|
| 1 | `JWT_SECRET` | Non-empty, **not** equal to the placeholder `your-super-secret-key-change-in-production`, and **≥ 32 bytes**. Generate with `openssl rand -base64 48`. | `app.New` hard-fails at startup otherwise. The committed placeholder is detected by exact match. |
| 2 | `JWT_ISSUER` and `JWT_AUDIENCE` | Both non-empty. The defaults in `config/config.default.json` are non-empty; do not override them with empty strings. | `Config.Validate` rejects empty values. Tokens are unconditionally validated against `iss` and `aud`. |
| 3 | `DB_SSL_MODE` | `require` (default) for production. Local dev with the bundled compose stack: set `DB_SSL_MODE=disable` explicitly. | Default flipped from `disable` → `require` in v1.1. |
| 4 | `REDIS_ENABLED` | `true` for any environment that issues real refresh tokens. | Auth (`/auth/login`, `/auth/refresh`) is **fail-closed** on the cache: with Redis disabled or unreachable, login returns 500. A `SECURITY WARNING` is logged at boot when Redis is disabled. |
| 5 | `SERVER_TRUSTED_PROXIES` | CSV of CIDRs for any reverse proxy in front of the API (Nginx, ALB, Cloudflare). Leave empty if the API is exposed directly. | Without this set, Fiber will not honour `X-Forwarded-For`, so per-IP rate limits and audit IPs reflect the proxy address, not the real client. With this set incorrectly, a hostile client can spoof their IP via the header. |
| 6 | `SERVER_PROXY_HEADER` | `X-Forwarded-For` (default when `SERVER_TRUSTED_PROXIES` is set). Override only if the proxy uses a different header. | Header is only honoured when the connecting peer is a trusted proxy. |
| 7 | `METRICS_PORT` | Any free port. The `/metrics` endpoint binds to `127.0.0.1:<port>` on a separate listener — **not** the public Fiber listener. | Operators must scrape from inside the host (Prometheus on the same machine, sidecar, or SSH tunnel). Exposing `/metrics` publicly is a known reconnaissance vector. |
| 8 | Refresh tokens | Existing v1.0 refresh tokens are invalidated by the v1.1 dual-key design. All users must re-login after the upgrade. | Communicate this to clients before deploying. |
| 9 | `QUEUE_BACKEND` & `WORKER_IN_PROCESS` | `goroutine` + `true` for single-instance apps, or `rabbitmq` + `false` + external `cmd/worker` for durable multi-replica workloads. | `app.New` fails boot on invalid combinations or unreachable RabbitMQ (`ADR-010` / `ADR-012`). |
| 10 | `STORAGE_MODE` & `S3_BUCKET` | `s3` + non-empty `S3_BUCKET` for multi-replica deployments (never `local` across pods). | Boot fails fast when `storage.mode="s3"` fails initialization (`ADR-012`). |
| 11 | `TRACING_INSECURE` | `false` whenever `TRACING_ENABLED=true` in production. | `config/config.default.json` sets `true` for plaintext local collectors; set `false` for TLS in production. |

After applying changes, restart the API and confirm:

```bash
curl -s http://localhost:8080/healthz/live
# {"status":"alive","timestamp":"..."}
```

## Upgrading to v1.3

- `GET /health` is removed (deprecated since v1.2). Move probes and
  healthchecks to `/healthz/live` (liveness) / `/healthz/ready` (readiness).
- `queue.backend` is now required: set it explicitly (`goroutine` for
  zero-infrastructure dev, `rabbitmq` + external `cmd/worker` for
  production) and ensure `worker.in_process` matches. The API fails boot
  on an unreachable broker instead of silently falling back.
- Rotating `JWT_SECRET` without dropping sessions: set
  `JWT_SECRET_PREVIOUS` to the old value during the overlap window (see
  `docs/RUNBOOK.md` §1), then clear it after old tokens expire.

## Upgrading to v1.4

- **Fail-fast Redis & S3 (`ADR-012`):** `redis.enabled: true` (default) and `storage.mode="s3"` now fail boot when unreachable or misconfigured (empty `S3_BUCKET` or unknown `storage.mode`), instead of silently falling back to `NoOpCache` or local disk.
- **Optional PostGIS & `postgres:18` default (`ADR-013`):** Exported `pkg/geoutil` and internal `internal/shared/domain/geo` are removed from `main` (preserved on branch `archive/postgis-v1.x` and tag `v1.3-postgis`; see `docs/recipes/postgis.md` to restore). `000004_postgis.{up,down}.sql` are now continuous `SELECT 1;` no-op stubs and Compose/testutil default to multi-arch Debian `postgres:18`. Existing prod Compose deployments moving `postgres_data:/var/lib/postgresql/data` → `/var/lib/postgresql` must run `DROP EXTENSION IF EXISTS postgis_topology; DROP EXTENSION IF EXISTS postgis;` (if unused) + `pg_dumpall`, tear down and recreate the named volume (`docker compose down && docker volume rm <project>_postgres_data`), start `postgres:18`, and restore — do **not** run `docker volume prune` until the restore is verified.
- **OTLP tracing TLS:** Set `TRACING_INSECURE=false` when `TRACING_ENABLED=true` in production.

Then verify Prometheus is reachable on the **internal** port only:

```bash
curl -s http://127.0.0.1:9090/metrics | head -1
# Should succeed locally; should fail from outside the host.
```

Full release notes for v1.1.0 are in [`CHANGELOG.md`](../CHANGELOG.md). Historical v1.x audit trail: branch `archive/audit-v1.x`.

## Next steps

- Read the feature specs in `docs/features/`
- Review architecture decisions in `docs/adr/`
- Add your own modules following `internal/module/user/` as reference
- Run `make test` to verify all tests pass
