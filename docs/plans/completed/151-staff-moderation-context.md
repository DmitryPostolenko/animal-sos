# ExecPlan 151 — Tie moderation to the active review

Status: Completed

## Purpose / Big Picture
Resolve A5 and A6. Closing the review during MFA must cancel the unsent action. Show the reported message only after an authorized and audited explicit request.

## Non-Goals / Out of Scope
Keep the existing decision and sanction rules and staff session policy. Do not fetch a whole chat or reveal a participant profile. No live providers, release, deployment or hosted CI.

## Progress
- [x] 2026-12-29. Confirm the baseline and scope in docs/post-refactor-audit.md.
- [x] 2026-12-29. Implement the corrections and exercise failure paths.
- [x] 2026-12-29. Validate the integrated change and reconcile the backlog.

## Surprises & Discoveries
Rechecking the same session initially discarded an unresolved reply. Two sanctions of the same kind could also look identical. Preserve the request across temporary suspension, show the target ID with the result and recheck a late authorization failure only in the original active workspace.

## Decision Log
- 2026-12-29. Fence unsent writes by view, target and staff session. Preserve a visible, same-key recovery route once dispatched. Resolve a message only from its report ID with current staff scope and an audit reason in the same transaction. Expose only the exact message ID, text and timestamp.

- 2026-12-29. Use the existing staff chat history view for sender erasure, retention and case deletion rules. Return unavailable when a complaint no longer has an active review or the message cannot be read. Leave ordinary message visibility unchanged.

## Outcomes & Retrospective
A5 and A6 are covered locally. Closing an editor before dispatch cancels the unsent change. A dispatched change stays visible in the same live workspace, including through a transient session check. Retry preserves its identity and payload. The workspace drops the attempt on session, user or grant replacement. There is no persistent browser storage or recovery across a full reload.

The API discloses a single reported message only in the current review or appeal and commits the read audit first. Subsequent sanctions remain independent scoped writes.

## Context and Orientation
Admin report views, shared staff command hook, scoped reports, Messaging and the existing audited chat read. See the report section of docs/specification.md and the staff operation map.

## Architecture
Fence unsent writes by view, target and staff session. Preserve a visible, same-key recovery route once dispatched. Resolve a message only from its report ID with current staff scope and an audit reason in the same transaction. Expose only the exact message ID, text and timestamp.

## Plan of Work
Add POST /admin/reports/{id}/message/access with staff session, CSRF, reason and no-store response. Recheck scope and availability on access and action. Reconcile OpenAPI, staff views, tests and operation inventory.

## Concrete Steps
Use the existing test fixtures and reproduce the affected states, implement the smallest changes that preserve unrelated behavior and verify the outcomes below. Run make pr-check on the committed tree.

## Validation and Acceptance
Use the staff mock transport for delayed proof success and failure, unmount, target/session change and uncertain writes. Verify report ID binding, reason, audit rollback, deletion and revoked regional access in Docker/PostGIS. Run typecheck, UI tests, build and the committed-tree check.

## Risks and Mitigations
Never surface text in URLs, lists, audit metadata or logs. Clear stale results. A failed audit or deleted target cannot deliver text. Generic errors disclose no unauthorized target information.

## Idempotence and Recovery
A sensitive read is separately audited on every request. Keep the existing idempotency key and payload for ambiguous writes. The additive route and UI can be reverted together.

## Interfaces and Dependencies
Existing roles and current case region, existing audit log and message visibility rules. No schema change planned.

## Artifacts and Notes
Use synthetic data only. Retain private logs outside the checkout and report results separately from field evidence.

Docker ran TestReportModerationIntegration and TestModerationActionsIntegration with local PostGIS and Mailpit. All 38 tests including subtests passed. A forced audit failure withheld text, repeat reads logged separate entries, a regional move blocked both the read and a sanction, and the appeal reopened access until erasure. Architecture, application and affected module tests passed. The admin tooling image ran type checking, build, 87 tests with simulated HTTP and Biome. These results do not cover a hosted staff browser.
