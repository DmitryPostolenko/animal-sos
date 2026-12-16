# ExecPlan 130: Give Responders direct layers and explicit PostgreSQL wiring

Status: Completed

## Purpose / Big Picture

Remove the redundant internal tree from Responders. Keep the existing
Participants profile composition, typed review ports, and behavior.

## Non-Goals / Out of Scope

No eligibility, authorization, query/schema, migration, transaction,
candidate selection, release or deployment changes. Do not migrate Staff
or the rest of Participants.

## Progress

- [x] 2026-12-16: Locate the binding, receipts, and staff transaction on main.
- [x] 2026-12-16: Move all layers and preserve both Participants bindings.
- [x] 2026-12-16: Verify historical fingerprints, persisted replay and route parity.

## Surprises & Discoveries

The byte order and JSON encoding of three mobile commands are part of
persisted HMAC request digests. The profile JSON also preserves exact null,
empty, and omitted fields.

## Decision Log

- 2026-12-16: Keep the old digest encoding in a dedicated pure, command-only
  codec. Separate it from the HTTP representation and preserve key domains,
  request normalization and execution order. Reuse typed application ports.

## Outcomes & Retrospective

Responders now has direct layers and a driver-free root. The existing
Participants assembly uses its PostgreSQL adapter, and Staff still passes
its own transaction. Six legacy module internals remain out of scope.

## Context and Orientation

Baseline 3915764 (PR #153), ADRs 0013 and 0014 and ExecPlan 121.
Participants binds one Responders instance for mobile registration and
Staff's caller-owned review transaction.

## Architecture

Domain, application, transport and adapters sit directly under responders.
Only PostgreSQL wiring binds the work, Staff, case revocation, area check,
notices and retention. The core accepts existing typed read and write work.

## Plan of Work

Observe old routes and capture request digest fixtures before moving the
layers. Move wire DTOs into transport and preserve canonical HMAC inputs.
Update import and composition checks without weakening Staff ownership.

## Concrete Steps

Run Responders, app and architecture tests. Compare legacy payload and HMAC
fixtures and replay against persisted synthetic requests. Run responder,
onboarding and assignment policy suites with isolated API, Staff web, and
PostGIS. Run make pr-check on the exact committed candidate.

## Validation and Acceptance

Unchanged routes, status and response shape. Preserve replay across
versions, current authorization and reject changed input. Scoped Staff
review and late audit rollback remain atomic. Verify full layer ownership
and reject concrete imports from siblings and app bypasses.

## Risks and Mitigations

Test the original persisted bytes, not just independently equal new
encoders. Keep locked records, ordering, receipt and audit intact.

## Idempotence and Recovery

Keep digest formats, key domains and version strings unchanged so either
layout can read existing receipts. No data migration is needed.

## Interfaces and Dependencies

Keep the existing application work types, review operation, account/area/
case/notice contracts and PostgreSQL pool and transaction binding.

## Artifacts and Notes

On macOS arm64 with Go 1.27.3, architecture, app, Responders and Participants
tests passed natively and under the race detector. The driver-free root's
332 dependencies include no database package. The 122 import edges include
one additional package-level edge from the pure fingerprint shape to the
Geo point contract already used by the command. Fault injection rejected
a nested internal, pgx in core, a transport import of the fingerprint
package, and a Staff import of the Responders adapter.

The eight [fingerprint fixtures](../../../backend/internal/modules/responders/application/command/testdata/v1-fingerprints.json)
were captured from the exact baseline with a synthetic HMAC key. They
cover all commands, including null vs empty arrays, Unicode escaping,
nested null, explicit false and omitted optional values. A separate local
stack ran both real API binaries on the same fresh PostGIS and keys.
For apply, patch and onboarding, each binary replayed receipts written by
the other and returned the same current profile. Changed inputs returned
IDEMPOTENCY_KEY_REUSED. Physical receipt and profile tuples stayed unchanged.

Both baseline and candidate passed TestRegionalCoverageIntegration,
TestResponderVerificationIntegration, TestVolunteerOnboardingIntegration
and TestCaseAssignmentPolicyIntegration (the same 47 tests/subtests, none
skipped). Public policy ran in read-only mode; the remaining suites ran
with reports enabled, as in CI. The cases covered scoped Staff audit
failure, replay authorization, onboarding and eligibility/assignment
handoff. SQL, staff/worker binding and all wire contracts were unchanged.
Synthetic local accounts and database only; committed checks and merge
review are separate gates.
