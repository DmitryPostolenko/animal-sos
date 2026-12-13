# ADR 0008 — Mobile assembly and feature clients

Status: Accepted, 2026-12-13

## Context

The case adapter implemented eight feature interfaces. Media also called its HTTP helpers. Compose built the controllers, discovered two caches through a draft storage cast and subscribed to account changes. Splitting these responsibilities must preserve request identity, account scope and access revocation.

## Decision

Stay in the current KMP module. The following files are relative to [the shared source set](../../mobile/composeApp/src/commonMain/kotlin/animalsos).

| Boundary | Responsibility |
|---|---|
| [AppGraph.kt](../../mobile/composeApp/src/commonMain/kotlin/animalsos/AppGraph.kt) | Assemble application services once per host controller. Without a backend origin, open local drafts without creating network clients or starting session observers. |
| [AppController.kt](../../mobile/composeApp/src/commonMain/kotlin/animalsos/AppController.kt) | Forward foreground, background and push events from platform hosts. |
| [SessionCoordinator.kt](../../mobile/composeApp/src/commonMain/kotlin/animalsos/SessionCoordinator.kt) | Defer device and message draft ownership changes during uncertain restoration. Invalidate private views immediately when there is no verified owner. Forward ended sessions with the original owner ID. |
| [AppNavigation.kt](../../mobile/composeApp/src/commonMain/kotlin/animalsos/navigation/AppNavigation.kt) | Render the current route and handle returns under [ADR 0007](0007-mobile-navigation.md). |
| [FeatureClients.kt](../../mobile/composeApp/src/commonMain/kotlin/animalsos/FeatureClients.kt) | Bind controllers to their client interfaces. Share lifecycle commands between reporter and responder. Chat reads current access through those same clients. |
| [ApiTransport.kt](../../mobile/composeApp/src/commonMain/kotlin/animalsos/network/ApiTransport.kt) | Apply the API origin, query encoding, headers, timeouts, expected statuses, response decoding and safe errors. Each feature owns its endpoints and projections. |

One SessionRepository implements the owner-bound TokenProvider for the connected application. Each authenticated operation stays inside its callback through completion and refresh. A retry uses the original command identity and expected version. Public reads omit credentials. Authentication endpoints retain their own response rules. Media uses the API transport for grants and a separate transfer client for bytes. Only the authorized same-origin stream receives a bearer token.

Platform factories create [RoomAppStorage](../../mobile/composeApp/src/commonMain/kotlin/animalsos/drafts/data/RoomAppStorage.kt) per storage namespace. The three adapters share one lazy database. Pass DraftStorage, PublicCaseCache and InboxPreviewCache separately. Keep the pilot namespace derived from its origin and credentials in the platform secure store.

## Consequences

Add an endpoint to its feature client and exercise the production bindings in a mock HTTP test. Changes to storage adapters require native reopen and isolation checks. No new schema, access rule or retention policy follows from these bindings.

See [ASOS-072 verification](../plans/completed/069-mobile-feature-clients.md).
