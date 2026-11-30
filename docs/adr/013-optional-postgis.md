# ADR-013: Optional PostGIS and Archived Spatial Primitives

**Date:** 2026-11-21
**Status:** Accepted
**References:** Issue `#147`, PR `#52`, branch `archive/postgis-v1.x`, tag `v1.3-postgis`, [PostGIS Opt-In Recipe](../recipes/postgis.md)

---

## Context

PR `#52` enabled PostGIS across the repository by switching the default PostgreSQL containers to `postgis/postgis:18-master` and adding `000004_postgis.{up,down}.sql` (`CREATE EXTENSION IF NOT EXISTS postgis`). In v1.3, `internal/shared/domain/geo` and `pkg/geoutil` were added so spatial primitives existed in the repository even though no core module imported or used them.

Keeping PostGIS wired unconditionally into the starterkit imposed real cost on non-geospatial projects:

1. **Unpinned, single-arch, heavy container image:** `postgis/postgis:18-master` tracks `-master` and publishes `linux/amd64` only, requiring QEMU/Rosetta emulation or platform overrides on `arm64` hosts while `redis`, `rabbitmq`, and `nginx` run natively.
2. **Migration failures on managed PostgreSQL:** `000004_postgis.up.sql` fails `make migrate-up` on managed PostgreSQL instances where the `postgis` extension is unavailable or `CREATE EXTENSION` requires elevated privileges.
3. **Hidden PostGIS tax in integration tests:** `migrations/migrate_test.go`, `internal/platform/testutil/containers.go`, and `internal/shared/domain/geo/point_pgx_integration_test.go` all pulled `postgis/postgis:18-master`.
4. **Zero in-repo consumers:** Neither `internal/shared/domain/geo` nor `pkg/geoutil` was imported by `cmd/`, `internal/module/`, `internal/platform/`, `internal/adapter/`, or `internal/port/`.

By contrast, Server-Sent Events (`sse.enabled: false`) remain in core because the in-memory SSE broker requires no external container or database extension and is already runtime-toggleable.

## Decision

1. **Archive spatial packages out of `main`:** Preserve `internal/shared/domain/geo`, `pkg/geoutil`, and the original `000004_postgis.{up,down}.sql` on branch `archive/postgis-v1.x` and immutable tag `v1.3-postgis` (mirroring `archive/audit-v1.x`), and delete `internal/shared/domain/geo` and `pkg/geoutil` from `main`.
2. **Default to multi-arch Debian `postgres:18` without pinning `platform:`:** Update `docker-compose.yml`, `deploy/docker/docker-compose.prod.yml`, `internal/platform/testutil/containers.go`, and `migrations/migrate_test.go` to use `postgres:18`. Choosing Debian `postgres:18` over Alpine (`musl`) avoids glibc-to-musl collation mismatches against existing Debian clusters and managed cloud PostgreSQL instances, while still publishing native `linux/amd64` and `linux/arm64` manifests so each host runs natively. Also align `deploy/docker/docker-compose.prod.yml`'s `PGDATA` volume mount to PostgreSQL 18's `/var/lib/postgresql` path.
3. **Retain `000004_postgis.{up,down}.sql` as no-op stubs (`SELECT 1;`):** Replace `CREATE EXTENSION` / `DROP EXTENSION` in `migrations/000004_postgis.{up,down}.sql` (and the `internal/platform/testutil/migrations/` mirror) with `SELECT 1;` no-op stubs instead of deleting version `4`. This removes the PostGIS dependency completely while keeping the `1..5` version sequence continuous so v1.2 databases recorded at version `4` can run `make migrate-up` / `make migrate-down` cleanly without `migrate-force`.
4. **Provide a copy-paste opt-in recipe:** Document restoration and setup steps in [docs/recipes/postgis.md](../recipes/postgis.md).

## Consequences

- **Pro:** Non-geospatial starterkit clones boot against vanilla PostgreSQL 18 (local Docker, CI testcontainers, and managed cloud Postgres) with native multi-arch support, glibc collation parity, and zero unused spatial packages.
- **Pro:** Teams that need geospatial support can restore tested value types (`Point`, `Polygon`, `BoundingBox`, `Distance`, EWKB `pgx` round-trip, RFC 7946 GeoJSON, `geoutil.Haversine`) from `archive/postgis-v1.x` / `v1.3-postgis` with a few git commands.
- **Con / Operator upgrade notes:**
  - **Migrations (fresh, v1.2, and v1.3 databases):** Continuous versions `1..5` mean fresh installs, v1.2 databases at version `4`, and v1.3 databases at version `5` all migrate up and down cleanly. Because `000004_postgis.down.sql` is a no-op stub, full `down` rollbacks do not drop a previously installed PostGIS extension.
  - **Production Docker volume upgrade (CRITICAL):** Previously `deploy/docker/docker-compose.prod.yml` ran PG 18 (`postgis/postgis:18-master`, whose `PGDATA` is `/var/lib/postgresql/18/docker` under `VOLUME /var/lib/postgresql`) while mounting `postgres_data:/var/lib/postgresql/data`. Existing prod containers therefore likely wrote live data to an **anonymous volume**, not `postgres_data`. Switching the mount to `postgres_data:/var/lib/postgresql` attaches the near-empty named volume and runs `initdb` on a fresh database. Operators with an existing prod stack MUST, **before** pulling the updated Compose file:
    1. If the database has no spatial columns, drop the PostGIS extension on the old container (`DROP EXTENSION IF EXISTS postgis_topology; DROP EXTENSION IF EXISTS postgis;`) so the logical dump does not emit `CREATE EXTENSION postgis`.
    2. Back up the live database via `pg_dumpall` from the running container (and optionally inspect volume mounts via `docker inspect goscratch-prod-postgres --format '{{json .Mounts}}'`).
    3. Tear down the old stack and replace any existing named volume (`docker compose down` followed by `docker volume rm <project>_postgres_data`) so `postgres:18` initializes a clean `/var/lib/postgresql` volume rather than reusing an older layout, then restore the `pg_dumpall` backup. Do **not** run `docker volume prune` until after the restore is verified, because the old anonymous volume holds the only remaining on-disk copy.
  - **Local dev:** Existing dev volumes created under `postgis/postgis:18-master` can be reset cleanly with `docker compose down -v && make docker-up migrate-up seed` (or drop the PostGIS extension on the existing database before backing up/migrating).
