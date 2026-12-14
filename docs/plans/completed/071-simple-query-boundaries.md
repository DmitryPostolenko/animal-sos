# ASOS-074 — Keep simple reads simple

Status: Completed

## Purpose / Big Picture

Keep one modular monolith with enforced dependency and transaction boundaries.
A plain public, typed read needs no pass-through layers just to satisfy a folder
template. Protected reads and writes must keep their existing owners and checks.

## Non-Goals / Out of Scope

No change to HTTP routes, wire schemas, store data, write transactions, access
or available features. Do not change the staff reads, run an outside service,
use pilot data, or execute later ASOS plans in this PR.

## Progress

- [x] (2026-12-14) Verified ASOS-073 merge and started from remote main
  `7813f305a35bfbd2d9e5188b17b8f7ac75105c4c` in an isolated checkout.
- [x] (2026-12-14) Removed the single-use availability model from the public
  configuration route. Verified the current and failed region reads through HTTP.
- [x] (2026-12-14) Added ADR 0010 and positive/negative fixtures for the
  stateless leaf, its ports and transaction exclusions.
- [x] (2026-12-14) Passed focused tests, race checks, the local PR suite,
  secret scanning and the real local integration suite.

## Surprises & Discoveries

Removing the unused domain shape triggered the old module-wide reachability
check. The new guard instead recognizes one named leaf and continues to reject
unwired layers, including files with no imports. The initial Docker integration
run could not allocate a default subnet; a retry uses disposable private subnets
without modifying the repository scripts or existing networks.

## Decision Log

- Decision: Prefer the smallest route-compatible example and re-use the existing
  import, driver-result and transaction checks. Date: 2026-12-14.
  Rationale: Shorter call chains must not imply weaker authorization or more access.

## Outcomes & Retrospective

Local source snapshot `7dea3008f398f593b54be29daa246635c78a7041` passed
`make pr-check` and `make secret-check`. Go race reported 57 passing package
suites. The integration flow passed 46 top-level cases and ten actual
responses matched OpenAPI. Its only harness adjustment was to use three
disposable internal subnets after Docker ran out of default allocations.
No provider credentials, native devices, production services or hosted checks
were used. Code and behavior did not change between this snapshot and the
completion record.

## Context and Orientation

This follows ASOS-073. Go/Gin transport handles HTTP. The application owns a
business operation and its ordering requirements. A port is a narrow callable
operation defined by its consumer. A Unit of Work binds the database operations
that must commit together. Module-private implementations cannot cross into
another capability. Read ADR 0006 and the backend checks in the architecture
standard before changing boundaries.

## Architecture

Use direct wiring of typed read operations without a layer whose only purpose is
forwarding. Keep real availability decisions and multi-step policy inside their
owner. HTTP cannot depend on SQL, driver rows, the transaction runner, or private
implementation packages. State, events, and outbox still commit together. A
protected or audited read is not eligible for simple public-read wiring.

## Plan of Work

Compare a small existing read with the constraints. Keep its behavior and test
the real entry point. Add fixtures that accept the narrow read shape and continue
to reject forbidden imports and transaction-bound shortcuts. Record the decision
in the backend standard and an ADR. Update the backlog and progress notes.

## Concrete Steps

Read the selected module and architecture checks. Run focused Go tests, then
the repository's isolated server-side PR suite from its committed snapshot.

~~~bash
cd backend
GOPROXY=off go test -count=1 ./internal/architecture ./internal/platform/unitofwork \
  ./internal/modules/publicconfig/...
cd ..
git diff --check
make pr-check
make secret-check
make test-integration
~~~

## Validation and Acceptance

A legitimate simple read remains typed and responds like the original. A
transport dependency on the database or a private foreign layer still fails;
an application dependency on Gin or the database still fails. Existing module,
transaction, contract, and integration checks remain green. Keep all evidence
local to disposable test data.

## Risks and Mitigations

Do not create a new generally allowed dependency path just to remove a wrapper.
Retain the existing operation map and tests unless a specific entry must move
with its test. A read that enforces access, scope, audit or replay is not a
candidate.

## Idempotence and Recovery

No migration or persistent state changes. Rerun the fixture and local suite
using disposable inputs. Revert the isolated source change if necessary.

## Interfaces and Dependencies

No new dependency or external interface. Use the existing ports and contracts.

## Artifacts and Notes

One ExecPlan and one PR. Optional hosted checks and pilot acceptance are separate.
