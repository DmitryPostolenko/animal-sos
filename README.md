# Animal SOS

Animal SOS helps people report an animal in distress, find a suitable verified
responder and record the case outcome.

## Current state

The specification, implementation plan and development rules are in place.
The app, backend, integrations and CI have yet to be implemented. This is not
an operational emergency service.

- [Technical specification](Animal_SOS_MVP_TZ.md)
- [Implementation plan: 36 tasks](docs/implementation-plan.md)
- [Current progress](docs/progress.md)
- [Development standards](docs/standards/index.md)
- [Compatibility matrix](docs/compatibility.md)

## Delivery

M0 is a closed operational pilot with SOS reporting, coordination, moderation
and data deletion. M1 adds one-time support through the app stores. Monthly
support remains off until separate product and store gates are met.

The first technical milestone is an Android/iOS app with manual point selection
and a Room draft that survives restart.

## Planned stack

Kotlin Multiplatform / Compose Multiplatform, Room, Ktor, MapLibre/MapTiler;
Go/Gin, PostgreSQL/PostGIS, pgx/sqlc, worker/outbox; private R2, FCM/APNs;
React/TypeScript/Vite; Docker Compose/Caddy.

P0 will determine the versions and actual mobile topology. Build commands are
not available yet.
