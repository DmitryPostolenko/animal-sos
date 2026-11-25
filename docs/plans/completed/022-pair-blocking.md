# ASOS-021 — Block between case participants

Status: Completed. Depends on ASOS-020.

## Purpose / Big Picture

Let a participant end direct interaction with the other participant while
preserving the SOS and returning any active assignment shared by the pair
to dispatch. Staff receive an operator job for each affected case.

## Non-Goals / Out of Scope

Provider delivery, the media pipeline, and complaint processing remain in their
own milestones.

## Progress

- [x] 2026-11-25: Confirmed the directional block and retry contract.
- [x] 2026-11-25: Implemented block and unblock with serialized participation and safe replay.
- [x] 2026-11-25: Connected mobile participant actions and verified scope and recovery.
- [x] 2026-11-25: Verified authorization, rollback and concurrency locally.

## Surprises & Discoveries

A block may release multiple cases. Message sends already use the case lock.
Claims and staff assignments also need to serialize with blocks that have no
active case at the start of their transaction.
Account locks serialize account changes while allowing the foreign-key checks
needed to write a block when the other participant is waiting for the pair.

## Decision Log

- 2026-11-25: Lock the unordered user pair for grant creation and block mutations.
  Lock affected cases in ID order and recheck the active assignment under lock.

## Outcomes & Retrospective

Docker and both mobile checks passed. See the verification report for
race results, fixture adjustments and physical-device checks.

## Context and Orientation

Read specification §3, §8.5, §9.2 and AC-21/23, ADRs 0002 and 0003, and the
OpenAPI block operations. ASOS-018 and ASOS-020 own the assignment and message
grants used here.

## Architecture

Use the current account and a server-proven interaction to establish the block.
A transaction persists the directional edge, releases matching active
assignments, advances dispatch generation, records events and operator jobs, and
supersedes pending private message jobs. Return only case IDs and statuses
allowed under current access.

## Plan of Work

1. Add block generations, bounded request receipts, and pair locking.
2. Wire both API actions and make claim and staff assignment respect the pair.
3. Wire mobile confirmation and removal of an established block.
4. Cover replay, authorization, races and rollback in Docker.

## Concrete Steps

Add migration 0012 and SQLC bindings. Use the existing Docker Make targets and
the local Android/iOS checks.

## Validation and Acceptance

- `make test-integration` covers direction, recent history authorization, stale
  commands, multiple assignments, unauthorized targets, concurrent claim and
  send, delayed jobs, version/state and injected outbox failure.
- `make lint test-backend contract-check sqlc-check` validates the server build
  and contracts. Run `make mobile-check` and `make ios-check` for the mobile flow.
- `make secret-check dependency-check` and `git diff --check` check the source.

## Risks and Mitigations

A matching delete does not remove a later directional block. A matching create
replay does not restore a removed block. Existing private data is removed from
the affected mobile screen and the server checks current access on every read.

## Idempotence and Recovery

Scope the key by account and action, store a digest and its committed result
reference for the HTTP retry window, and authorize the projection again when
returning it. A failed transaction preserves the block and case state that
preceded the request. Roll back the application with migrated tables intact.

## Interfaces and Dependencies

`POST /blocks` and `DELETE /blocks/{user_id}`. Use the existing mobile sessions,
case projections, PostgreSQL and Mailpit. The milestone can run without external
keys.

## Artifacts and Notes

[Verification report](../../test-evidence/asos-021-pair-blocking.md).
