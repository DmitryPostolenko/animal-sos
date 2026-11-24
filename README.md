# Animal SOS

Animal SOS helps people report an animal in distress, find a suitable verified
responder and record the case outcome.

## Development status

The Android and iOS app includes an offline demo map, manual location confirmation
and a persistent local draft in English and Bulgarian. The local backend runs in
Docker and supports mobile sign-in with email codes captured by Mailpit.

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

Pull requests run backend, contract, admin, PostGIS integration, dependency and
secret checks, shared tests and Android/iOS builds. See the
[check commands and coverage](docs/standards/testing.md#commands).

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

Signed-in users can apply to help from their profile. Authorized staff can
review an application, approve its service area and verify capabilities. An
approved, available volunteer can see eligible open cases and claim one to
coordinate assistance, record progress and report an outcome. Releasing the
assignment reopens the case. Scoped operators can review requests, change an
assignment, reopen a case and link a duplicate.

The target stack is Kotlin/Compose Multiplatform, Room, Ktor and MapLibre;
Go/Gin with PostgreSQL/PostGIS and an outbox worker; React/TypeScript for admin.
Provider integrations include MapTiler, private R2, FCM/APNs and store billing.

- [Product API contract](contracts/openapi.yaml)
- [Product specification](docs/specification.md)
- [Implementation roadmap](docs/implementation-plan.md)
- [Architecture and module boundaries](docs/standards/architecture.md)
