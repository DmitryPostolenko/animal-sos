# ExecPlan 152 — Keep operator oversight through restricted intake and interrupted matching

Status: Completed

## Purpose / Big Picture
Resolve A1, A2 and B4. Route restricted submissions to scoped staff, monitor an ordinary assignment during a visibility hold, record voluntary releases and resume missed matching after an outage.

## Non-Goals / Out of Scope
Preserve priority, current staff scope and participant grants. Keep the primary assignment and restore its access only under current rules. Leave the separate reminder and review work to later plans. No live providers, release, deployment or hosted CI.

## Progress
- [x] 2026-12-29. Confirm the baseline and scope in docs/post-refactor-audit.md.
- [x] 2026-12-29. Implement the corrections and exercise failure paths.
- [x] 2026-12-29. Validate the integrated change and reconcile the backlog.

## Surprises & Discoveries
Existing generic superseded jobs cannot distinguish a regional interruption from other stale work. Use an explicit terminal reason from the worker on new attempts and leave ambiguous history for scoped inspection. A fast replacement can keep the same case status and visibility, so retirement also follows the assignment itself. A regional writer that takes a case lock could invert the normal worker lock order.

## Decision Log
- 2026-12-29. Use the same database transaction as each state change. Staff reviews a restricted intake through its existing scoped queue, including after hours. Restoring visibility or ending the assignment ends the hold. Voluntary release gets an independent operator notice even after reassignment. Reconcile only the eligible missed dispatch for the current generation.

- 2026-12-29. A hold ends when the assignment ends or the responder is eligible again. Recheck a restored grant after profile approval, region activation and edits to enabled coverage. A coverage edit by itself cannot initiate another matching wave.
- 2026-12-29. Only the reporter can see the new coordination status in the private projection. Allow a phone withdrawal during a hold, strictly as the sole edit. Keep a pending message protected until fresh access is established.

## Outcomes & Retrospective
Restricted submissions reach the regional queue once with or without a photo. Ordinary assignees keep their slot without private access while a hold is open. Eligible responders can still coordinate. The operator can restore visibility and cannot dismiss a hold manually. The reporter can revoke a shared phone number during the hold. Voluntary release leaves an independent notice. Reactivation resumes only attributable, still-current missed jobs. See [ADR 0015](../../adr/0015-operator-continuity.md) and the [upgrade procedure](../../runbooks/deployment.md).

## Context and Orientation
Rescue publication, visibility and release commands, case tasks and status readers, Geo region updates, Staff operations and mobile case status. See the audit, dispatch invariants and visibility tests.

## Architecture
Use the same database transaction as each state change. Staff reviews a restricted intake through its existing scoped queue, including after hours. Restoring visibility or ending the assignment ends the hold. Voluntary release gets an independent operator notice even after reassignment. Reconcile only the eligible missed dispatch for the current generation.

## Plan of Work
Add scoped task kinds, lifecycle and filters. Surface an accurate status to the reporter and warn staff before a restrict action. Preserve private access denial for an ordinary assignee. Cover the positive and negative reactivation paths with idempotent tests.

## Concrete Steps
Use the existing test fixtures and reproduce the affected states, implement the smallest changes that preserve unrelated behavior and verify the outcomes below. Run make pr-check on the committed tree.

## Validation and Acceptance
Run Docker PostGIS scenarios for restricted intake and replay, hold, approved control, concurrent assignment, rollback, restore, release with fast reassignment, missed dispatch and a closed case. Exercise the affected client contracts and displays.

## Risks and Mitigations
Never offer a restricted SOS to ordinary matching or expose its private point. Do not retain obsolete holds or increment unrelated generations. Verify lock ordering and preserve worker leases.

## Idempotence and Recovery
Use a forward migration and uniqueness under retries. Keep already applied migrations unchanged. Roll back dependent clients before removing any new contract and retain staff history.

## Interfaces and Dependencies
PostGIS, existing worker, staff task and case APIs. Keep public search and sealed private projection unchanged.

## Artifacts and Notes
Use synthetic data only. Retain private logs outside the checkout and report results separately from field evidence.

The focused Docker checks passed assignment policy, assignment, moderation, late rollback and restored grants. The staff UI passed 91 tests, type checking, build and Biome. The client passed 235 Android host tests and Android lint. iOS arm64 main and test sources compiled. The new status was verified in code and simulated requests only. No physical device or live provider evidence. SQLFluff and sqlc vet passed.

`make test-integration` passed on the final source in four disposable Docker projects, with 49 top-level checks, 343 passes including subtests, no skips and 11 live local OpenAPI responses. This includes publication with a private photo, scope, racing claim, replay, recovery under a held case lock and late failures in the original transactions. The targeted Docker race run passed for Cases, Staff and Notifications (21 packages with tests). The first broad run used a moving worktree, so only the complete repeat counts. Docker space exhaustion interrupted interim fixture setup before this repeat. Independent review corrections covered restored grants and consent withdrawal.
