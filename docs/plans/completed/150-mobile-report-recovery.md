# ExecPlan 150 — Preserve mobile reports across retries and interruptions

Status: Completed

## Purpose / Big Picture
Address A3, A4, B7 and B8. A single user intent must not become two writes or lose its owner, content or selected image silently.

## Non-Goals / Out of Scope
No automatic republication, new public data or widening access. No live providers, release, deployment or hosted CI.

## Progress
- [x] 2026-12-29. Confirm the baseline and scope in docs/post-refactor-audit.md.
- [x] 2026-12-29. Implement the corrections and exercise failure paths.
- [x] 2026-12-29. Validate the integrated change and reconcile the backlog.

- [x] 2026-12-29. Verify a concurrent duplicate with a real PostgreSQL lock and an uncommitted receipt. The original owner and write set survive a busy response.

## Surprises & Discoveries
The original probe waited for SQL text as well as a lock. It timed out before it could prove contention. The fixture now checks the unique advisory gate and blocking backend directly, diagnoses early HTTP completion and uses a non-empty synthetic note. The first mobile run reproduced the old expectation that a permanent conflict could be retried. The updated scenario tests an explicit archive after restart and a separate successful replay after a lost response.

## Decision Log
- 2026-12-29. Preserve the exact pending command while the server is busy. Make definitive publication conflicts recoverable by explicit owner action. Keep pristine defaults distinct from stored user choices. Recheck current access after a native picker interruption and discard untrusted results.

- 2026-12-29. Keep one read-only local archive per draft store. Move the row atomically with the original owner, state and request ID and never overwrite an occupied slot. A new editor contains no copy of that content. Sign-out, deletion and retention also apply to this row.
- 2026-12-29. Room v5 adds observation_is_default. Prior rows do not say if a time was chosen explicitly. Preserve those values and prompt review. Do not downgrade a v5 database with a v4 client or use destructive migration.
- 2026-12-29. Keep pending observation retries inside the server receipt window, measured from first send. Reserve one minute for transit. Reject a backwards wall clock or expired monotonic interval and require acknowledgement before starting a new intent. The client cannot prevent a second write from another device or a new session.
- 2026-12-29. A returning picker must survive a lost foreground frame while exposing no private content. Only a marker identifying the original owner and case may survive process loss. Verify the owner projection, status, attachment count and upload availability again before selection. Sending still needs a separate action.

- 2026-12-29. A refresh response can have the same code as a case conflict. Return actual endpoint failures through the authenticated call before interpreting them. Refresh failures preserve the uncertain command and any retry delay. Recheck the window inside the authenticated observation callback, including any second call after rotation.
- 2026-12-29. On expiry, hide the archive immediately. Retain its identity for a failed delete in this session. On confirmed logout or account change retry owner cleanup before reopening even if the previous operation failed. Unknown ownership alone never authorizes purging a private slot.

## Outcomes & Retrospective
The same observation was replayed after contention and the original receipt was preserved. A session refresh conflict no longer releases an uncertain command. The new archive is an explicit way out of a permanent publication conflict. A guest remains isolated until owner verification. Restored native photo selection requires current access or offers a safe retry. The remaining distribution and field checks stay open.

## Context and Orientation
The KMP follow-up, draft and photo controllers under mobile/composeApp/src/commonMain own the state exposed to Compose. Cases owns observation receipts. See FR-REPORT-05 and the existing draft and photo flows.

## Architecture
Preserve the exact pending command while the server is busy. Make definitive publication conflicts recoverable by explicit owner action. Keep pristine defaults distinct from stored user choices. Recheck current access after a native picker interruption and discard untrusted results.

## Plan of Work
Test busy replies, delay and replay. Add a safe resolution to conflicting publication with restart tests. Refresh only untouched draft timestamps. Keep private bytes hidden during interruptions and provide actionable recovery on loss of state.

## Concrete Steps
Use the existing test fixtures and reproduce the affected states, implement the smallest changes that preserve unrelated behavior and verify the outcomes below. Run make pr-check on the committed tree.

