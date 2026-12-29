# ExecPlan 153 — Private updates for stalled cases

Status: Completed

## Purpose / Big Picture
Resolve A7. Let scoped operators send a fixed in-app reminder or contact request for an unresolved stalled case. Let the addressed participant respond privately. Show the difference between a posted request and an actual reply.

## Non-Goals / Out of Scope
No phone disclosure, push, arbitrary text, new roles, dispatch changes or automatic case transitions. No live providers, release, deployment or hosted CI.

## Progress
- [x] 2026-12-29. Confirm the baseline and scope in docs/post-refactor-audit.md.
- [x] 2026-12-29. Implement the corrections and exercise failure paths.
- [x] 2026-12-29. Validate the integrated change and reconcile the backlog.

## Surprises & Discoveries
A blocked case first waited for the handler deadline and returned a generic 503. Non-blocking incident locks now produce REQUEST_IN_PROGRESS without spending a reply. The original readiness query accepted the previous schema. Verify the new projection as well as storage. A participant prompt test without active device registrations could miss an unintended push, so both addresses now have synthetic active bindings.

## Decision Log
- 2026-12-29. At most one prompt per addressee and stalled incident across both templates. Check current role, scope, task and assignment. Staff inserts the private inbox item, receipt and audit atomically. Contact requires fresh MFA. A single fixed reply is visible to the scoped operator while work is current.

- 2026-12-29. A reminder asks about continued involvement. Contact asks if operator assistance is needed and requires fresh MFA. Either template spends the single slot for the active incident and recipient. The first fixed answer persists. All subsequent writes require a current participant grant. See [ADR 0016](../../adr/0016-private-outreach.md).
- 2026-12-29. Return 201 posted for durable storage and same-key replay. Distinguish a busy retry from a confirmed conflicting answer. Keep legacy inbox pagination separate from the opt-in list.

## Outcomes & Retrospective
The previously unregistered actions now use the private case workflow. Each current recipient can receive one controlled prompt per stalled incident and respond once. The staff panel keeps posting separate from replies and clears case data on loss of scope. An old mobile list excludes these notices. Posting and answering require no external provider. The fallback is manual review of the assignment in the staffed queue. These checks do not establish device notification delivery or operational staffing.

## Context and Orientation
Use the current stalled task, the staff case command transaction, Delivery inbox, administrative case view and mobile notifications. Replace the unregistered contact lookup and asynchronous reminder promises with the selected in-app procedure.

## Architecture
At most one prompt per addressee and stalled incident across both templates. Check current role, scope, task and assignment. Staff inserts the private inbox item, receipt and audit atomically. Contact requires fresh MFA. A single fixed reply is visible to the scoped operator while work is current.

## Plan of Work
Implement the shared eligibility and inbox rules, handler contracts, admin and mobile status and retry states. Opt in on the mobile inbox list to protect older parsers.

## Concrete Steps
Use the existing test fixtures and reproduce the affected states, implement the smallest changes that preserve unrelated behavior and verify the outcomes below. Run make pr-check on the committed tree.

## Validation and Acceptance
Run Docker PostGIS scenarios for role and region, CSRF, contact proof, retry and distinct clicks, current recipient, missing channel, failed storage, no push and an authenticated reply. Verify legacy visibility, mobile and staff UI, task resolution and data removal.

## Risks and Mitigations
Never include contact data, internal reasons or case content in a prompt. Recheck access for each operation. Explicitly label the human follow-up when no channel is available.

## Idempotence and Recovery
Use the stalled event and participant for deduplication. Retain the same key during a retry and make a repeated reply safe. Require a compatible cutover and forward correction for the schema.

## Interfaces and Dependencies
Staff case outreach API, private inbox projection, participant reply, database and mobile adapters.

## Artifacts and Notes
Use synthetic data only. Retain private logs outside the checkout and report results separately from field evidence.

With synthetic data, Docker PostGIS passed the full four-phase integration run (49 top-level checks and 347 passes with subtests, no skips, 11 live local OpenAPI responses). The HTTP probe covered two staff identities competing for one recipient, a late audit failure and same-key replay, changed regional scope, current eligibility, a held case lock, closure and case deletion. Both synthetic device bindings remained free of prompt push jobs. A separate upgrade probe rejected schema 0024 for missing inbox views and accepted 0025. SQL lint, client generation and OpenAPI validation passed (118 mapped operations, four contract-only, 76 fixtures and 46 inline examples). The Android host suite passed 242 tests, Android lint and both test APK builds succeeded, and the disposable API 36 emulator passed all three database tests. iOS arm64 main and test sources compiled. The two Room tests passed on an isolated iOS 26.5 simulator. Both temporary virtual devices were removed. Go race tests passed for the app, Staff and Notifications (15 packages with tests).

A delayed write denial originally left a reopened case visible. The regression test now requires revalidation in the same workspace after navigation and ignores replies after logout. The final admin run passed 118 tests, type checking, build and Biome. Staff tests cover lost scope on read, write, MFA and recovery, including a different region and unchanged session. The UI tests use a mock transport. On real local PostgreSQL a changed regional grant denied both the current view and a receipt replay during an active task. A held case returned a retryable conflict and the same participant subsequently replied. Review also identified a missing operation-map entry, now covered by the application inventory test.
