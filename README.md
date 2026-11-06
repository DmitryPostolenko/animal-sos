# Animal SOS

Animal SOS helps people report an animal in distress, find a suitable verified
responder and record the case outcome.

## Development status

The Android and iOS foundation builds and launches a shared screen in English
and Bulgarian. The map, persistent drafts, backend, notifications and payments
are planned. This is not an operational emergency service.

See [local build commands](docs/standards/testing.md#commands),
[verified toolchains](docs/compatibility.md) and [current progress](docs/progress.md).

## Product and architecture

M0 is a closed operational pilot with SOS reporting, coordination, moderation
and data deletion. M1 adds one-time support through the app stores. Monthly
support remains off until separate product and store gates are met.

The next mobile milestone is manual point selection with a draft that survives
restart.

The target stack is Kotlin/Compose Multiplatform, Room, Ktor and MapLibre;
Go/Gin with PostgreSQL/PostGIS and an outbox worker; React/TypeScript for admin.
Provider integrations include MapTiler, private R2, FCM/APNs and store billing.

- [Product specification](docs/specification.md)
- [Implementation roadmap](docs/implementation-plan.md)
- [Architecture and module boundaries](docs/standards/architecture.md)

## Contributing

Start with [AGENTS.md](AGENTS.md) and the [development standards](docs/standards/index.md).
The [planning guide](.agent/PLANS.md) describes substantial implementation tasks.
