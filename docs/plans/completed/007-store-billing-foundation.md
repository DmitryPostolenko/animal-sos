# ExecPlan: ASOS-006 — store billing foundation

Status: Completed
Created: 2026-11-06
Task: ASOS-006

## Purpose / Big Picture

Check Play Billing and StoreKit compatibility with the mobile stack while
voluntary support remains disabled. Exercise the available local StoreKit test
environment and document the exact inputs needed for real store acceptance.

## Non-Goals / Out of Scope

No real charges, store account creation, product publication, external store
connection, live product IDs, monthly support or purchase UI. Full catalog,
purchase outcomes, backend verification/ledger and finish/consume policy are P7.
No SDK result grants rescue permissions or changes case priority.

## Progress

- [x] (2026-11-06) Push foundation merged; local map and persistent draft verified.
- [x] (2026-11-06) Play Billing9.1.0 and Apple local StoreKit testing documentation checked.
- [x] (2026-11-06) SDK-free disabled support boundary and native host adapters.
- [x] (2026-11-06) Android SDK build and six runtime checks, repeated without network after SDK telemetry review.
- [x] (2026-11-06) Local StoreKit probe passes twice on iOS27.2; earlier setup/empty-result failures retained in evidence.
- [x] (2026-11-06) Unconfigured startup/draft checks and exact environment/provider evidence.
- [x] (2026-11-06) Independent review found no actionable defects.
  Current-head self-review and GitHub review status are recorded in the PR.

## Surprises & Discoveries

Play Billing constructs DataTransport and queues a diagnostic event on client
disposal without a store connection. The native probe now requires an offline
emulator, and the test queue is removed before reconnecting. Application startup
does not construct a billing client.

The first unsigned iOS test could not activate StoreKitTest configuration and
fell through to an empty anonymous sandbox catalog query. No purchase ran. The
test now requires a working local session and an Xcode-environment test transaction
before querying the catalog. Ad-hoc simulator signing alone did not fix the iOS26.4 service failure. On iOS27.2,
the first local query returned no unfinished transaction. The final isolated
opt-in scheme and one repeat passed the unchanged assertion. The earlier
empty result on the new simulator remains unexplained; no production recovery claim is made.

## Decision Log

- Support is disabled in both hosts; application startup does not connect to a
  store or request products/purchases. Date: 2026-11-06.
- Use Play Billing9.1.0 in the Android host and StoreKit2 from the installed Apple
  SDK. No third-party billing service is added. Date: 2026-11-06.
- Local StoreKit fixtures use clearly marked DEMO consumable IDs and prices only
  in the native test target. They do not define the product catalog or create
  store products. Date: 2026-11-06.

## Outcomes & Retrospective

Android and iOS native foundations build and keep support disabled. Six Android
cases pass with the SDK probe explicitly enabled on an offline emulator. The
normal iOS suite passes two cases and intentionally omits the opt-in SDK probe;
draft restart also passes. The isolated StoreKit probe passes twice on iOS27.2.
Store sandbox acceptance, production recovery and backend purchase processing
remain open without configuration and implementation. Exact earlier failures
and the first anonymous sandbox lookup are retained in p0-billing.md.

## Context and Orientation

ASOS-006; specification §10; partial AC-29/30/32/35. The app has no support UI,
accounts, backend ledger or store configuration. M0 rescue remains independent
of paid support. ASOS-030/031 implement final payment behavior.

## Architecture

SupportBilling exposes a disabled availability result without native SDK types.
Native adapters keep store code outside commonMain. Do not add speculative
purchase APIs or claim a verified purchase result before the ledger exists.
Native tests may construct an unconnected Play Billing client and use an isolated
Xcode StoreKit session. Test transactions never grant application capabilities.

## Plan of Work

Pin the Android SDK and add the disabled native boundaries. Build both hosts.
Use Android instrumentation to verify the client can be constructed/disposed
without connecting and the host remains disabled. Add a test-only local StoreKit
configuration; query the DEMO catalog and inspect a synthetic unfinished
transaction if the installed runner supports it. Keep fixtures out of app
resources and normal launch settings. Recheck the draft startup path.

## Concrete Steps

Use scripts/with-mobile-env.sh for the Android build and the AnimalSOS Xcode
scheme on the existing dedicated emulator/simulator. Record exact commands and
results in docs/test-evidence/p0-billing.md. Resolve dependencies before recording
the final SDK version and transitive privacy impact.

## Validation and Acceptance

Native SDKs compile. Both app adapters report disabled and have no automatic
store call, purchase entry point or effect on rescue/draft state. Android test
constructs an unconnected client and disposes it. Native local StoreKit testing
has an explicit result, with failures reported as blockers rather than passes.
Record real-store pending/cancelled/failure/recovery cases still requiring access.

## Risks and Mitigations

Billing SDKs can add transitive libraries and eventual disclosure obligations.
Inspect runtime dependencies/merged manifest; distinguish test harness behavior
from application startup. Never log purchase tokens or signed transaction data.
Local transaction verification does not prove server verification or revenue.

## Idempotence and Recovery

Local test sessions clear their DEMO transactions. Revert this change to remove
the disabled adapters/dependency. No server data or store products are created.

## Interfaces and Dependencies

Play Billing9.1.0 (Android), StoreKit2/StoreKitTest (Apple SDK; tests only for the
latter). Google Play SDK use and distribution follow its published terms; no
store agreement or account change is accepted here. StoreKit ships with the
installed Xcode SDK. SDK/package size and disclosures need release review.

## Artifacts and Notes

Artifacts: SupportBilling.kt, native adapters/tests, DEMOSupport.storekit,
the AnimalSOSStoreKit test scheme, docs/test-evidence/p0-billing.md and
mobile/docs/platform-adapters.md.
Primary sources:
- https://developer.android.com/google/play/billing/release-notes
- https://developer.android.com/google/play/billing/integrate
- https://developer.android.com/google/play/billing/test
- https://developer.apple.com/documentation/storekittest/sktestsession
- https://developer.apple.com/documentation/xcode/setting-up-storekit-testing-in-xcode
