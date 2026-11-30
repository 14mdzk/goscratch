# Opt-In Recipe: Enabling PostGIS and Spatial Primitives

Per [ADR-013](../adr/013-optional-postgis.md), `goscratch` defaults to vanilla `postgres:18` so non-geospatial projects do not pay the image size or managed-DB extension tax of PostGIS.

If your application needs geospatial queries (`geography(Point, 4326)`, bounding boxes, GeoJSON, Haversine pre-filtering), follow the steps below to restore the archived v1.3 spatial packages and enable PostGIS.

---

## Step 1: Restore the spatial packages from `archive/postgis-v1.x`

The removed spatial packages (`internal/shared/domain/geo`, `pkg/geoutil`) and the original extension migration live on branch `archive/postgis-v1.x` and immutable tag `v1.3-postgis`. Fetching directly from the upstream repository ensures this works even in "Use this template" clones whose own `origin` does not carry archive refs:

```bash
git fetch https://github.com/14mdzk/goscratch archive/postgis-v1.x
# (Or fetch the immutable tag: git fetch https://github.com/14mdzk/goscratch tag v1.3-postgis)

git checkout FETCH_HEAD -- internal/shared/domain/geo pkg/geoutil
```

> **Renamed Go module?** If you changed `module` in `go.mod` from `github.com/14mdzk/goscratch` to your own module path, update the `internal/shared/domain/geo` import inside `pkg/geoutil/geoutil.go` and `pkg/geoutil/geoutil_test.go` (plus any application callers) to match your module path.

---

## Step 2: Enable the PostGIS extension in migrations

If you have already run `make migrate-up` (your database is at version `000005`), add a new sequential migration:

```bash
make migrate-create NAME=enable_postgis
```

Add `CREATE EXTENSION IF NOT EXISTS postgis;` to the new `.up.sql` file (for example `000006_enable_postgis.up.sql`) and `DROP EXTENSION IF EXISTS postgis_topology; DROP EXTENSION IF EXISTS postgis;` to the matching `.down.sql` file, mirror both files into `internal/platform/testutil/migrations/`, and update `assert.Equal(t, uint(5), version, ...)` in `migrations/migrate_test.go` to `uint(6)` (matching your new highest migration number).

> **Brand-new clone before the first `make migrate-up`?** Alternatively, you can overwrite the no-op `000004_postgis` stubs directly:
>
> ```bash
> git checkout FETCH_HEAD -- \
>   migrations/000004_postgis.up.sql \
>   migrations/000004_postgis.down.sql
> cp migrations/000004_postgis.*.sql internal/platform/testutil/migrations/
> ```

---

## Step 3: Switch PostgreSQL containers to a pinned Debian PostGIS image

Replace `postgres:18` with a pinned Debian-based PostGIS tag such as `postgis/postgis:18-3.6` (matching `postgres:18`'s `glibc` collation; avoid floating `-master` tags) in:

1. `docker-compose.yml` (`services.postgres.image`)
2. `deploy/docker/docker-compose.prod.yml` (`services.postgres.image`)
3. `internal/platform/testutil/containers.go` (`StartPostgres`)
4. `migrations/migrate_test.go` (`TestMigrations_UpDownRoundTrip`)

> **ARM64 hosts (e.g., Apple Silicon):** If your chosen `postgis/postgis` tag only publishes `linux/amd64` manifests, also add `platform: linux/amd64` to the Compose `postgres` service and `testcontainers.WithImagePlatform("linux/amd64")` in `internal/platform/testutil/containers.go` and `migrations/migrate_test.go`.

---

## Step 4: Run migrations and verify

```bash
make docker-up
make migrate-up
make lint-migration-fixture
make test
```

With Docker running, run the integration tests to verify both migrations and `geo.Point` EWKB round-trip behavior against PostgreSQL + PostGIS:

```bash
go test -race -tags=integration ./migrations/... ./internal/shared/domain/geo/...
```

---

## Using the restored types with `pgx` / `sqlc`

- `geo.Point` implements `driver.Valuer` (hex-encoded EWKB string, accepted directly by `pgx` for `geography(Point, 4326)` parameters) and `sql.Scanner` (decodes EWKB text/binary output back into `geo.Point`), plus RFC 7946 GeoJSON marshaling/unmarshaling.
- Map PostgreSQL `geography` columns to `geo.Point` in `sqlc.yaml`:

```yaml
sql:
  - engine: postgresql
    # ...
    gen:
      go:
        sql_package: "pgx/v5"
        overrides:
          - db_type: "geography"
            go_type:
              import: "github.com/14mdzk/goscratch/internal/shared/domain/geo"
              type: "Point"
```

- `geoutil.Haversine(a, b)` computes great-circle distances in pure Go for pre-filtering before hitting PostgreSQL (`ST_DWithin` / `<->` remains the source of truth for spatial indexes).
