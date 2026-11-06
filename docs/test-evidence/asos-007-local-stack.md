# ASOS-007 local stack evidence

Run date 2026-11-06. Tested on the ASOS-007 working tree based on `66f60fa`
with Docker Engine 29.8.0 (`linux/arm64`) and Compose v5.5.1. Verification used
the disposable Compose project `animal-sos-asos007-check` and the default
loopback HTTP ports. All builds, servers, Go and npm commands, sqlc and
database operations ran in Docker.

The Go and admin images run natively on arm64 as UID 65532 and UID 101.
The measured runtime image sizes were approximately 52 MB and 54 MB.
The pinned official PostGIS image ran as linux/amd64 under Docker emulation.
SQL reported PostgreSQL 18.6 and PostGIS 3.6.4.
[PostGIS image source](https://github.com/postgis/docker-postgis)

## Container checks

| Check | Observed result |
|---|---|
| `make dev-up` | The migration exited 0 before the API and worker started. All five services became healthy. |
| Fresh schema | One migration record, zero regions and a successful PostGIS distance query. |
| Migration replay and seed | Running migration again preserved the ledger and the disabled DEMO region. Independent isolated checks applied the migration concurrently, rejected invalid polygons and verified rollback on a schema conflict. |
| Required config | Unsupported production mode and missing development database URL exited 1. A malformed DSN produced a generic error without exposing its contents. |
| Go checks | Container tests, formatting, module verification and vet passed. |
| sqlc | Container generation and `sqlc diff` passed. |
| Admin build | Locked npm install, typecheck and Vite build passed in the container. |
| Browser | Chromium from Playwright 1.64.1 in Docker loaded the real admin page and rendered database and worker readiness from the same-origin request. Keyboard refresh retained focus, and the layout fit at 320 px. Fixture checks covered loading, HTTP 503, invalid JSON, timeout and recovery. |
| Worker outage | API liveness stayed 200, API and admin readiness returned 503 with the database still ready. Restart recovered readiness. |
| Schema regression | On the final build, removing the required polygon column kept API liveness at 200 and returned 503 through API and admin readiness. Restoring the column recovered readiness. Isolated SQL checks also rejected absent PostGIS and missing SELECT permission. |
| Database outage | API liveness stayed 200, readiness returned 503 through both HTTP paths. Restart recovered readiness. |
| API outage | The admin page and its liveness endpoint stayed available. The readiness proxy failed during the outage and recovered after API recreation. |
| SMTP | Mailpit captured one synthetic message sent through the Compose network. |
| Stop and persistence | `make dev-down` removed the containers. `make db-migrate` restarted the database and preserved the existing migration and DEMO row. |

## Reproduce

Run from the repository root with Docker Engine 28 or newer and Compose with
`up --wait` support. The project name can isolate a test run from another
development stack. Use free loopback ports when running both at once.
[Docker port publishing](https://docs.docker.com/engine/network/port-publishing/)

```sh
export COMPOSE_PROJECT_NAME=animal-sos-asos007-check
make dev-up
make test-backend
make admin-check
make sqlc-generate
docker compose -p "$COMPOSE_PROJECT_NAME" -f infra/compose.dev.yaml run --rm sqlc diff
docker compose -p "$COMPOSE_PROJECT_NAME" -f infra/compose.dev.yaml exec -T postgres \
  psql -XAt -U animalsos -d animalsos -c 'SELECT PostGIS_Lib_Version(), count(*) FROM service_regions'
make db-seed
make db-migrate
make dev-down
```

The API readiness endpoint is on loopback port 18080. The admin at port 13000
proxies readiness at `/api/readyz`. Mailpit is on port 18025. Logs from this
verification are ignored under `.local/asos-007/`.

## Scope

The worker starts, checks its database and shuts down gracefully. Outbox
delivery and staff access follow their own plans. SMTP proof uses a synthetic
message and the local Mailpit sink. Production configuration, signed mobile
builds and configured external services have separate acceptance gates.
