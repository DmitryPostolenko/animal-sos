# ASOS-073 — Typed staff case reads and executable API contracts

Status: Completed

## Purpose / Big Picture

After ASOS-072, make changes to case detail and event history visible to the owning backend module, the staff application and contract checks. Verify representative real responses under the access rules in specification sections 3–5, 8 and 9, especially INV-09, INV-10, AC-05 and AC-21.

## Non-Goals / Out of Scope

No change to access, transactions, assignment policy, database schema or UI flows. Evaluate Kotlin DTO generation without changing the mobile transport. No production credentials, delivery, deployment or hosted workflows.

## Progress

- [x] 2026-12-13 — Inspected main at 54dfa14, current SQL projections, OpenAPI, tests and staff UI.
- [x] 2026-12-13 — Replaced opaque reads with typed case projections and bound generated staff UI types.
- [x] 2026-12-13 — Validated ten responses from the local API, then proved rejection of a missing field and stale TypeScript using separate copies.
- [x] 2026-12-13 — Completed the local PR suite, race and dependency checks and the full integration sequence.

## Surprises & Discoveries

The case module passes raw JSON through staff reads and actions. The UI separately declares part of the shape. Static examples cannot exercise SQL nullability, current access or idempotent replay.

The completed case schema required a note even when deletion masked it. The conditional now permits only null for a masked reporter and still requires a nonempty note for an identified reporter. The first generation attempt failed with EROFS because a read-only mount overrode a writable one. Separate command-specific mounts fixed regeneration while keeping checks read-only.

## Decision Log

2026-12-13 — Keep domain types independent. Own staff projections in cases/contract, use generated types only for HTTP data and feed synthetic responses to the existing JSON Schema tooling in Docker.

2026-12-13 — Use openapi-typescript 7.13.0 (MIT), its TypeScript peer 5.9.3 (Apache-2.0) and yaml 2.9.1 (ISC) in a locked Docker build tool. This replaces parallel handwritten types. The tool processes local schemas offline after installation and adds no runtime dependency or network request to the browser, Go or mobile clients. The generated source is about 13 KiB. [ADR 0009](../../adr/0009-staff-case-contracts.md) records the Kotlin assessment and the conditions for a future trial.

## Outcomes & Retrospective

Staff detail, history and action results now cross the module boundary as typed records. The generated UI types and the running API both matched the contract. The local checks detected stale output and an invalid response. Kotlin transport generation remains a separate decision. No mobile runtime, provider, signed build or store check was part of this work.

## Context and Orientation

Start with backend/internal/modules/cases/contract/staff_case_reader.go, staff/internal/application under the same modules directory, backend/internal/integration, contracts/openapi.yaml, contracts/check.py and admin/src/cases.

## Architecture

Preserve scope checks, audited reads and the existing transaction. Share typed staff models across the module boundary. Check the response selected by route, method, status and media type. Keep live samples out of logs and persistent fixtures.

## Plan of Work

Type detail and history, including nulls and nested values. Generate and consume staff wire types and add a drift check. Exercise public, participant, staff, replay and error responses against OpenAPI. Evaluate the Kotlin boundary independently.

## Concrete Steps

Run make backend-lint test-backend contract-check admin-check, the integration suite and the local PR suite in isolated Docker projects. Exercise negative contract and generation checks. Verify links, secrets and whitespace before review.

## Validation and Acceptance

Require fresh and replayed case views, public and private isolation, staff detail and history, denied or invalid access and at least one negative drift test. Type-check the actual UI. Preserve assignment, version, cursor and reason checks. No accidental disclosure in failures.

Use the same reporter and idempotency key for two POST /cases calls. Require one stored case and identical 201 bodies. An unauthenticated write with that key must return 401. Check both permitted variants of GET /cases/{id} in the scenario. Read GET /admin/cases/{id} and its /events route through an authenticated staff session. Claim as an eligible responder at version 1 and complete as the assignee at version 2. Confirm the closed assignment and outcome. After setting the deletion marker, expect 404 for the author and a redacted staff view. The marker models pending cleanup. It does not exercise the deletion request endpoint.

## Risks and Mitigations

JSON field presence, nullable IDs and empty collections are significant. Verify deletion masks, missing assignment and populated data. A case ID never grants access. Report validation failures by scenario and schema keyword without payloads.

## Idempotence and Recovery

Regeneration must be deterministic. A replay must not repeat an action or broaden its result. Revert clients, test tooling and read models together without a database migration.

## Interfaces and Dependencies

The HTTP contract remains authoritative for wire keys and enums. The Go module owns projections and the staff module owns authorization, audit and pagination.

## Artifacts and Notes

Local Docker checks on 2026-12-13, based on main at 54dfa14. Commit 9e0c510 contains the implementation. Documentation was prepared separately in the same branch. The integration runner used temporary Compose overrides for free subnets and per-project Go build caches because Docker had no unallocated default pools. The projects used local PostGIS, Mailpit and synthetic accounts. No external credentials or hosted workflows.

- `make admin-wire-generate` and `make contract-check` passed. The 119 operations, 69 fixtures, 46 inline examples and five validator tests passed. Regeneration matched the committed file. A stale copy failed with the expected difference.
- `TestCaseResponseContracts` accepted all ten responses. Repeating it with an extra required field in a separate schema copy failed at `staff_unassigned` with the keyword `required`. The failure output contained no response data.
- The full `scripts/ci-integration.sh` sequence passed with the local overrides described above. All 46 top-level tests passed, including publication, assignment, moderation, private media, deletion and the new HTTP contract test.
- `make pr-check` passed on 9e0c510 in an isolated revision snapshot, including migrations, architecture rules, lint, Go tests, operation coverage, sqlc regeneration, contract and admin checks. `make test-backend-race` passed in an isolated Compose project.
- `make dependency-check` scanned six dependency files, including the generator lock. No HIGH or CRITICAL findings.
- `make shell-check` passed. The admin tooling container passed Biome, TypeScript, Vite and all 29 tests.
