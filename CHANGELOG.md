# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Added

- Structured notification metadata: added optional `Data map[string]string` (`data,omitempty`) to `port.NotificationMessage` (`internal/port/notification.go`) and `handlers.NotificationPayload` (`internal/worker/handlers/notification_handler.go`) for deep links, entity IDs, and push metadata (`docs/features/notifications.md`).
- Multi-instance SSE Redis broker, per-user targeting, and stream heartbeat: added `SubscribeUser` and `SendToUser` to `port.SSEBroker` (`internal/port/sse.go`), `internal/adapter/sse/broker.go`, and `internal/adapter/sse/noop.go` for multi-tab private user delivery without topic wildcard leaks; added `internal/adapter/sse/redis_broker.go` (`sse:events:v1`) for cross-replica fan-out over Redis Pub/Sub with fail-fast startup (`sse.backend`, `SSE_BACKEND`, `sse.redis_channel`, `SSE_REDIS_CHANNEL`); added `SSE_HEARTBEAT_INTERVAL_SEC` (`: ping\n\n`), `X-Accel-Buffering: no`, multi-line `data:` formatting, and optional mutually-exclusive `user_id` targeting on `POST /api/sse/broadcast` (`internal/module/sse/handler/sse_handler.go`, `internal/module/docs/openapi.yaml`, `docs/features/sse.md`, `deploy/docker/.env.example`).

## [1.4.0] - 2026-11-30 — Architecture hardening, optional PostGIS, full CRUD scaffold, deploy & CI parity

Post-v1.3 hardening and starter-kit polish release: modularized app wiring, single injected JWT auth middleware, fail-fast Redis/S3 startup (`ADR-012`), segregated narrow ports (`Transactor`, `RateLimiter`, `Enforcer`, `PolicyEnforcer`), bounded shutdown phases, configurable OTLP TLS (`TRACING_INSECURE`), archived v1.x audit trail (`archive/audit-v1.x`) and optional PostGIS (`ADR-013`, `archive/postgis-v1.x` / `v1.3-postgis`, multi-arch `postgres:18`), full 10-file CRUD module scaffold, aligned quickstart/deploy/Nginx/Prometheus configs on `:8080`, 100% handler coverage on `auth`/`user`/`job`, and PostgreSQL + scaffold smoke CI gates.

### Changed

- Role port segregation & configurable OTLP TLS: extracted `port.PolicyEnforcer` (`Enforcer` + `PolicyManager` without adapter lifecycle) in `internal/port/authorizer.go` and narrowed `internal/module/role` and `internal/module/role/usecase` to depend on `port.PolicyEnforcer`; added `observability.tracing.insecure` (`TRACING_INSECURE`) to `TracingConfig`, `observability.TracerConfig`, `initTracer`, `config/config.default.json` (`true` for local dev), `deploy/docker/.env.example` (`# TRACING_INSECURE=false`), and `docs/features/observability.md`; aligned `InitTracer` resource schema URL with `resource.Default().SchemaURL()` (fixing an OTel SDK `SchemaURL` merge failure when tracing is enabled), covered by unit tests in `internal/platform/observability/tracer_test.go`. **Operator note:** Production deployments enabling OTLP tracing should set `TRACING_INSECURE=false` so spans export over TLS rather than inheriting the `config/config.default.json` local-dev `true` setting.
- Handler unit tests, testutil JWT claims, & CI Postgres/scaffold gates: rewrote `internal/module/{auth,user,job}/handler/*_test.go` to test real `NewHandler(...)` Fiber handlers against stub usecases; populated `Issuer`/`Audience` claims in `testutil.GenerateAccessToken` to match `AuthConfigFromJWT(TestJWTConfig())`; switched `internal/module/user/repository/user_repository_test.go` from hardcoded `localhost:5432` to hermetic `testutil.StartPostgres`; added `Integration (Postgres)` and a `cmd/scaffold` compile/test smoke check to `.github/workflows/ci.yml`.
- Deploy, quickstart & tooling parity: aligned default port/env docs (`8080` / `SERVER_PORT` / `METRICS_PORT`), `Go 1.27+`, `.env` quickstart setup (`JWT_SECRET` + `REDIS_ENABLED=false`), and `/healthz/live` response (`"alive"`) across `README.md`, `docs/QUICKSTART.md`, and `.env.example`; fixed `deploy/docker/docker-compose.prod.yml` (`redis:8.6-alpine` and `${SERVER_PORT:-8080}` API healthcheck), rewrote `deploy/docker/.env.example` using actual `config.go` `env` tags, aligned `deploy/nginx/nginx.conf` (`api:8080`, `/healthz/`, `/auth/`, `/`), updated `deploy/docker/observability/prometheus.yml` (`:9090`), pinned `golangci-lint/v2@v2.15.0` in `Makefile` (`install-tools`), and added `lint-migration-fixture.sh` to `.github/workflows/ci.yml`.
- Optional PostGIS (ADR-013, `#147`): archived original `000004_postgis.{up,down}.sql` alongside `internal/shared/domain/geo` and `pkg/geoutil` on branch `archive/postgis-v1.x` and tag `v1.3-postgis`; replaced `migrations/000004_postgis.{up,down}.sql` (and the `internal/platform/testutil/migrations/` mirror) with `SELECT 1;` no-op stubs so v1.2 (v4) and v1.3 (v5) databases migrate continuously; switched default Postgres images in `docker-compose.yml`, `deploy/docker/docker-compose.prod.yml`, `internal/platform/testutil/containers.go`, and `migrations/migrate_test.go` to multi-arch Debian `postgres:18` (omitting `platform:` and preserving `glibc` collation parity); aligned prod Compose's `PGDATA` volume mount to `/var/lib/postgresql`; added opt-in `docs/recipes/postgis.md` and unit tests in `internal/platform/database/postgres_test.go`. **Operator note:** Before pulling the updated prod Compose file on an existing deployment (where the prior PG 18 image likely stored data in an anonymous `/var/lib/postgresql` volume rather than `postgres_data:/var/lib/postgresql/data`), run `DROP EXTENSION IF EXISTS postgis_topology; DROP EXTENSION IF EXISTS postgis;` if no spatial columns are in use, take a `pg_dumpall` backup (optionally check mounts via `docker inspect goscratch-prod-postgres --format '{{json .Mounts}}'`), tear down and remove any existing named volume (`docker compose down && docker volume rm <project>_postgres_data`), start `postgres:18`, and restore the dump — do **not** run `docker volume prune` until the restore is verified, as the old anonymous volume holds the only on-disk copy. For local dev, run `docker compose down -v` before starting `postgres:18`.
- Module scaffold upgrade (`make new-module`): upgraded `cmd/scaffold` templates to generate a full clean-architecture CRUD module (`domain`, `dto`, `repository`, SQLC `queries/*.sql`, `usecase` with `port.Repo` + `port.Transactor` + cursor pagination, `handler` with `validator`/`response` helpers, `module.go` with `port.Enforcer` + injected `authMiddleware`, and unit test suites for handler + usecase).
- Archive internal audit trail: moved historical v1.0–v1.3 `docs/audit/` files (45 files) to branch `archive/audit-v1.x` and removed them from `main` so starterkit cloners start with a clean `docs/` directory; updated active links in `README.md`, `docs/QUICKSTART.md`, `deploy/docker/cron-dispatch/README.md`, `.github/dependabot.yml`, `AGENTS.md`, and `.claude/CLAUDE.md`.
- Dependency & CI vulnerability fix: bumped Go toolchain to `1.27.4` (clearing `GO-2026-6859` and `GO-2026-6809`) and `github.com/andybalholm/brotli` to `v1.2.7` (clearing `GO-2026-6888`); updated `Dockerfile` builder image to `golang:1.27.4-alpine`, fixed `Dockerfile` `EXPOSE`/`HEALTHCHECK` to target `/healthz/live` on `${SERVER_PORT:-8080}`, added configurable `app.log_format` (`LOG_FORMAT`, default `"json"`), and synced `AGENTS.md` wiki path and `README.md` healthcheck endpoints.
- Segregated shared ports: extracted `port.RateLimiter` (`SlidingWindowAllow`) from `port.Cache` for `middleware.RateLimit` and `module/auth`; split `port.Authorizer` into composable `port.Enforcer` + `port.PolicyManager` + lifecycle, narrowed `middleware/authz` and `user`/`sse`/`job`/`audit` modules to `port.Enforcer`, and switched authz middleware to call `EnforceWithContext(c.UserContext(), ...)`.
- Shutdown phase budget enforcement: `App.Shutdown` now executes each phase inside a goroutine bounded by `phaseCtx.Done()`, ensuring hung non-context-aware `Close()` calls (e.g., adapters or SSE) time out at their budget slice without starving database close or final tracer flush; fixed duplicate phase comment numbering and added regression test `TestApp_Shutdown_HungAdapterDoesNotStarveLaterPhases`.
- Clean-architecture boundary & wiring cleanup: introduced `port.Transactor`, exported `user/usecase.UserRepo`, and removed concrete `database`/`repository`/`pgxpool` imports from `internal/module/user` and `internal/module/user/usecase`; wired the single `sharedUserRepo` into both `auth.NewModule` and `user.NewModule`; replaced the unchecked `uc.(usecase.Revoker)` runtime type assertion in `internal/module/auth/module.go` with compile-time `auth/usecase.Service`.
- Fail-fast infrastructure startup: when `redis.enabled=true` and Redis is unreachable, or when `storage.mode="s3"` and S3 initialization fails (including empty `storage.s3.bucket`), boot now returns an error instead of silently falling back to `NoOpCache` or local disk. Unsupported `storage.mode` values are also rejected. **Operator note:** `redis.enabled` defaults to `true` in `config/config.default.json`, so ensure Redis is reachable or explicitly set `REDIS_ENABLED=false`.
- Auth middleware injection: build the JWT `middleware.Auth` handler once in `internal/platform/app/modules.go` via `middleware.AuthConfigFromJWT(cfg.JWT)` and inject it into all 7 protected modules (`auth`, `user`, `role`, `storage`, `sse`, `job`, `audit`), removing repeated `jwtSecret`/`jwtPreviousSecret` constructor plumbing and fixing a bug where custom `JWT_ISSUER` / `JWT_AUDIENCE` values were ignored by module middleware.
- App wiring refactor: split `internal/platform/app/app.go` into cohesive `infra.go`, `http.go`, and `modules.go` files; deduplicated worker handler registration via `handlers.RegisterDefault`; replaced hardcoded tracing `ServiceVersion` (`"1.0.0"`) with build-time `internal/platform/version.Version` wired via `ldflags` in `Makefile` and `Dockerfile`.
- Repo hygiene: track `AGENTS.md` for team/agent workflow consistency and ignore ephemeral AI tooling directories and local worktrees (`.claude/worktrees/`, `.claude/scheduled_tasks.lock`, `.claude/settings.local.json`, `.codex/`, `.commandcode/`, `.muse/`, `.worktrees/`).