## Validation and Acceptance
Run Android host tests and local mobile checks. Verify an in-flight duplicate in Docker PostgreSQL with one observation, event and receipt. Exercise valid and stale picker results, cancel, rotation and process recreation on an optimized local Android build where supported. Verify guest transfer, explicit time, wrong owner, lost reply and cold restart.

## Risks and Mitigations
Prevent a new idempotency key during uncertain delivery and prevent stale credentials or another account from recovering private data. No raw photos in persistence or logs.

## Idempotence and Recovery
Keep old drafts readable. Retry only after checking owner and access. Preserve uncertain submissions and let the owner act on a confirmed conflict. Ensure any local schema upgrade preserves rows and document rollback limits.

## Interfaces and Dependencies
Existing mobile API, Room draft store, Android and iOS adapters. Use the existing Compose test profile with external delivery disabled for server checks.

## Artifacts and Notes
Use synthetic data only. Retain private logs outside the checkout and report results separately from field evidence.

On macOS arm64, base 9c930fc, a focused Docker Compose run used the three local dev, integration and integration-subnet overlays with an isolated volume, test-only accounts, reports enabled and delivery off. The case-publication-test container ran go test ./internal/integration -run '^TestCaseFollowUpIntegration$' -count=1 -v. PostgreSQL blocked the first receipt insert. A duplicate got 409 REQUEST_IN_PROGRESS and a two-second retry delay. A separate read saw no partial data. After commit and the advertised delay the same command yielded one saved observation, one private event and one receipt.

Local device and controller evidence on the 9c930fc working branch used synthetic cases. The device harness and the API exercise are distinct.

- Android API 36 ARM64 on an isolated offline emulator. The Room Android device APK ran animalsos.drafts.data.DraftDatabaseTest via AndroidJUnitRunner. Three tests passed including migration, the owner-scoped archive, a reopen and storage namespaces. The iOS simulator task :composeApp:iosSimulatorArm64Test with the DraftDatabaseTest filter ran both migration and reopen checks successfully. The first boot was interrupted during simulator initialization under memory pressure. Check the two test results separately from startup.
- The private instrumented release harness used R8 9.3.16, the real OwnerCaseScreen, PhotoPanel, PhotoSupport, CaseBrowserController and native picker with synthetic CaseApi and PhotoApi adapters. It had a separate application ID, no network permission and no release credentials. It exercised the affected code, not a distribution artifact or a real permission server. The picker, controller and screen inputs matched the working tree. Two resource files gained only unrelated observation messages after the build.
- Cancel returned to the library without a failure prompt. A 15-second selection and a rotation with activity recreation offered upload after current access checks. A revoked first read, revoked secondary check and disabled uploads prevented selection. Process loss with a late successful result offered reselection instead of upload. No case reserved or transferred a photo. Independently repeated a slow selection and the second authorization refusal. No physical device, real data or external services.
- The revised two-phase Android publication conflict scenario compiled. Its previous device evidence predates the new explicit archive. Rerun the updated scenario before accepting a field candidate. No claim about that device journey or an unchanged client across a downgrade.

The final mobile sources ran 230 Android host tests across 33 suites with zero skips, errors or failures. The Gradle wrapper through scripts/with-mobile-env.sh ran :composeApp:testAndroidHostTest, :composeApp:compileKotlinIosArm64, :composeApp:compileTestKotlinIosArm64, :androidApp:assembleDebugAndroidTest and :androidApp:lintDebug offline. Source directories and Room schemas matched the inspected copy. Xcode 27.3 ran both AnimalSOSNativeTests/PhotoPickerTests on iOS 26.5 with signing disabled. HEIC conversion and system picker cancellation passed. Device checks cover the respective platform behavior and database adapter. The later session and controller edge cases were exercised in host tests. The local secret scan was clean. Require the exact committed-tree make pr-check and review evidence in the PR.
