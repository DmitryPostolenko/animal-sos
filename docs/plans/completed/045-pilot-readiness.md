# ASOS-048 — Pilot readiness review fixes

Status: Completed on 2026-12-12.

## Purpose / Big Picture

Close the ten engineering findings from the 12 December review of 4932b7a.
Keep an active case accurate when the animal moves and make recovery possible
for its reporter, responders and operator. Keep staging acceptance separate.

## Non-Goals / Out of Scope

No production changes, provider accounts, live mail, store identity, signing,
policy approval, legal decisions or physical-device claims. The Android field
trial and the two-platform M0 decision have separate release gates.

## Progress

- [x] 2026-12-12. Reviewed the baseline, release constraints and local edits.
- [x] Reporter edit and assignment-specific consent on Android 9 and 16 (1, 10).
- [x] Field map, coincident markers and shared filters (2, 4).
- [x] Photo recovery and capacity (3).
- [x] Operator candidate selection and focused staff tests (5, 10).
- [x] Local timestamps and elapsed age (6).
- [x] Retention catch-up, workload tuning and group login checks (7–9).
- [x] Verify both workload profiles on the final Compose configuration.
- [x] Refresh documentation and run local regression checks.

## Surprises & Discoveries

All four policy editions have the same 13 unconfirmed fields. Keep the
placeholders in the drafts so they cannot pass the release export check.
A pool cap outperformed forced generic plans on the two-CPU stress fixture.
The claim test missed its lock observation deadline during a simultaneous
emulator run. The same test passed with the emulator off and its timeout unchanged.

## Decision Log

- 2026-12-12. Use one scoped review plan with independently tested changes.
  Use existing contracts where possible. Keep production limits and credentials
  separate from synthetic tests. Keep checks local.
- 2026-12-12. Keep the provider style explicit for field builds. Limit the
  intercepted style to the isolated origin. Use the existing photo quota
  response so hidden attachments stay private. Cap only API connections
  and preserve stricter DSN limits. Keep the worker pool independent.
- 2026-12-12. A repeat Android sign-in stalled after a cooldown. Age out idle
  API connections before the server deadline and keep automatic replay off.
  Validate the effective reporting flag since the synthetic seed starts disabled.

## Outcomes & Retrospective

All ten findings have engineering changes and local evidence. Android 9 and
16 covered correction before and after assignment, consent, revocation,
maps, media and time presentation. The 20-way
claim and both 50-client workload profiles passed. External acceptance still
requires the release checklist, including the actual host, field style,
signed devices and policy approvals.

## Context and Orientation

Depends on ASOS-012 through ASOS-028, ASOS-032/033 and ASOS-038 through
ASOS-047. See specification US-03, sections 3, 7–10 and 16, AC-06 to AC-10,
AC-18 to AC-22, AC-26 to AC-28, AC-33 to AC-36. Read the M0 acceptance
matrix before extending existing evidence.

## Architecture

Shared mobile presentation owns transient state. Ktor and MapLibre adapters
perform transport and rendering. The Go API owns eligibility and scope.
PostGIS projects only public points. The worker owns expiry and outbox work.

## Plan of Work

1. Expose the existing reporter PATCH on open, accepted and in-progress cases.
   Exercise stale versions, duplicate submission and assignment changes.
2. Configure a field style and require an explicit deployment choice. Test
   coincident public hits, shared filters, local time and failed media.
3. Offer eligible candidates from scoped staff case details. Preserve
   transactional revalidation and empty states. Separate staff fixtures.
4. Bound retention catch-up, profile stress and exercise shared sign-in
   limits. Reconcile onboarding, checks and the acceptance index.

## Concrete Steps

Run the mobile Gradle targets through `scripts/with-mobile-env.sh` and install
the matching app and test APKs on an isolated emulator. Use the Compose tools
from `infra/compose.dev.yaml` and `scripts/ci-integration.sh`. Run both profiles
in `scripts/pilot-load.sh`. Check `git diff --check`, links and resource parity.
See the evidence report for selectors and fixture setup.

## Validation and Acceptance

Verify the same case before and after claim, privacy after release, idempotent
retry and loss of eligibility. Check guest map fallback and independent filters,
localized time, terminal media failure, no candidates and stale selection.
Test retention against closed and reopened cases, aggregate code sends and
measure write latency separately for the pilot and stress profiles.

## Risks and Mitigations

Protect private coordinates and contacts. Never infer eligibility on a client.
Bound background work, retain safe defaults and keep credentials out of logs.

## Idempotence and Recovery

Reuse a command key only for the same version and payload. Revoke grants on
assignment changes. Case, event and outbox mutations stay transactional.
Repeat isolated checks with disposable data and preserve existing projects.

## Interfaces and Dependencies

Existing PATCH /cases/{id}, public list, assignment and media routes under
/api/v1. Update contracts/openapi.yaml before adding any staff route. Use
synthetic fixtures and application configuration without live service keys.

## Artifacts and Notes

Base 4932b7a. See the [local evidence](../../test-evidence/asos-048-pilot-readiness.md)
for commands, measurements and release limits.