### Removed

- **BREAKING:** Removed exported `pkg/geoutil` and internal `internal/shared/domain/geo` from `main` (ADR-013, `#147`); archived intact on branch `archive/postgis-v1.x` and tag `v1.3-postgis`. See `docs/recipes/postgis.md` to restore.

## [1.3.0] - 2026-10-17 — Developer tooling, spec generation, spatial primitives

Tooling release: module/migration generators, a drift-gated hand-edited OpenAPI spec (generator evaluated and rejected in ADR-011), spatial primitive types with EWKB + GeoJSON + Haversine, an admin audit-log query endpoint, JWT-secret overlap rotation, worker trace propagation, a k6 load baseline, and CI quality gates (coverage-drop, openapi-drift, migration-fixture). One removal: the deprecated `GET /health` alias is gone (use `/healthz/live`). Operators upgrading should read the Changed entries below — `queue.backend` is now required and RabbitMQ-unreachable fails boot.

### Added

- RabbitMQ hardening (v1.3, #94): publisher-side reconnect (connection NotifyClose marks the cached channel dead; next publish redials once and retries once, original error on failure), held retry across `min(1s*2^(attempts-1),60s)` backoff with jitter, and DLQ parking (`<queue>.dlq`, durable) for exhausted/undecodable/unhandled jobs with broker-UI replay (RUNBOOK §9). No redrive tooling, no new config keys.

- Casbin Redis watcher wiring (v1.3, D2/D3): policy writes propagate to peer pods immediately when Redis and authorization are both enabled; a watcher failure warns and continues on the 5-minute backstop reload. Every watcher event path flushes the decision cache (covered by regression tests).

- Queue backend spectrum (v1.3, #84/#90): `queue.backend` (`goroutine` | `rabbitmq` | `redis`-reserved) with a `GoroutineQueue` in-memory tier (zero infrastructure, best-effort durability) and an in-process worker that starts before the HTTP listener with its own shutdown drain phase. ADR-010; spec: `docs/features/background-jobs.md`.
- Notification system (v1.3 Phase 2, #72): pluggable `port.NotificationSender` with webhook and NoOp backends (`internal/adapter/notification/`), a `notification.send` worker handler (`internal/worker/handlers/notification_handler.go`), and `notification.enabled` / `notification.webhook_url` config keys (`NOTIFICATION_ENABLED`, `NOTIFICATION_WEBHOOK_URL`). Jobs dispatch through the existing `/api/jobs/dispatch` API; `notification.send` is re-added to the job-type registry. Spec: `docs/features/notifications.md`.

- Admin audit-log query endpoint (v1.3, Tier E4): `GET /audit/logs` (Auth + `audit:read` permission) with `action` / `user_id` / `resource` / `resource_id` / `start_time` / `end_time` filters and forward-only keyset pagination (`cursor`, `limit` default 50 max 100, opaque `(created_at, id)` cursor minted by `port.EncodeAuditCursor`). Invalid cursor/time → 400. Migration `000005` seeds the `admin → audit read` Casbin policy row; spec entry in `internal/module/docs/openapi.yaml` (drift-gated).

- CI coverage drop gate (v1.3, Tier F4): the `test` job uploads its `coverage.out` as a `coverage-profile` artifact, and a new PR-only `coverage-gate` job compares the PR total against the latest successful `main` run via `scripts/check-coverage-drop.sh`, failing the PR on a drop of more than 1 percentage point. No baseline artifact yet (first run after merge) warns and passes by design.

- k6 load baseline harness (v1.3, Tier F2): `k6/baseline.js` + `make k6-baseline` — login once in `setup()`, then a 4-VU upload → download → delete loop paced at ~72 req/min under the default 100 req/min sliding-window limiter (self-cleaning, no residue). Local-dev floor: p99 ≈ 7 ms at ~1 req/s, 0% failed. Runbook + numbers in `k6/README.md`; not a CI gate (needs a live seeded stack).

- GeoJSON marshaling for spatial primitives (v1.3, Tier C3): `geo.Point` / `geo.Polygon` gain RFC 7946 `MarshalJSON` / `UnmarshalJSON` (Lon-first, no altitude). Decode validates through the existing constructors, so range/closure violations return the specific sentinels; `ErrInvalidGeoJSON` covers wrong-type/malformed shapes (syntactically-invalid JSON still surfaces as `*json.SyntaxError` from encoding/json, which never reaches the method).

- `pkg/geoutil` Haversine helper (v1.3, Tier C4): `Haversine(a, b geo.Point) geo.Distance` on the IUGG mean radius with the atan2 formulation (stable for coincident/antipodal points). `(BoundingBox).Contains` already exists as a `geo` method since C1 and is not duplicated. Stdlib only.

- Retired duplicate OpenAPI spec (v1.3, Tier B execution): `docs/openapi.yaml` (unreferenced by code) is deleted after folding its health content into the canonical `internal/module/docs/openapi.yaml` — full `/healthz/ready` description plus the previously missing `503` response, richer `/healthz/live` prose, and a corrected `HealthCheckResponse.status` enum (`[ready, alive, degraded]`; the old enum omitted the real 503 value).

- Schema-aware OpenAPI drift gate (v1.3, Tier B execution): `cmd/openapi-drift` now also validates the spec document via kin-openapi v0.149.0 (valid OpenAPI 3.0.x, all `$ref`s resolve, operations complete) under the same exit-1 gate. Tooling-only dependency; no server runtime change. govulncheck clean.

- OpenAPI auth/storage reconciliation (v1.3, Tier B execution): `POST /auth/login` and `/auth/refresh` document their `429` + fail-closed `503` and `X-RateLimit-*` response headers; `POST /auth/logout` documents its `bearerAuth` + `401`; `POST /files/upload` documents its `415`; new shared `ServiceUnavailable` / `UnsupportedMediaType` responses and `X-RateLimit-*` header definitions; `TooManyRequests` example corrected to `RATE_LIMIT_EXCEEDED`; global-limiter paragraph in the info description.

### Changed

- Removed the deprecated `GET /health` liveness alias (v1.3, Tier D1; deprecated since v1.2). Use `GET /healthz/live`. Operator action: update container healthchecks, reverse-proxy locations, and monitoring probes — `deploy/docker/docker-compose.prod.yml` and `deploy/nginx/nginx.conf` already track the new path.

- Queue config: `rabbitmq.enabled` is now a deprecated alias (applies only when `queue.backend` is unset); the dead `worker.enabled` key is deleted and `worker.in_process` is required with the `goroutine` backend. Operator action: set `queue.backend` explicitly and ensure `worker.in_process` matches the backend matrix (`goroutine`+in-process, `rabbitmq`+external `cmd/worker`); unreachable RabbitMQ brokers now fail boot instead of silently falling back to NoOp.

### Fixed

- Job dispatch ID mismatch (#96): `Dispatch` constructed the queued job and the response ID separately, so audit `resource_id` could not be joined to the queued message's `id` or worker `job_id` logs. The job is now constructed once and published via `PublishRaw`; response ID, audit `resource_id`, and queued message ID are the same value. Covered by a regression test asserting response ID == encoded message ID.
- Audit cleanup progress cap (#98): `audit.cleanup` deleted in 1000-row batches in an unbounded loop (bounded only by the 5-minute handler timeout). Each run now stops after 60 batches (60k rows); the remainder drains on the next scheduled run. The completion log carries `batches`, `capped`, and `duration_ms`. No config change; the handler's DB dependency is now a narrow `Exec` interface (`*pgxpool.Pool` still satisfies it).
- Atomic refresh-token revocation (#97): `RedisCache.DeleteByPrefix` (used by password-change session revocation) ran a client-side SCAN + DEL loop where a mid-loop failure left a partial revocation. It now runs a single server-side Lua sweep (SCAN loop + batched DEL inside one `EVAL`), so the call either fully applies or fully fails and the caller retries idempotently. Refresh rotation keeps its delete-old-then-write-new order deliberately (fail-closed; documented in code).
- PostGIS down migration (Tier F1): `000004_postgis.down.sql` failed with `cannot drop extension postgis because ... postgis_topology depends on it` — the first live run of the new round-trip test caught it. The down migration now drops `postgis_topology` first. New integration test `TestMigrations_UpDownRoundTrip` (`go test -tags=integration ./migrations/`) applies all ups against a fresh PostGIS container, rolls all the way down, and asserts the public schema is empty apart from `schema_migrations`.
- Non-silent audit INSERT logging (Tier E5): every usecase audit decorator calls `auditor.Log` best-effort, so a failed INSERT vanished silently. The Postgres auditor is now wrapped in a `LoggingAuditor` at wiring time that emits a structured error log (action/resource/resource_id) on every INSERT failure. Failure-entry coverage itself already existed (e.g. failed logins write `outcome=failed` rows).
- Test migration fixture sync + drift gate (#119): `internal/platform/testutil/migrations/` had drifted from `migrations/` (missing `000004_postgis`, stale `000003` seed row), so integration DBs differed from prod. The copy is re-synced and `make lint` now fails on any drift via `scripts/lint-migration-fixture.sh`.
- Worker trace-context propagation (Tier E1): `Dispatch` records the dispatch span's W3C `traceparent` on the job; the worker extracts it and runs each handler in a `job <type>` span (attributes `job_id`/`job_type`/`attempt`, errors recorded), so worker spans link to the dispatch trace. `cmd/worker` initializes the OTLP tracer when enabled.
- `JWT_SECRET` overlap rotation (Tier E3): new `JWT_SECRET_PREVIOUS` key (`previous_secret`). During the window the middleware accepts tokens signed by either secret and always signs with the current one, so rotation loses no sessions; refreshes migrate sessions onto the new key automatically. RUNBOOK §1 rewritten for the overlap procedure. Operator action: set `JWT_SECRET_PREVIOUS` to the old value when rotating, clear it after old tokens expire.

## [1.2.0] - 2026-07-08

### Added

- `make new-module name=<name>` — module scaffold generator (`cmd/scaffold`). Running the target produces `internal/module/<name>/{domain,usecase,handler}/` with compilable Go stubs and paired table-driven test skeletons, following the canonical shape of the `user` and `auth` modules. Templates are embedded into the binary via `embed.FS`; the module path is read from `go.mod` so import paths stay correct on forks. Name validation rejects Go reserved words and collisions with existing directories. Closes v1.3 roadmap row A1.
- `internal/shared/domain/geo` — spatial primitive value types: `Point{Lon, Lat float64}` (Lon-first, matching PostGIS/GeoJSON/WKT convention), `BoundingBox{Min, Max Point}` with inclusive `Contains` check, `Polygon{Exterior []Point; Holes [][]Point}` with ring-closure and minimum-point validation, and `Distance{Meters float64}` with `Kilometer`, `Mile`, `NauticalMile` constants and unit-conversion helpers. All types are pure value types with no external dependencies. pgx round-trip (WKB), GeoJSON marshaling, and spatial helpers are deferred to wave 2 (C2/C3/C4). Closes v1.3 roadmap row C1.
- `geo.Point` pgx round-trip — `Point.EncodeEWKB()` / `Point.DecodeEWKB()` encode and decode SRID-4326 EWKB (little-endian, 25 bytes); `Point.Value()` implements `driver.Valuer` and returns a lowercase hex-encoded EWKB string so that pgx v5 binds the parameter with OID 25 (text), which PostGIS accepts as geography text input (raw `[]byte` would route as bytea OID 17 and PostGIS rejects it with "parse error - invalid geometry"); `Point.Scan(src any)` implements `sql.Scanner` and handles both binary (raw EWKB `[]byte`) and text (hex-encoded EWKB string) protocol forms. `EncodeEWKB` rejects NaN/±Inf with `ErrNaNOrInf`. `DecodeEWKB` accepts little- or big-endian WKB with or without SRID flag; rejects non-Point geometry types and any SRID-tagged EWKB whose SRID is not exactly 4326 (SRID=0 with SRID flag is also rejected as ambiguous) with `ErrInvalidWKB`. No new imports beyond the standard library. Verified by a build-tagged integration test (`//go:build integration`) that round-trips eight coordinate pairs through a live `postgis/postgis:18-master` testcontainer using the production query shape (`INSERT … VALUES ($1)` / `SELECT loc` — no ST_* wrappers). Closes v1.3 roadmap row C2.

- Migration `000004_postgis.up.sql` / `.down.sql` — enables the PostGIS extension (`CREATE EXTENSION IF NOT EXISTS postgis`) so geospatial columns and indexes are available to future modules. Pairs with the docker-compose image switch below. No application code consumes PostGIS yet; the migration unblocks the next geospatial feature without forcing a follow-up DB image swap. Operator upgrade note: managed Postgres deployments must install the `postgis` extension package before running `make migrate-up`, or the migration will fail with `extension "postgis" is not available`. Closes #52.
- `deploy/docker/cron-dispatch/` — sample external-cron container that POSTs to `/api/jobs/dispatch` on a configurable schedule. Ships the audit-log retention scheduler as a separate operator-deployed image instead of an in-process scheduler tick (variant A from `docs/audit/v1.2-plan.md` §PR-18). Alpine + busybox-crond + curl + jq, no Go code surface added to the API. Operator wires `GOSCRATCH_API_BASE_URL`, `GOSCRATCH_API_TOKEN` (admin-scoped JWT), `GOSCRATCH_AUDIT_RETENTION_DAYS` (default 90), and `GOSCRATCH_AUDIT_CRON_SCHEDULE` (default `0 3 * * *`). Operator upgrade note: existing installations that already POST `audit.cleanup` from their own cron need no action — the new container is opt-in. Closes v1.2 punch-list row #18.

### Changed

- `internal/platform/testutil/testapp.go` — `TestJWTConfig()` now sets `Issuer: "goscratch"` and `Audience: "goscratch-api"` so integration-test access tokens match the runtime `iss`/`aud` defaults that the auth middleware has validated strictly since v1.1 PR-03. Integration tests no longer have to override these fields per call. Closes v1.2 punch-list follow-up F3.
- `internal/platform/testutil/containers.go` — testcontainer Postgres image bumped from `postgres:17-alpine` to `postgis/postgis:18-master`, aligning the integration-test stack with the dev and prod compose files (#52, #53). The previous `postgres:17-alpine` pin lacked both Postgres-18 builtins (`uuidv7()` used by migration `000001_init_users.up.sql`) and the PostGIS extension required by migration `000004_postgis.up.sql`, so every testcontainer-based integration test failed at the migration step with `function uuidv7() does not exist` (or, post-PR-52, `extension "postgis" is not available`). No application code changes. Closes v1.2 punch-list follow-up F2.
- `docker-compose.yml` and `deploy/docker/docker-compose.prod.yml` — Postgres image switched from `postgres:18-alpine` to `postgis/postgis:18-master` so the local dev stack ships with the same PostGIS-enabled binary that migration `000004` requires. Local compose also adds `platform: linux/amd64` to the postgres service (PostGIS image has no native arm64 build) and widens the data volume mount from `/var/lib/postgresql/data` to `/var/lib/postgresql` so the PostGIS image's runtime files persist across container restarts. Redis image bumped `redis:7-alpine` → `redis:8.6-alpine` to track upstream. Operator upgrade note: arm64 hosts (Apple Silicon) will run Postgres under emulation; this is a known performance hit for dev only and does not affect the prod compose file (which is x86_64-only). Closes #52, #53.
- `config/config.default.json` — `database.ssl_mode` defaulted back to `disable` (was `require`) and `redis.enabled` flipped to `true`. The defaults now match the local docker-compose stack out of the box (Postgres container has no TLS cert; Redis container is up). Operator upgrade note: production overrides in `config.json` / env vars (`DATABASE_SSL_MODE=require`) are still required — the secure-defaults checklist in `docs/QUICKSTART.md` remains the source of truth for prod posture. The committed default is a dev-stack convenience, not a production recommendation. Closes #53.
- `internal/module/docs/openapi.yaml` — health endpoint paths in the OpenAPI spec renamed `/health/ready` → `/healthz/ready` and `/health/live` → `/healthz/live` so the spec matches the routes actually registered by `internal/module/health/handler.go` (the routes were renamed in PR-13 / #36 but the spec was missed). Closes #53.
- Bumped default Casbin watcher Redis pub/sub channel from `casbin:policy:update` to `casbin:policy:update:v1` (`internal/adapter/casbin/watcher_redis.go`). The `:v1` suffix isolates the channel by message-envelope version so that any future change to the JSON shape (`{op,sec,ptype,params}`) can be shipped behind a `:v2` bump without old and new instances misparsing each other's payloads during a rolling deploy. The back-stop `Authorizer.ReloadInterval` full reload still converges all instances to the database state regardless of channel skew. Operator upgrade note: `RedisWatcher` is not wired in the current application bootstrap (`internal/platform/app/app.go` constructs `casbinadapter.Adapter` without a watcher), so this change has no runtime effect on the shipping binary today. Pre-versioning the constant prevents a future wiring PR from baking in an unversioned channel name. Callers that construct `NewRedisWatcher` directly with an empty `channel` argument now subscribe to `casbin:policy:update:v1`; pass an explicit string to override. Closes v1.2 punch-list row #19.
- Added `Ping(ctx context.Context) error` to `port.Queue`. `*queue.RabbitMQ.Ping` opens a transient AMQP channel (not the cached publisher channel) and issues `QueueDeclarePassive` on the reserved name `healthz.probe`; a `404 NOT_FOUND` reply is treated as broker-reachable success, so no queue is ever created on the broker. `*queue.NoOpQueue.Ping` returns nil. The readiness probe (`internal/module/health/checker.go`) now calls `Ping` instead of `DeclareQueue("healthz.probe", true)`, eliminating the latent bug where a fresh broker accumulated a durable `healthz.probe` queue on every readiness call. Operator note: existing brokers may delete the leftover `healthz.probe` queue manually (`rabbitmqctl delete_queue healthz.probe`); leaving it in place is harmless. Closes the v1.2 Tier A follow-up deferred from PR-13.

### Testing

- Added regression tests for worker shutdown WaitGroup correctness (PR-22, closes v1.2 punch-list row #22): `TestShutdown_WaitsForSlowHandler` asserts that `Shutdown` blocks until an in-flight handler returns (guards against `wg.Done` firing before the handler exits); `TestRetry_MidBackoff_CancelsOnCtxDone` exercises the full `handleMessage → retryJob` path and asserts the retry timer exits on `ctx.Done()` instead of sleeping the full backoff — both tests exercise `internal/worker/worker.go`.
- Added watcher e2e tests covering the `MemoryWatcher` and `RedisWatcher` notification loop end-to-end (`internal/adapter/casbin/watcher_e2e_test.go`). Two logical enforcer instances (publisher A + subscriber B) are wired via a shared watcher; policy added or removed on A propagates to B exclusively via the incremental watcher path — the backstop reload tick is set to 24 h to prove the watcher drives the change. Covers add and remove ops for both watcher types, plus an isolated-channels assertion for `RedisWatcher`. Closes v1.2 punch-list row #21.

### Documentation (RUNBOOK)

- `docs/RUNBOOK.md` — operator incident-response playbook covering eight scenarios: rotate `JWT_SECRET`, mass refresh-token revoke (single user + full sweep, API and direct Redis paths), Casbin policy reload, audit-log retention re-run, fast user disable, cache flush during incident, reading audit logs (SQL recipes), reading metrics during incident (PromQL recipes + `/healthz/ready` interpretation). Each section is structured as trigger / pre-flight / commands / verify / rollback. Linked from `README.md`. Closes v1.2 punch-list row #17.

### CI / Tooling

- Added `make openapi-drift` target and `Run OpenAPI drift gate` step in the `lint` CI job (`cmd/openapi-drift`). The binary builds a Fiber app with stub/nil dependencies, walks `app.Stack()`, parses `internal/module/docs/openapi.yaml`, normalizes both sides to a canonical `METHOD /path/{*}` key, and exits 1 with a diff report if any route is missing from the spec or present in the spec but absent from the app. Fiber `Use()` middleware catch-all entries are filtered via a CONNECT-method heuristic; `/docs` and `/metrics` paths are excluded. Spec path is resolved from process cwd via a `-spec` flag (default `internal/module/docs/openapi.yaml`), making the binary safe under `go build -trimpath`. Closes v1.3 roadmap row B1.
- Added `make vuln` target: installs `govulncheck@v1.3.0` (pinned) and runs `govulncheck ./...` against the module graph. Exits non-zero on any finding.
- Added `vuln` job to `.github/workflows/ci.yml` running in parallel with `lint`, `test`, and `build`. Uses `actions/setup-go@v5` with `go-version-file: go.mod`. Pins `govulncheck@v1.3.0`. Closes v1.2 punch-list row #15.
- Added `.github/dependabot.yml` with weekly automated dependency-update PRs for three ecosystems: Go modules (label `dependencies`), GitHub Actions (label `ci`), and Docker base images (label `docker`). Minor and patch updates are grouped into a single PR per ecosystem; major updates open individually. Each ecosystem is capped at 5 open PRs. Closes v1.2 punch-list row #16.

### Documentation

- OpenAPI spec synced to v1.1 runtime contract (PR-14 drift sync):
  - `/auth/logout`: added `security: [{ bearerAuth: [] }]`; endpoint has required JWT since v1.1 PR-03.
  - `POST /files/upload`: added `415 Unsupported Media Type` response; runtime rejects non-allowlisted content types detected via byte sniffing since v1.1 PR-05.
  - `POST /auth/login` and `POST /auth/refresh`: added `429 Too Many Requests` response and `503 Service Unavailable` (fail-closed cache-backend error, `rate_limit.go:63`); `X-RateLimit-Limit`, `X-RateLimit-Remaining`, `X-RateLimit-Reset` headers documented on both 200 and 429 responses (middleware emits on every response, `rate_limit.go:70-72`); both endpoints are protected by a per-IP rate limit (20 req / 5 min, fail-closed) since v1.1 PR-09.
  - `POST /auth/refresh` request body description: clarified that `user_id` is not accepted; the server resolves the user ID from the lookup key.
  - Added reusable `components.responses.TooManyRequests` (with `X-RateLimit-*` headers), `components.responses.UnsupportedMediaType`, `components.responses.ServiceUnavailable`, and `components.headers` entries for `X-RateLimit-Limit`, `X-RateLimit-Remaining`, `X-RateLimit-Reset`.
  - Added `LogoutRequest` schema with explicit note that caller ID comes from the JWT, not the request body.
  - Added `RATE_LIMIT_EXCEEDED`, `RATE_LIMIT_ERROR`, and `UNSUPPORTED_MEDIA_TYPE` to the `ErrorResponse.code` enum.

### Security

- Bumped Go toolchain directive `go 1.25.1` → `go 1.25.10`. Clears 27 stdlib CVEs reachable from application call paths including two `html/template` XSS bypasses (GO-2026-4982, GO-2026-4980), a TLS 1.3 KeyUpdate DoS (GO-2026-4870), and incorrect TLS encryption-level handling (GO-2026-4340). See https://go.dev/doc/devel/release for full release notes.
- Bumped `golang.org/x/net` `v0.50.0` → `v0.53.0`. Fixes HTTP/2 server panic on crafted frames (GO-2026-4559, fixed in v0.51.0) and infinite loop on bad SETTINGS_MAX_FRAME_SIZE (GO-2026-4918, fixed in v0.53.0).
- Bumped `github.com/gofiber/fiber/v2` `v2.52.10` → `v2.52.12`. Patches route-parameter overflow leading to DoS (GO-2026-4543). See https://github.com/gofiber/fiber/releases for release notes. No API or middleware behaviour changes observed.

### Added

- `GET /healthz/live` — liveness probe; always returns 200 without probing any
  dependency. Suitable for Kubernetes `livenessProbe`.
- `GET /healthz/ready` — readiness probe; runs Postgres, Redis, RabbitMQ, and
  Casbin sub-checks in parallel under a configurable deadline (default 2 s via
  `HEALTH_READINESS_TIMEOUT_SEC`). Returns 200 when all checks pass, 503 when
  any fail. Response body lists each check name with "ok" or a short sanitised
  reason. NoOp adapters (disabled dependencies) report `<name>(noop)` and
  always pass. Closes v1.2 punch-list row #13.
- `health.HealthChecker` interface (`Name() string`, `Check(ctx) error`) in
  `internal/module/health/checker.go` with four built-in adapters: Postgres
  (`pool.Ping`), Redis cache (`Exists` probe, skip if NoOp), RabbitMQ
  (`DeclareQueue` idempotent probe, skip if NoOp), Casbin authorizer
  (`EnforceWithContext` probe, skip if NoOp).
- `config.HealthConfig.ReadinessTimeout()` — new config knob; set via
  `HEALTH_READINESS_TIMEOUT_SEC` (integer seconds; zero defaults to 2 s).

### Changed

- `GET /health` is now a **deprecated alias** for `/healthz/live` (returns the
  liveness payload). Migrate Kubernetes probes to `/healthz/live` and
  `/healthz/ready`. The alias will be removed in a future major version.
- `health.NewModule()` now accepts `(readinessTimeout time.Duration, checkers
  ...HealthChecker)` instead of no arguments. Callers in `app.go` and
  `testutil/testapp.go` updated to pass live adapters.

### Testing

- Added `internal/module/auth/usecase/dual_key_revoke_integration_test.go` (`//go:build integration`): end-to-end Postgres+Redis testcontainer test covering the dual-key revoke path from PR-03. Scenario: login → assert both `refresh:tok:<sha256>` and `refresh:user:<userID>:<sha256>` keys exist with matching TTLs → `POST /users/me/password` (ChangePassword) → assert both keys deleted → old refresh token returns 401. Closes v1.2 punch-list row #20.

### Removed

- `GET /health/ready` and `GET /health/live` — these old paths are no longer
  registered. Callers must migrate to `/healthz/ready` and `/healthz/live`.

## [1.1.0] - 2026-05-09 — Hardening

Pre-ship hardening release. Closes the 2026-05-02 audit punch-list (`docs/audit/punch-list.md`): 14 block-ship findings + ~30 should-fix findings shipped across 11 PRs (#13, #15, #16, #17, #18, #19, #22, #24, #25, #26, #27, #28). Several entries below are **breaking** — operators upgrading from v1.0 must read the [Secure-defaults checklist](docs/QUICKSTART.md#secure-defaults-checklist) before booting.

### Changed

- Role module now exposes a `UseCase` interface (`internal/module/role/usecase/port.go`); handler depends on the interface, not the concrete struct.
- Auth module's `NewModule` accepts `usecase.UserRepo` (interface) instead of `*pgxpool.Pool`; `app.go` injects the shared `*userrepo.Repository` created for the user module, eliminating the duplicate repo.
- JWT `Claims` mapped to a domain type (`internal/module/auth/domain/claims.go`); middleware stores `*authdomain.Claims` in context; handlers and usecases no longer depend on `jwt.RegisteredClaims`.
- Sentinel error comparisons (`err == pgx.ErrNoRows`, `err == redis.Nil`) replaced with `errors.Is`; role-usecase internal errors use `apperr.ErrInternal.WithError(err)` to preserve `errors.Is/As` chains.
- Redis rate limiter now uses a **sliding window** algorithm (atomic Lua script: `ZREMRANGEBYSCORE` + `ZCARD` + `ZADD` in one round trip) instead of the previous fixed-window counter. This eliminates the 2× burst that was possible at window boundaries. Existing fixed-window counter keys in Redis are orphaned and will TTL out naturally; rate-limit decisions during the rollout window may differ slightly near window boundaries. Closes punch-list #9 (audit: `rate_limit.go:164`).
- `RateLimit(cfg, cache)` now returns `(fiber.Handler, io.Closer)` instead of `fiber.Handler`. The closer is wired into `app.Shutdown`.

### Added

- `App.Shutdown` is now phased with per-phase deadline budgets (40% HTTP server, 5% metrics, 5% SSE, 10% authorizer, 15% bulk adapters, 10% DB, 15% tracer). Each phase logs its received budget and observed duration. Tracer is the **last** phase so spans emitted by every prior phase still flush. Closes PR-04 task 3.
- `App.Authorizer` field is now actually populated in `app.New` (previously declared but never assigned, leaking the Casbin `*sql.DB` per process restart) and `app.Authorizer.Start(ctx)` is invoked at boot. Closes block-ship #10.
- CI lint that rejects raw-SQL writes to `casbin_rule(s)` outside the casbin adapter (`internal/adapter/casbin/`). Guard is wired into `make lint` and the GitHub Actions lint job. Closes punch-list row #11.
- `server.trusted_proxies` config (`SERVER_TRUSTED_PROXIES`, CSV of CIDR strings) and `server.proxy_header` config (`SERVER_PROXY_HEADER`, default `X-Forwarded-For` when trusted proxies are set). Fiber's `EnableTrustedProxyCheck` is now wired from config so `c.IP()` only reads the proxy header from trusted upstream addresses. Closes punch-list #9 (audit: `rate_limit.go:73`).
- `port.Cache.SlidingWindowAllow` method. `RedisCache` implements it via Lua; `NoOpCache` always allows (in-memory backend is used for single-instance deployments without Redis).
- `memoryBackend.Close()` — stops the janitor goroutine via a stop channel. Idempotent (`sync.Once`). `app.Shutdown` now calls it. Closes punch-list #9 (audit: `rate_limit.go:93`).
- Casbin decision cache (`subject:obj:act → bool`) with LRU eviction and explicit invalidation on every policy mutation. Default capacity is 10 000 entries. Disabled by setting `Config.DecisionCacheSize` to a negative value. Closes punch-list row #10.
- `port.Authorizer` interface gains `Start(ctx context.Context) error` for lifecycle management. All implementors (`Adapter`, `NoOpAdapter`, and test mocks) updated. Closes PR-03b task 1.
- `casbin.Config` extended with `ReloadInterval time.Duration` (0 → 5-minute default) and `Watcher persist.Watcher` (nil = backstop-tick only). Closes PR-03b task 3.
- `casbin.Adapter.Start(ctx)` wires the watcher callback and launches the backstop-reload tick goroutine that calls `LoadPolicy()` every `ReloadInterval`, cancelling on `ctx.Done()`. Closes PR-03b task 4.
- `casbin.NoopWatcher` — `persist.WatcherEx` stub; all methods are no-ops. Useful for single-instance deployments that rely solely on the backstop tick. Closes PR-03b task 5.
- `casbin.MemoryWatcher` — `persist.WatcherEx` backed by a buffered in-process channel (size 64). `UpdateForAddPolicy` / `UpdateForRemovePolicy` send delta messages; `Update` / `UpdateForSavePolicy` / `UpdateForRemoveFilteredPolicy` send full-reload signals. Background goroutine dispatches messages to the registered callback. Closes PR-03b task 6.
- `casbin.RedisWatcher` — `persist.WatcherEx` backed by Redis Pub/Sub on channel `casbin:policy:update` (configurable). Same delta/reload message protocol as `MemoryWatcher`. `Close()` releases the subscription. Closes PR-03b task 7.
- Incremental policy apply in `Adapter.makeUpdateCallback`: decodes the watcher message and calls `enforcer.AddPolicy` / `enforcer.RemovePolicy` etc. instead of always doing `LoadPolicy`. Falls back to full reload for unknown op codes. Closes PR-03b task 8.
- `casbin.validatePolicyArgs` — package-private guard that rejects any policy argument containing null bytes (`\x00`), returning an error wrapping `casbin.ErrInvalidPolicyArg`. Applied in `AddRoleForUser`, `RemoveRoleForUser`, `AddPermissionForRole`, `RemovePermissionForRole`, `AddPermissionForUser`, `RemovePermissionForUser`. Closes PR-03b task 9.
- `docs/features/authorization.md` — documents `Start`, watcher options, backstop tick, incremental load, and input validation. Closes PR-03b docs task.

### Security

- **Breaking.** `/auth/logout` now requires a valid JWT (`Authorization: Bearer <access_token>`). Previously any caller could hit the endpoint. Closes block-ship #5.
- **Breaking.** Login is now **fail-closed** on the cache: if Redis is unavailable or disabled, `/auth/login` and `/auth/refresh` return a 500 error rather than issuing an unrevocable token. Operators must enable Redis (`redis.enabled=true`) for auth to work. A `SECURITY WARNING` is logged at startup when Redis is disabled. Closes block-ship #4.
- **Breaking.** Refresh-token cache now uses a **dual-key design**: a lookup key `refresh:tok:<sha256-hex(token)>` (value: userID) and a per-user index key `refresh:user:<userID>:<sha256-hex(token)>` (value: `1`). Both keys share the same TTL. This replaces the previous single `refresh:user:<userID>:<sha256(token)[:16]>` key shape. Existing refresh tokens issued before this upgrade are invalid and users must re-login.
- **Breaking.** `user_id` is **removed** from the `POST /api/auth/refresh` request body. The server resolves the user ID from the lookup key; no client-supplied hint is needed or accepted. Clients that send `user_id` must remove it (extra JSON fields are ignored, but the field is no longer documented or validated).
- **Breaking.** `POST /api/users/me/password` (ChangePassword) now revokes all active refresh tokens for the user via the auth module's `Revoker.RevokeAllForUser`. On NoOpCache the operation returns an error indicating revocation did not occur. Closes should-fix (user_usecase:ChangePassword).
- **Breaking.** `Config.Validate` now also rejects empty `jwt.issuer` and `jwt.audience`. Operators must set `JWT_ISSUER` and `JWT_AUDIENCE` (or accept the non-empty defaults in `config.default.json`). Closes should-fix (middleware/auth:129).
- `parseToken` now unconditionally validates `iss` and `aud` claims. Previously an empty `JWTIssuer`/`JWTAudience` in the server config silently skipped validation; now it rejects the token. Closes should-fix (middleware/auth:129).
- `/auth/login` and `/auth/refresh` are now protected by a tight per-IP rate limit (20 req / 5 min), fail-closed: on Redis failure the request is rejected rather than allowed through. Closes should-fix (rate_limit:53).
- Casbin init failure when `authorization.enabled=true` is now a hard startup error. The `NoOpAdapter` is no longer used as a fallback; a transient DB blip at boot will not silently open every authenticated endpoint. Closes block-ship #3.
- `NoOpAdapter` (Casbin) is documented as test-only via `internal/adapter/casbin/doc.go`. Do not wire it into production code paths where authorization is expected. Closes block-ship #3 (documentation).
- `port.Cache` interface gains `DeleteByPrefix(ctx, prefix) error`. `NoOpCache.DeleteByPrefix` returns `port.ErrCacheUnavailable` (new sentinel) so callers on auth paths know revocation did not happen. `RedisCache.DeleteByPrefix` uses SCAN + DEL.
- **Breaking.** `app.New` now hard-fails at startup if `jwt.secret` is empty, equals the committed placeholder `your-super-secret-key-change-in-production`, or is shorter than 32 bytes. Operators upgrading must set a real `JWT_SECRET` (≥ 32 bytes) before the API will boot. Closes block-ship #2.
- **Breaking.** `config/config.default.json` default `database.ssl_mode` flipped from `"disable"` to `"require"`. Local dev must set `DB_SSL_MODE=disable` explicitly (Docker Compose dev stack already does). Closes block-ship #9.
- `internal/adapter/casbin.BuildDatabaseURL` now threads the configured `sslMode` instead of hard-coding `disable`; empty value defaults to `require`. Closes block-ship #8.
- `deploy/docker/docker-compose.prod.yml` migrate container reads `${POSTGRES_SSLMODE:-require}` instead of hard-coded `sslmode=disable`.
- Production no longer leaks Go stack traces on panic. `recover` middleware's `EnableStackTrace` is now gated on `!cfg.IsProduction()`. Closes block-ship #6.
- HTTP error handler returns a generic `INTERNAL_ERROR` body for non-`apperr` errors and logs the original via the structured logger. `apperr`-typed responses (developer-chosen messages) are unchanged. Closes block-ship #7.
- `/metrics` no longer registers on the public Fiber listener. A separate `127.0.0.1:<observability.metrics.port>` `net/http` server now serves Prometheus scrapes. Operators must scrape from inside the host (or via a sidecar) instead of the public address. Closes the `/metrics` should-fix.

### Fixed

- SSE broker keyed subscriptions by `userID`; a second tab from the same user silently overwrote the first subscription, leaking the first stream's goroutine forever. The handler now generates a per-connection UUID; the broker keys by this UUID and defensively closes any prior channel on collision so the reader exits its `range` loop. Closes block-ship #11/#12.
- `casbin.Adapter.Close` now stops the backstop reload ticker (via an internal cancel derived from the parent ctx in `Start`), closes the configured watcher, and closes the database handle — idempotent via `sync.Once`. Previously `Close` only closed the DB, leaking the ticker goroutine and watcher subscription. Closes block-ship #10 (lifecycle).
- Worker `wg` now covers the consumer's active window (`consume` blocks on `w.ctx.Done()` after registering with the queue) and the retry goroutine (`wg.Add(1)` before spawn). Retry replaces `time.Sleep` with `time.NewTimer` + `select { <-timer.C / <-w.ctx.Done() }` and re-checks `w.ctx.Err()` before publishing — Shutdown no longer waits for the full backoff and the retry never publishes after `w.cancel()`. Closes block-ship #14.
- Audit log writing empty `user_id` / `ip_address` / `user_agent` for every row. Reader (`port.ExtractAuditContext`) used bare string keys while writers used typed `logger.ContextKey`, so reads never matched writes. A negative regression test in `internal/port/auditor_test.go` locks the bug from coming back.
- File downloads served via `GET /api/files/download/*` were returning empty or truncated bodies because the handler closed the underlying `io.ReadCloser` before fasthttp's `BodyStreamWriter` finished streaming it. The handler now lets the stream writer own the close, matching fasthttp's contract. Regression-locked by `TestDownloadHandler_StreamingLifetime`.
- SMTP `Send` now honours the caller's `ctx` deadline. Previously `internal/adapter/email/smtp.go` called `net/smtp.SendMail`, which has no timeout — a blackhole SMTP server (TCP accepts, never replies) would wedge the worker for the OS TCP timeout (often >2 minutes). The adapter now dials with `net.Dialer.DialContext`, applies the ctx deadline to the conn, and walks the SMTP exchange manually with a cancel-watcher goroutine. A 30s default deadline is applied when the caller did not set one.
- Postgres `Transactor.WithTx` now rolls back with a fresh `context.Background()`-derived ctx (5s timeout) instead of the outer ctx. On shutdown the outer ctx is cancelled, so the previous code returned `context.Canceled` from `tx.Rollback` and the rollback never reached the server, leaving transactions `idle in transaction` until the server-side timeout fired.
- RabbitMQ adapter (`internal/adapter/queue/rabbitmq.go`) shared a single `*amqp.Channel` for publish + consume + retries. AMQP channels are not goroutine-safe and the adapter is now restructured: a cached publisher channel guarded by a mutex, and a dedicated channel per `Consume` call. `channel.Qos(prefetch, 0, false)` is now invoked before `Consume`. A `NotifyClose` reconnect loop with exponential backoff (capped at 30s, 5 attempts) re-establishes the consumer channel on broker drop and exits cleanly on parent context cancellation.
- Leaked janitor goroutine on application shutdown: the in-memory rate-limit store's cleanup goroutine had no exit signal, causing a goroutine leak whenever the application shut down. Closes punch-list #9 (audit: `rate_limit.go:93`).

### Security

- Local storage adapter now enforces a path-prefix guard: any key whose cleaned absolute path would resolve outside the configured base directory is rejected with `ErrPathEscapesBase` before any filesystem call. Defense-in-depth on top of the usecase-layer `..` sanitizer.
- Upload endpoint no longer trusts the client-supplied multipart `Content-Type` header. The first 512 bytes are sniffed via `http.DetectContentType` and validated against the allowlist; mismatches are rejected with HTTP 415 (`apperr.ErrUnsupportedMediaType`). The peeked prefix is re-streamed to the storage adapter so no bytes are lost.

### Added

- `apperr.ErrUnsupportedMediaType` and `apperr.UnsupportedMediaTypef` for HTTP 415 responses.
- Typed context keys `logger.IPAddressKey` and `logger.UserAgentKey`; auth middleware now writes IP and User-Agent into the request context for downstream auditor and logger consumers.
- Audit decorator for the storage module — `Upload` records `CREATE file`, `Delete` records `DELETE file`. Read paths (`Download`, `GetURL`, `List`) are not audited.
- Audit decorator for the job module — `Dispatch` records `CREATE job` with `{job_type, max_retry}` metadata.
- Failed-login audit entries — every `LOGIN` failure records `resource_id = attempted_email`, `metadata.outcome = failed`, and a sanitized `metadata.reason` (`invalid_credentials` / `user_inactive` / `unknown`). Brute-force activity against a single email is now visible.
- Successful-login audit entries now populate `resource_id` with the authenticated user ID (was previously empty).
- `UseCase` interface ports for `internal/module/storage/usecase` and `internal/module/job/usecase` so the decorator pattern can wrap the concrete implementations.
- `rabbitmq.prefetch_count` config (default `10`, env `RABBITMQ_PREFETCH_COUNT`) caps the per-consumer unacknowledged message backlog.

## [0.5.0] - 2026-03-27

### Added

- CI/CD pipeline with GitHub Actions: lint, test, build jobs (#3)
- Integration tests using testcontainers-go for PostgreSQL and Redis (#6)
- Security headers middleware (X-Content-Type-Options, X-Frame-Options, CSP, HSTS) (#4)
- Input sanitization using bluemonday for XSS protection (#4)
- Config-driven CORS with production wildcard warning (#4)
- JWT issuer/audience claims for token hardening (#4)
- OpenAPI 3.0 specification covering all 34 endpoints (#5)
- Scalar API reference endpoint at `/docs` (#5)
- Production Docker Compose with all services, healthchecks, resource limits (#3)
- Systemd unit files for API and Worker (#3)
- Nginx reverse proxy config with TLS placeholder and rate limiting (#3)
- Database transaction patterns with `DBFromContext` and TX-aware repositories (#8)
- Audit decorator pattern for user and auth modules (#9)
- UseCase port interfaces for user and auth modules (#9)
- `make test-ci` and `make test-integration` Makefile targets
- Database package unit tests (Transactor, GetTx, DBFromContext)

### Changed

- Audit logging extracted from usecases into decorator wrappers (#9)
- User repository is now transaction-aware (queries auto-participate in active TX) (#8)
- User `Create` operation wrapped in atomic transaction (email check + insert) (#8)
- Handlers depend on UseCase interfaces instead of concrete types (#9)
- Fixed pre-existing lint errors: errcheck, gocritic, gofmt, staticcheck (#3)
- Removed deprecated linters from `.golangci.yml` (#3)
- User repository tests tagged with `//go:build integration` (#3)

## [0.4.0] - 2026-03-26

### Added

- Air hot-reload configs for API (`.air.api.toml`) and Worker (`.air.worker.toml`)
- `.env` file support via godotenv (3-layer config: JSON defaults -> .env -> env vars)
- `.env.example` with commonly-changed values
- `.golangci.yml` with sensible linting defaults
- 10 feature specification documents (`docs/features/`)
- 7 architecture decision records (`docs/adr/`)
- Default roles (superadmin, admin, viewer) and 17 permissions in seed data
- Default role assignments for seed users
- UNIQUE INDEX on `casbin_rules` for idempotent inserts

### Changed

- Renamed `config/config.example.json` to `config/config.default.json`
- Replaced `sleep 3` in Makefile with `pg_isready` healthcheck wait
- Removed Wire references from Makefile and install-tools
- `make dev` now uses Air for hot-reload

## [0.3.0] - 2026-03-25

### Added

- Role & permission management module (9 endpoints: assign, revoke, list, CRUD permissions)
- File storage module (5 endpoints: upload, download, delete, URL, list)
- SSE HTTP endpoints (3 endpoints: subscribe, broadcast, client count)
- Email service with SMTP adapter and NoOp fallback
- Job publishing API (2 endpoints: dispatch, list types)
- Rate limiting middleware (sliding window, in-memory + Redis backends)
- Email port interface (`port.EmailSender`)
- Email config and rate limit config sections

## [0.2.0] - 2026-03-25

Merged into v0.1.0. All test backfill was done as part of v0.1 completion.

## [0.1.0] - 2026-03-24

### Added

- JWT authentication (login, refresh token, logout) with bcrypt password hashing
- User CRUD with activate/deactivate, password change, soft delete
- Bidirectional cursor-based pagination
- Casbin v3 RBAC with PostgreSQL-backed policy storage
- PostgreSQL audit logging with NoOp fallback
- Redis cache adapter with NoOp fallback
- RabbitMQ queue adapter with NoOp fallback
- File storage adapters (S3 + local filesystem) with NoOp fallback
- In-memory SSE broker with NoOp fallback
- Background job worker with exponential backoff retry
- JWT auth middleware, permission/role middleware
- Request logging, error handler, request ID, CORS middleware
- Prometheus metrics and OpenTelemetry tracing
- Structured logging (slog)
- Application error types, HTTP response helpers, PostgreSQL utilities
- Optional types (Opt, NOpt) for nullable fields
- Input validation with go-playground/validator
- Configuration loading from JSON with environment variable overrides
- Health check endpoint
- Multi-stage Dockerfile for API and Worker
- Docker Compose development environment
- PostgreSQL migrations (users, audit_logs, casbin_rules)
- Database seed script with test users
- Makefile with development commands
- Comprehensive test coverage (23 test suites, 90%+)
