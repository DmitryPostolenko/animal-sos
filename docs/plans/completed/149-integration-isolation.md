# ExecPlan 149 — Repeatable integration fixtures

Status: Completed

## Purpose / Big Picture
Make one local invocation cover every integration phase despite shared sign-in limits and exhausted automatic Docker address pools. Record the post-refactor findings and their execution order.

## Non-Goals / Out of Scope
No product flow changes, wider quotas, hosted jobs, credentials, device builds or deployment. Product fixes have independent acceptance criteria.

## Progress
- [x] 2026-12-29. Confirm V1 on the audited baseline cbf0643.
- [x] 2026-12-29. Isolate the four groups and verify all 49 top-level tests in one invocation.
- [x] 2026-12-29. Restore the locked dependency check for the two baseline advisories.
- [x] 2026-12-29. Cross-check the inventory and failure cleanup. Keep the final committed-tree verification in the PR evidence.

## Surprises & Discoveries
The combined run returned 429 during eight operator subtests. The same scenarios passed on a new stack at unchanged limits. The host could not allocate another default subnet. The current advisory database also rejected the baseline Vite 8.3.6 and golang.org/x/net v0.62.0 locks.

## Decision Log
- 2026-12-29. Use a fresh database and authentication state for operator tests. Reuse an optional explicit subnet only after each disposable stack has been removed. Keep the shared-sign-in check intact.
- 2026-12-29. Restore the required local dependency gate with the smallest fixed versions and any required transitive updates. Keep the existing severity policy.

## Outcomes & Retrospective
A single local run passed the same 49 top-level tests as the two baseline runs, with 327 passing results including subtests, no skips and 11 live OpenAPI responses. The initial sign-in check stayed at the standard allowance. Four bridges were released and no container, volume or generated image tag remained. The previous failure affected fixture setup. This result makes no claim about capacity for real sign-ins.

The first run started before the advisory fixes. Require a second full run with both updated locks, plus the exact committed-tree PR check before publishing the branch. Keep results tied to the checked revision in the PR.

## Context and Orientation
Follow ASOS-070 local verification and the audit V1 findings. scripts/ci-integration.sh drives infra/compose.dev.yaml. The operator phase needs a populated schema and fresh mail and sign-in state.

## Architecture
Keep the existing Compose services, command order and environment flags. Scope any cache and profile to the temporary project. Preserve application, API, schema, privileges, claims and transactions.

## Plan of Work
Separate case, operator, media and deletion fixtures. Provide an opt-in subnet for constrained hosts and maintain teardown on error. Document the operator workflow, inventory and the queue for the remaining audit findings.

## Concrete Steps
Inspect the existing runner. Exercise its shell control flow and Compose configuration. Run make test-integration on local Docker, then make pr-check on the committed tree.

## Validation and Acceptance
Require the 11 live schema responses, all 49 existing top-level checks including operator, media, cleanup and restore, and no skipped suites. Preserve the initial allowance exercise. Fail fast on test errors.

## Risks and Mitigations
Use isolated names, disposable volumes, local test data, ephemeral ports and disabled delivery to outside providers. Check failure paths and distinct fixture boundaries.

## Idempotence and Recovery
Each invocation starts fresh. Remove only resources created for that invocation. Revert the runner and overlays together if necessary. Keep patched dependencies when reverting a fixture change.

## Interfaces and Dependencies
Docker Compose, repository Make targets and pre-existing synthetic fixtures. No external service credentials.

The admin build updates Vite 8.3.6 to 8.3.7 and the required Rolldown range, including optional platform bindings. The server updates golang.org/x/net v0.62.0 to v0.64.0 and the linked x/crypto, x/sys, x/text and x/sync minimums. Both changes use the existing toolchains and address the blocked dependency scan without exclusions. No new product SDK, service, personal data flow or mobile dependency. The extra optional npm entries are build dependencies. The release container serves the static output.

## Artifacts and Notes
On macOS 26.7.3 arm64, Docker Engine 29.9.3 and Compose 5.7.1, the isolated branch was based on cbf0643. The working tree contained only this plan and related files.

- Run `ANIMAL_SOS_TEST_SUBNET=<free-private-CIDR> make test-integration` after substituting an unused subnet. The core sign-in checks precede the high-volume synthetic suites. Compare names and skip counts, then inspect project cleanup.
- `bash scripts/test-integration-runner.sh` passed five paths covering both subnet modes, a failed operator test, a missing contract marker and a failed teardown. The diagnostic query returned a numeric peak on a live synthetic database.
- `make shell-check`, `make dependency-check` and `make secret-check` passed after updating locks. The earlier dependency failure was one critical Vite and one high x/net finding.
- No hosted checks, provider tests, pilot, deployment or device tests were requested for this tooling change.
