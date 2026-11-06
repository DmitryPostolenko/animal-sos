# Animal SOS

Animal SOS helps people report an animal in distress, find a suitable verified
responder and record the case outcome.

## Development status

The Android and iOS app includes an offline demo map, point selection and manual
coordinate confirmation in English and Bulgarian. Coordinate entry remains
available when the map or GPS is unavailable. Persistent drafts, backend,
notifications and payments are planned. This is not an operational emergency service.

See [local build commands](docs/standards/testing.md#commands),
[verified toolchains](docs/compatibility.md) and [current progress](docs/progress.md).

## Product and architecture

M0 is a closed operational pilot with SOS reporting, coordination, moderation
and data deletion. M1 adds one-time support through the app stores. Monthly
support remains off until separate product and store gates are met.

The next mobile milestone is a local draft that survives restart.

The target stack is Kotlin/Compose Multiplatform, Room, Ktor and MapLibre;
Go/Gin with PostgreSQL/PostGIS and an outbox worker; React/TypeScript for admin.
Provider integrations include MapTiler, private R2, FCM/APNs and store billing.

- [Product specification](docs/specification.md)
- [Implementation roadmap](docs/implementation-plan.md)
- [Architecture and module boundaries](docs/standards/architecture.md)
