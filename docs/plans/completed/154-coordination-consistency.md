# ExecPlan 154 — Coordinate staff review, history and response thresholds

Status: Completed

## Purpose / Big Picture
Resolve B1, B2 and B3. Keep human decisions visible without generating phantom delivery lag. Show authorized moderation history and use the configured timing rule for the queue.

## Non-Goals / Out of Scope
No automatic review decisions, new notification channels, changes to visibility, worker eligibility or broad historical rewrites. No live providers, release, deployment or hosted CI.

## Progress
- [x] 2026-12-29. Confirm the baseline and scope in docs/post-refactor-audit.md.
- [x] 2026-12-29. Implement the corrections and exercise failure paths.
- [x] 2026-12-29. Validate the integrated change and reconcile the backlog.

## Surprises & Discoveries
A completed handoff and a pending human decision legitimately coexist. One queued reopening remained visible when the worker reported zero lag. Matching only by job kind would also touch ambiguous jobs. Legacy events do not identify their reviews directly.

## Decision Log
- 2026-12-29. Keep staff review work in its existing transaction and separate it from deliverable work. Map historical event types at the staff projection. Pass the same validated thresholds from the composition root to the staff queue and worker.

- 2026-12-29. Use the same terminal status as the other synchronous staff handoffs. Migration 0026 requires matching actor, case, type, timestamp and deduplication key, canonical job metadata and a single intact event and review. Preserve both queued and resolved records. Investigate uncertain rows separately.
- 2026-12-29. Preserve event IDs and order on GET /admin/cases/{id}/events. Normalize case_moderated only in that scoped projection. GET /admin/cases?stale=true covers unclosed cases, including unassigned work. The separate sweep keeps its assignment and eligibility conditions. Existing scheduled response jobs keep their due dates.

## Outcomes & Retrospective
B1, B2 and B3 corrected. Request creation, event, receipt and completed handoff share the transaction. A late write failure rolls everything back. Original-key replay after resolution returns the request without reopening it. Current staff scope protects every page of the history. No stored events, participant views or moderator decisions were rewritten. Follow the [rollout notes](../../runbooks/deployment.md) before upgrading an existing deployment. No deployment was performed.

## Context and Orientation
Cases owns the lifecycle, visibility log and staff queue projections. Delivery consumes a limited list of outbound jobs. Runtime settings provide urgent and standard response thresholds.

## Architecture
Keep staff review work in its existing transaction and separate it from deliverable work. Map historical event types at the staff projection. Pass the same validated thresholds from the composition root to the staff queue and worker.

## Plan of Work
1. Verify cancel and reopen states and reconcile only evidenced review artifacts.
2. Normalize both spellings in authorized history without altering events or exposing staff data.
3. Exercise the configured timing predicates at their boundaries and document eligibility differences.

## Concrete Steps
Use the existing test fixtures and reproduce the affected states, implement the smallest changes that preserve unrelated behavior and verify the outcomes below. Run make pr-check on the committed tree.

## Validation and Acceptance
Use synthetic Docker/PostGIS tests for queued and processed reviews, lag and failed jobs, real moderation commands and historical pagination, private views, default and custom thresholds. Check generated files, static checks, Go race, the full integration suite and current PR validation.

## Risks and Mitigations
Preserve ambiguous legacy work for inspection. Keep cursors stable. Test timing without introducing a production clock override.

## Idempotence and Recovery
Run versioned migrations through the existing digest ledger. Repeat critical operations, keep the review queue and original events and verify unrelated jobs remain unchanged. Fix forward without rewriting applied migrations.

## Interfaces and Dependencies
Go composition and config, Cases, Staff, local API and worker Compose settings, existing OpenAPI enums and SQL projections.

## Artifacts and Notes
Use synthetic data only. Retain private logs outside the checkout and report results separately from field evidence.

Local Docker verification with synthetic accounts and no service credentials. The lifecycle tests ran the actual migration on a resolved cancellation and queued reopening, repeated it, verified original row identities and exercised 16 exclusions. The moderation flow returned the four staff entries (one legacy, three current) across three pages alongside three other events and preserved all three audit records. A cursor failed after scope changed.

With delivery enabled after the lifecycle and failure fixtures, two cancellations and two reopenings had completed handoffs. Worker aggregates were zero seconds of lag, zero retries and two failed chat jobs. The failure cases exhausted retries and a final lease. A live urgent dispatch at 19 minutes had a 1,140 second interval.

The 18 boundary comparisons pin the clock expression in both real PostgreSQL reads to transaction time inside the test only. The production paths still use statement time. The unmodified API and worker ran together with 19 and 71 minute thresholds. The urgent and standard job deadlines and unassigned staff filter agreed. The API also passed with defaults. The synthetic failure overlay pins both processes to defaults. Compose configuration rendering verified the development and deployment manifests without starting a deployment.

`make test-integration` passed all four groups, 49 top-level checks and 388 including subtests, with no skips and 11 local OpenAPI responses. SQLFluff, sqlc vet, generation and `scripts/test-integration-runner.sh` passed. A Docker race run covering config, application assembly, architecture, Cases and Notifications passed in 19 packages with tests. ShellCheck and the secret scan passed.
