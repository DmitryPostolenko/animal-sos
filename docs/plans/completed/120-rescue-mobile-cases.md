# ExecPlan 120: Assemble the existing mobile Cases API under Rescue

Status: Completed

## Purpose / Big Picture

Move the indivisible existing mobile Cases constructor/registration into
direct Rescue wiring. Claim is the acceptance gate, not a new authorization
design or an independent service.

## Non-Goals / Out of Scope

No Staff reroute, new API, generic facade, SQL/schema or transaction change,
database split, deployment, provider or signed pilot.

## Progress

- [x] 2026-12-16: Verify exact #143 compiled API, claim and adjacent controls.
- [x] 2026-12-16: Move the existing mobile registration to Rescue unchanged.
- [x] 2026-12-16: Verify exact actual API candidate, native and focused race.

## Surprises & Discoveries

Claim shares the existing Cases registration group. Moving one endpoint
alone would require splitting the transport constructor without a behavior
benefit.

## Decision Log

- 2026-12-16: Keep the original group, order, pool and existing configuration
  type. Inject Identity and Geo contracts without importing those owners'
  concrete roots into Rescue.

## Outcomes & Retrospective

The old config and transaction-bound Identity/Geo binders now reach the
original Cases constructor through direct Rescue wiring. Existing Staff
assembly and route order are unchanged. Real exact baseline and candidate
both passed six suites, including one winner among 20, a blocked claim
waiting for committed eligibility, a late target outbox failure, physical
rollback including xmin on target and control, and one successful same-key
retry/replay. No policy, SQL or storage change.

## Context and Orientation

[Context bridge](../../backend-context-bridge.md), ADR 0014 and ExecPlan 119
record the existing direct Rescue wiring. Base #143 is
397942d3d90412640b57bac5e0a20fcac20186d5.

## Architecture

The existing Cases module still owns its use cases, adapters and SQL. App
composition delegates its one mobile constructor and route registration
at the same point, and retains every existing Staff binding.

## Plan of Work

Reprove current route and transaction behavior, move only the startup
assembly, and update the scoped executable import ledger.

## Concrete Steps

1. Witness eligibility, concurrent claim/grant behavior and atomic failure
   through two exact compiled local APIs.
2. Register the unaltered Cases module through existing Rescue wiring.
3. Check actual constructor, route binding, import delta and runtime parity.

## Validation and Acceptance

Actual PostgreSQL Assignment, Policy, Lifecycle, Blocks, Onboarding and
Messages scenarios; native/race, archived binary parity and exact committed
make pr-check.

## Risks and Mitigations

No duplicate routes or alternate claim path. Track the injected contracts
rather than allowing Rescue to import other contexts' concrete roots.

## Idempotence and Recovery

Original claim replay and receipt remain. Roll back the code change without
migrating data.

## Interfaces and Dependencies

Only an explicit driver assembly call; no new business API or shared store.

## Artifacts and Notes

Exact #143 and candidate real isolated PostGIS and Mailpit ran
Assignment, AssignmentPolicy, Lifecycle, Messages, BlockPair and
VolunteerOnboarding through compiled read-only Linux arm64 API/worker
mounts. Native Go 1.27.3/macOS arm64 passed 67 packages and focused race 8,
plus the alias-aware actual-constructor architecture race test. The checked
import ledger is 115 direct edges (+1 existing Geo contract at Rescue).
The original app/api.go is byte-identical after reconstructing only the
previous mobile registration block. See the updated context bridge for the
next testable Participants candidate and the explicitly unresolved shared
data boundaries. Exact archive parity and committed make pr-check are local
delivery gates; no signed, hosted, provider or live evidence is claimed.
