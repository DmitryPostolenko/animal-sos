# ExecPlan 156 — Verify the Android journey after optimization

Status: Completed

## Purpose / Big Picture
Exercise step 4 of the post-refactor audit on a single synthetic SOS. Confirm the Android application can recover interrupted receipts and coordinate private help on the same case through a change in eligibility and a recorded outcome.

## Non-Goals / Out of Scope
No production code changes, optimization exceptions for shipping builds, identity changes, distribution signing, external services, hosted CI, distribution or physical pilot. Keep the existing private ingress and authorization rules.

## Progress
- [x] 2026-12-29. Confirm plans 149–155 landed. Check the existing separate journeys and their test assumptions.
- [x] 2026-12-29. Prepare an isolated optimized emulator client, disposable services and a repeatable scenario.
- [x] 2026-12-29. Verify outcomes on Android and in PostGIS. Record the observed limits and evidence.

## Surprises & Discoveries
Both the app and its paired Android tests compiled with R8. The first runner crashed on the missing AndroidX tracing API before any case was created. Android 16 Play images may use the MediaProvider module for the system picker. The stock application rejected the local certificate at the trust anchor. The test copy, with scoped roots and DNS, accepted it.

R8 removed a parameter from a callback implemented by the separate coroutine test dispatcher. It also renamed a Kotlin default method that instrumentation called by its original name. Keeping library class names created an inaccessible superclass. The final fixture permits class renaming and preserves directly called members and callbacks in shared libraries. The [evidence](../../test-evidence/optimized-android-journey.md) records the analysis limits. No production rule or application class exemption was added.

## Decision Log
- 2026-12-29. Keep all test credentials, private roots, client modifications for local routing, and outputs in a disposable, untracked rehearsal. Use the existing synthetic policy fixtures, test DNS and scoped roots. Verify optimization and actual device results separately from APK creation.

- 2026-12-29. Use a single case, two volunteers and an author. Blocking the first volunteer ends the original assignment. Keep the public nearby card available. Check private grants independently on the server since a public UI assertion cannot prove an authenticated denial.
- 2026-12-29. Pair the app and test APKs with the release test build type in a scratch copy. Inspect direct library references from instrumentation there. Keep test-only changes to tracing and test dependencies out of the application build and distinguish this result from stock release behavior.

- 2026-12-29. Use a disposable moderator with an explicit regional grant and fresh MFA. Exercise the real decision route. The operator browser was outside this device test.
- 2026-12-29. Keep public, participant and database checks separate. Verify grant loss, reporter access and the current match immediately after the block. Assess cold-start refresh after the completed journey so it cannot change the measured interruption sequence.

## Outcomes & Retrospective
The single-case exercise passed on a fresh isolated API 36 emulator. There was one creation and one message after both manual retries. The first volunteer opened the moderated photo. Blocking ended that assignment, removed eligibility and photo access, and kept the author's photo visible. A second volunteer claimed the same SOS and recorded assistance provided. PostgreSQL confirmed each transition. The release variant used test-only instrumentation support, scoped roots and disposable signing. Stock release trust rejection passed separately. A field run is still required.

## Context and Orientation
This follows the [audit](../../post-refactor-audit.md#recommended-sequence-and-remaining-decisions), the completed local fixes, ASOS-040 and ASOS-044. See mobile/androidApp/src/androidTest, scripts/prepare-pilot-photo-rehearsal.py and infra/compose.pilot-journey.yaml. It does not depend on a real ASOS-078 candidate.

## Architecture
Keep the tested flow on the normal public and authenticated contracts with Docker PostGIS, the API, worker, media processing and Mailpit behind local TLS. Use a single case ID to reconcile the client actions with the server. No schema or API changes.

## Plan of Work
1. Establish an optimizer-compatible test boundary and validate trust in the private rehearsal.
2. Interrupt publication and messaging, verify private media and revocation, then use an eligible replacement and record an outcome.
3. Corroborate the result with aggregate database assertions. Document reproduction and any gaps.

## Concrete Steps
Use a fresh private Compose project with the synthetic lost-receipt and photo fixtures, an isolated API 36 emulator, a temporary local signer and a private copy for scoped trust. Run checks with local dependencies. Keep durable notes outside the worktree until sanitized. Run make pr-check on the committed tree.

## Validation and Acceptance
Require the real optimized Android client against local services. Confirm a single publication and message after retries, allowed private photo display, loss of prior access, distinct subsequent help, and an explicit terminal outcome on that case. Record how role and access transitions occurred. Do not equate this local evidence with a signed distribution candidate or field acceptance.

## Risks and Mitigations
Use synthetic content only. Keep real providers disabled. Fail closed if a selected emulator, database or port is not owned by this rehearsal. Do not log OTPs, raw photos, signed addresses, exact points, chat or tokens.

## Idempotence and Recovery
Start with fresh synthetic identities and a fresh project or clean disposable fixture. Remove only this plan's emulator and disposable Docker resources after verification. Preserve sanitized results for review.

## Interfaces and Dependencies
Android API 36, R8, Compose, local Caddy, PostGIS, Mailpit and the application adapters. No external keys or account sessions required.

## Artifacts and Notes
Use a local record of build, variant, mapping, scenario and aggregate counts. Keep private binary artifacts and credentials out of Git.

- See the [run instructions and aggregate assertions](../../test-evidence/optimized-android-journey.md). The launch required both explicit probe flags, API 36, a non-debuggable host and an emulator hardware check. The local preflight verified an empty gallery and no accounts.
- Local Compose ran PostGIS, mail, media processing and the existing receipt interruption fixture. Eight phases used one synthetic UUID. No archived content, code or configuration came from a live provider.
- The cold-start exercise consumed one expired demo access session and produced one active successor and a single replay receipt. Both app and test APKs passed signature verification. The ordinary debug test compilation and lint passed.
- The disposable AVD, test key, containers, networks and volumes were removed. The local results and mappings were retained separately. Keep real credentials, production signing, external services and physical verification out of this evidence.
