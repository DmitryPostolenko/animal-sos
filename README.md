# Animal SOS

Animal SOS helps people report an animal in distress, coordinate with
volunteers and record what happened. A report does not guarantee a response.

## Development status

The [Android pilot](docs/runbooks/android-pilot.md) supports English and Bulgarian,
manual location confirmation, persisted drafts and a configurable map. Local
rehearsals use a synthetic map, Docker and Mailpit. The iOS simulator supports
development checks. [Pilot acceptance](docs/release/m0-checklist.md) is open.

See [local build commands](docs/standards/testing.md#commands),
[verified toolchains](docs/compatibility.md) and [current progress](docs/progress.md).

## Local development

Run `make dev-up` from the repository root with Docker Engine 28 or newer
and Docker Compose with `up --wait` support. The command builds the services,
applies the database migration and waits for readiness. Go and Node run in
containers. Copy `.env.example` to `.env` to override the local ports.

| Service | Address |
|---|---|
| Admin status | [localhost:13000](http://localhost:13000/) |
| API readiness | [127.0.0.1:18080/readyz](http://127.0.0.1:18080/readyz) |
| Mailpit | [127.0.0.1:18025](http://127.0.0.1:18025/) |

PostgreSQL, SMTP and the worker use the Compose network. `make db-seed` adds a
disabled synthetic region for local inspection. The database starts empty by
default. `make dev-down` stops the stack and keeps the database and local auth
key volumes. Use a synthetic address ending in `@example.invalid` to try
sign-in in a debug build on the Android emulator or iOS simulator. Keep the
API on its default port 18080 and read the code in Mailpit.

For local staff sign-in, first create an active account through the mobile flow.
Grant the first administrator to that account once, then open the admin panel
at `http://localhost:13000` and set up an authenticator. For a synthetic account
in the default local Compose project, run:

```sh
docker compose --project-name animal-sos --file infra/compose.dev.yaml \
  run --rm admin-bootstrap --email demo-staff@example.invalid
```

The admin panel uses Secure, HttpOnly cookies and an exact allowed origin.
Use `localhost` and the configured admin port for the local browser flow.
See [container commands](docs/standards/testing.md#local-stack) for migration
and checks.

## Product and architecture

M0 is a closed operational pilot with SOS reporting, coordination, moderation
and data deletion. M1 adds one-time support through the app stores. Monthly
support remains off until separate product and store gates are met.

Run `make pr-check` on the committed branch before pushing. See the
[local checks](docs/standards/testing.md#local-pull-request-checks) for automatic
pre-push checks and additional integration coverage. The optional GitHub Actions
workflow runs only on manual dispatch.

The backend validates draft points against enabled service regions and serves
regional reference contacts. After staff sign-in, the admin workspace exposes
the region settings and contact directory. The API supports case publication,
public list and map queries, and versioned edits by the reporter. Local reporting
defaults to read-only. Run `make test-integration` to exercise the case routes
with synthetic coverage. The debug mobile app can publish a draft, retry an
interrupted submission and open the confirmed case. It also displays nearby
cases, My cases and regional contacts. It can suggest possible matches, follow
safe updates and submit private witness observations. The demo map uses
approximate case points. See [mobile verification](docs/test-evidence/asos-015-mobile-publication.md)
for the local device setup. Configured push delivery and store acceptance
remain open.

During registration or from their profile, people can request help, volunteer
or choose both. Available volunteers with a service area can claim eligible
ordinary cases immediately. Specialist work requires approval of the relevant
capabilities. Reporters can correct a location, update their presence and
choose whether to share a phone number with the current volunteer. A release
reopens the case. Scoped staff can select an eligible replacement, moderate
content and handle duplicate reports.

The target stack is Kotlin/Compose Multiplatform, Room, Ktor and MapLibre;
Go/Gin with PostgreSQL/PostGIS and an outbox worker; React/TypeScript for admin.
Local checks use synthetic data, Mailpit and isolated object storage.
Android field maps, private R2 and push delivery require separate setup and
verification. Optional server geocoding stays off by default. iOS distribution
is paused and store billing is outside the closed pilot.

- [Product API contract](contracts/openapi.yaml)
- [Product specification](docs/specification.md)
- [Implementation roadmap](docs/implementation-plan.md)
- [Architecture and module boundaries](docs/standards/architecture.md)
