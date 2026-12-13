# ASOS-072 — Separate mobile assembly, session coordination and feature clients

Status: Completed

## Purpose / Big Picture

After ASOS-071, isolate request construction and session wiring from screens so a change to one capability can be reviewed at that capability. Keep the mobile behavior, wire contracts and privacy rules in specification sections 3–5 and 8–10.

## Non-Goals / Out of Scope

No new endpoints, schema, storage lifetime, dependencies, release configuration or UI flow. ASOS-076 owns interrupted draft and message policy. Keep provider keys, real delivery and hosted workflows out of these checks.

## Progress

- [x] 2026-12-13 — Compared the current assembly, Room wiring and HTTP adapter to main at 28bffb4.
- [x] 2026-12-13 — Split the HTTP adapter, separated composition from navigation, bound explicit cache ports and extracted session observation.
- [x] 2026-12-13 — Verified all previous HTTP scenarios plus cross-feature refresh, local-only startup, session coordination and Room isolation.
- [x] 2026-12-13 — Passed the local PR suite on a clean snapshot of the implementation commit.

## Surprises & Discoveries

Publication and assignment both consume case lifecycle operations. Chat checks the current assignment through an owner or responder read. Media currently calls request helpers on the case adapter. Draft storage implicitly controls availability of two unrelated caches.

## Decision Log

2026-12-13 — Keep the existing KMP module and constructor injection. Share lifecycle operations and the owner-bound token provider so new feature clients do not fork refresh state. Build storage adapters around a single lazy database per host namespace.

## Outcomes & Retrospective

All 33 original operation bodies match after accounting for the dispatch target. All 28 original HTTP tests are present exactly once. One deterministic test now challenges a reporter edit and inbox acknowledgement together. Both retry through the same session rotation and the edit preserves its version, key and body.

## Context and Orientation

Start in mobile/composeApp/src/commonMain/kotlin/animalsos. The Android and iOS entry points provide platform adapters. The shared cases, responder, notifications, push, moderation and media packages have existing consumer interfaces.

## Architecture

The [app graph](../../adr/0008-mobile-feature-clients.md) binds individual ports. Session observation handles owner changes and private state invalidation. Navigation renders the graph's controllers. API transport owns common HTTP rules. Each feature supplies its path, body and response mapping. Auth rotation stays in SessionRepository.

## Plan of Work

Extract the transport and clients. Pass storage explicitly from each platform. Separate the controller, graph and session coordinator from Compose. Route existing tests through the production bindings and add regression coverage for boundaries and failure paths.

## Concrete Steps

Run the shared host tests, Android runtime locks, debug assembly, instrumentation assembly, lint and iOS simulator compilation with scripts/with-mobile-env.sh and the mobile Gradle wrapper. Exercise Room and startup on an isolated Android emulator. Run make pr-check, make secret-check and git diff --check.

## Validation and Acceptance

Preserve anonymous public reads, authenticated owner checks, status and retry mapping, no-store, idempotency keys, version checks, privacy projections and media timeouts. Verify account replacement, pending restoration and sign-out, optional caches and the existing local-only mode. Check platform builds independently from device evidence.

## Risks and Mitigations

Splitting clients can introduce separate refresh locks or duplicate reads. Bind one transport and session per connected application. Use the same lifecycle adapter for both channels. Do not make caches or credentials cross pilot namespaces.

## Idempotence and Recovery

Preserve request identities across retries and never replay a write on a session transition. A rollback restores earlier wiring with the same database, secure stores and backend.

## Interfaces and Dependencies

Keep the app behavior, case and assignment versions, headers, DTOs and error semantics. The debug Android factory now creates the same three storage adapters as the pilot factory. Its only caller no longer supplies a draft store. No database migration or backend changes.

## Artifacts and Notes

Checked on an arm64 Mac in an isolated checkout of 28bffb4 with the changes above. Use the project JDK and SDK with the offline Gradle wrapper.

```sh
scripts/with-mobile-env.sh mobile/gradlew -p mobile --offline :androidApp:checkAndroidRuntimeLocks :composeApp:testAndroidHostTest :androidApp:assembleDebug :androidApp:lintDebug :androidApp:assembleDebugAndroidTest :composeApp:assembleAndroidDeviceTest :composeApp:compileKotlinIosSimulatorArm64
scripts/with-mobile-env.sh mobile/gradlew -p mobile --offline :composeApp:iosSimulatorArm64Test --device "$ANIMAL_SOS_IOS_SIMULATOR" --tests 'animalsos.drafts.data.DraftDatabaseTest' --tests 'animalsos.cases.Http*Test' --tests 'animalsos.cases.FeatureClientsTest' --tests 'animalsos.AppGraphTest' --tests 'animalsos.SessionCoordinatorTest'
```

- The local `make pr-check` snapshot passed Android locks, host tests and debug assembly. Docker checks passed for migration coverage, replay and rollback, Go tests and lint, 119 OpenAPI operations, sqlc drift, admin build and 29 admin tests.

- Android runtime locks, debug assembly, lint and both instrumentation APKs passed. All 181 shared host tests passed without skips.
- A new API 28 arm64 emulator ran NavigationRecreationTest and the offline MobileReadinessTest at 200% font scale. The shared APK ran DraftDatabaseTest, SecureSessionStoreTest and NearbyFilterAccessibilityTest. All nine passed. The storage test wrote one pilot namespace and observed empty drafts and caches in another.
- Kotlin compilation for the iOS simulator and 35 selected tests passed on an isolated iPhone 18 Pro simulator with iOS 27.2. Select DraftDatabaseTest, AppGraphTest, SessionCoordinatorTest, FeatureClientsTest and the HTTP suites under animalsos.cases. The native linker printed cache object warnings. The test executable ran and emitted all 35 results.
- Android release assembly passed with the isolated HTTPS fixture, rehearsal map and synthetic policy files. The unsigned APK is for build verification only. No signed installation, physical devices, real delivery, live providers or store checks.
