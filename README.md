# Animal SOS

Animal SOS helps people report an animal in distress, find a suitable verified
responder and record the case outcome.

## Current state

The specification, implementation plan and development rules are in place.
ASOS-002 delivered the Android/iOS foundation with a shared static screen;
builds and launches were verified. The backend, map, Room, push notifications,
payments and CI have yet to be implemented. This is not an operational emergency service.

- [Technical specification](Animal_SOS_MVP_TZ.md)
- [Implementation plan: 36 tasks](docs/implementation-plan.md)
- [Current progress](docs/progress.md)
- [Development standards](docs/standards/index.md)
- [ExecPlan rules](.agent/PLANS.md)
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

The [testing standards](docs/standards/testing.md) describe the current mobile
manifests and build commands. The [compatibility matrix](docs/compatibility.md)
records results and limitations. Physical device and store acceptance remain
separate checks.

## Contributing

Read AGENTS.md and the applicable standards, work on a separate branch, verify
the change and open a PR using the template. The workflow structure was adapted
from PrioPick; its source code, product rules, SDK configuration and secrets
were not copied.
