# ASOS-007 Local services in Docker

Status: Completed

## Purpose / Big Picture

Run the local API, worker, PostgreSQL/PostGIS, admin shell, and Mailpit with
one Docker Compose command. Verify the services from a new database.

## Non-Goals / Out of Scope

ASOS-008 owns the product API contract. Auth, job processing, external provider
calls, staging and production deployment are outside this foundation. Dev
services use local configuration and synthetic data.

## Progress

- [x] 2026-11-06 Confirmed a running Docker Engine and read ASOS-007 requirements.
- [x] 2026-11-06 Built the API, worker, first migration and admin shell.
- [x] 2026-11-06 Verified Docker startup, readiness, migration, config rejection,
  browser behavior and database persistence across shutdown.
- [x] 2026-11-06 Independent review identified a readiness gap and documentation
  prerequisites. Addressed and checked them. The PR records the review gates.

## Surprises & Discoveries

The official PostGIS manifest provides amd64 only. Docker emulation ran
PostgreSQL 18.6 and PostGIS 3.6.4 successfully on arm64. The other runtime
images are native. Readiness now calls a PostGIS function and verifies
access to the required region columns without reading rows.

## Decision Log

- 2026-11-06 Use a separate one-shot migration service. API and worker wait for
  successful migration, and each verifies database readiness at runtime.
- 2026-11-06 Bind local HTTP ports to loopback. PostgreSQL and SMTP stay inside
  Compose. Use the admin origin to reach the API readiness endpoint.
- 2026-11-06 Use dev-only configuration and keep external integrations disabled.
  Reject staging and production startup while their configuration is unimplemented.

## Outcomes & Retrospective

The Docker stack reaches readiness from an empty database. Tests covered
migration replay, invalid polygons, SMTP capture and recovery after dependency
outages. Chromium rendered the same-origin status page. Shutdown preserved
the database, and both Go processes handled SIGTERM.

## Context and Orientation

ASOS-007 depends on ASOS-001. The spec's architecture, data conventions and
configuration are in sections 11, 12 and 16. Mobile uses its existing build paths.
This plan adds backend/, admin/, infra/compose.dev.yaml and root make targets.

## Architecture

Go/Gin API and a separate Go worker share pgx and sqlc database access. Both serve
GET /healthz and GET /readyz on their internal port 8080. Liveness indicates a
running process. Readiness checks PostGIS and the initial schema. The admin shell
uses the API readiness endpoint through its own origin. It has no account or case
data. Mailpit captures development SMTP traffic inside the stack.

## Plan of Work

Build native container images and wire health dependencies. Apply the first
transactional migration with PostGIS and service_regions. Add an explicitly
opt-in DEMO seed. Build the admin assets in Docker and serve a basic status shell.

## Concrete Steps

Run make dev-up from the repository root. Check API and worker readiness, the
admin shell and Mailpit. Run make db-migrate again and check the schema and
PostGIS with psql inside the database container. Run make test-backend and
make admin-check using the container toolchains. Run make dev-down.

## Validation and Acceptance

Start from a fresh isolated Compose project, reach healthy states, confirm
PostGIS and spatial constraints, rerun migration, reject unsupported production
configuration, verify DB outages change readiness, and stop the project cleanly.
Verify the actual admin page loads and shows readiness through its own origin.

## Risks and Mitigations

Pin images and dependencies. Use named volumes, health timeouts and a
transactional migration record. Do not print DSNs or credentials. Verify images
against the Docker Engine architecture before deciding on emulation.

## Idempotence and Recovery

Migration can run again without recreating existing data. Down preserves the
database volume. A disposable project name isolates test databases from any
developer data.

## Interfaces and Dependencies

Go 1.27.3, Gin 1.12.0 and pgx 5.12.0 provide the container services, with
BSD and MIT upstream licenses. sqlc 1.31.1 generates the pgx bindings. The
database uses PostgreSQL and the GPL PostGIS extension. Node 24.22.0 builds
React 19.3.1, TypeScript 7.0.2 and Vite 8.3.6 assets. NGINX serves them and
Mailpit captures synthetic SMTP messages. The container setup follows the
upstream tools and avoids maintaining a custom PostGIS build. Runtime
images contain the app binaries or static assets. See the compatibility
matrix and evidence for size, platform checks and exact image pins.

## Artifacts and Notes

Record Compose verification in docs/test-evidence/asos-007-local-stack.md.
