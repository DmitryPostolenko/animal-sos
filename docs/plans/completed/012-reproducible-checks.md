# ASOS-011 — Reproducible checks and CI

Status: Completed. Date: 2026-11-24.

## Purpose / Big Picture

Make every PR run reproducible checks for the currently implemented backend,
contract, admin and mobile foundation. Developers use the same commands locally.
Dependencies: ASOS-002, ASOS-008; validate the identity and staff flows from
ASOS-009/010 without provider keys.

## Non-Goals / Out of Scope

No product endpoints, account provisioning, deployments, release signing, paid
runners, provider configuration or device/store acceptance. No toolchain upgrade. Update vulnerable libraries only as required by the scan.

## Progress

- [x] 2026-11-24: Rechecked repository instructions, current main and ASOS-011 scope.
- [x] 2026-11-24: Add Docker checks for Go formatting/vet/tests, migrations and sqlc drift.
- [x] 2026-11-24: Add meaningful admin tests and executable lint/format checks.
- [x] 2026-11-24: Verify shared mobile tests, Android build and mobile checks.
- [x] 2026-11-24: Add dependency/secret checks and a least-privilege PR workflow.
- [x] 2026-11-24: Local checks pass; all five hosted jobs pass, including the arm64 iOS runner.
- [x] 2026-11-24: Prepare the validated PR #14; review and final merge remain delivery gates recorded in the PR.

## Surprises & Discoveries

There were no existing Actions workflows at task entry. The mobile target
uses JDK 25, Android compile SDK 37.0 and arm64-only iOS simulator binaries.

The first hosted Android job failed before building: setup-android defaults to
the removed SDK tools package. Configure only platform-tools, then install the
pinned platform/build-tools explicitly. Other checks remain mandatory.

## Decision Log

- 2026-11-24: Preserve pinned application toolchains and keep Go, Node, PostGIS,
  migration and scanning tools in Docker. Host checks are limited to native mobile
  tools and repository orchestration.
- 2026-11-24: Trivy found four HIGH advisories in x/crypto and x/net. Update
  x/net to 0.62.0 and its required compatible x/crypto 0.58.0, x/sync 0.24.0,
  x/sys 0.49.0 and x/text 0.43.0, retaining Go 1.27.3. Revalidate the backend.
- 2026-11-24: Pin Gitleaks 8.30.1 (MIT), Trivy 0.76.2 (Apache-2.0), actionlint
  1.7.12 (MIT), Biome 2.6.8 (MIT/Apache-2.0), Vitest 5.1.1 and happy-dom 21.0.4
  (MIT). They run in development/test tooling, do not enter the mobile or served
  admin bundle, and need no provider credentials. The alternative to happy-dom
  would be a heavier browser image; server integration retains real HTTP proof.
- 2026-11-24: Use the standard hosted xcode-27 arm64 runner with Xcode 27.2,
  matching local verification. Explicitly register its documented label with
  actionlint because the bundled label list has not yet caught up.
- 2026-11-24: Enforce Go/admin formatting and Android lint without a broad Kotlin
  style rewrite. Keep one precise existing NotificationPermission baseline for
  the unconfigured Firebase spike. Other warnings remain visible and new lint
  errors block the check. Lock the real Android debug/release runtime graphs.

## Outcomes & Retrospective

Local checks, native builds and negative controls pass. Hosted run 45339781219
passes all five jobs on aa65f6a, including Android and iOS. The first hosted
Android failure was fixed at the SDK package selection; no check was disabled.
See docs/test-evidence/asos-011-ci.md. Review and merge status are recorded in
https://github.com/DmitryPostolenko/animal-sos/pull/14.

## Context and Orientation

At task entry, the root Makefile used infra/compose.dev.yaml. Backend unit tests skip the
opt-in real-database identity scenarios unless their flags are set. The migration
entry point explicitly tracks versions 1–3. sqlc bindings are committed. Admin
had a typecheck/build command but no test runner. Mobile has common tests and
native hosts; prior device evidence does not substitute for CI results.

## Architecture

Add reusable check targets and tooling services around existing application
boundaries. Integration probes use a dedicated disposable Compose project with
PostGIS/Mailpit and runtime images. CI has read-only repository permissions,
pinned actions and bounded jobs. It must fail on failed checks, including scanner
execution errors. No workflow receives provider keys.

## Plan of Work

1. Define local Docker lint, migration/replay, integration and generated-code checks.
2. Add admin tests and verify mobile test/build commands with pinned toolchains.
3. Add pinned dependency and secret scanners with explicit coverage and limits.
4. Compose PR jobs from those commands; use macOS only when the required toolchain
   is available, reporting unavailable iOS execution separately from a pass.
5. Validate, record evidence and finish the repository review/merge process.

## Concrete Steps

Existing commands: make test-backend, make contract-check, make admin-check,
make sqlc-generate, make test-mobile-auth and make test-staff-auth. Define new
check entry points before documenting them as executed. Use the existing
scripts/with-mobile-env.sh wrapper for native mobile commands. Inspect the
Actions run after push and fix task-related failures before merge.

## Validation and Acceptance

Run formatting/static checks, Go tests, real PostGIS identity/staff integration,
fresh migrations and replay, sqlc regeneration drift, OpenAPI fixtures, admin
checks/tests, dependency and secret scans, common tests and Android build.
Exercise representative negative controls to prove critical check gates detect
errors. Validate workflow syntax and obtain an actual GitHub Actions run. Record
native iOS build/test evidence separately from runner availability and physical
device or store gates. Preserve private data and redact secret-scanner reports.

## Risks and Mitigations

Network/advisory services can fail: report failure rather than suppress it.
Disposable integration databases must never target a developer's normal project.
Hosted runners may lack exact mobile toolchains: preserve version pins and state
that limit explicitly. Use job timeouts and stop test containers on failure.

## Idempotence and Recovery

Checks may be rerun. Only a named, disposable CI Compose project may have its
volumes removed. Never delete the default development volume. sqlc drift should
fail without overwriting a developer's query bindings. Revert the PR to remove
the workflow and added checks; no application schema change is required.

## Interfaces and Dependencies

No API/DTO, migration or authorization changes. New development-only tools must
be pinned with purpose and verification recorded here. The workflow requires
GitHub Actions and the existing Docker and mobile build toolchains.

## Artifacts and Notes

Implemented: .github/workflows/ci.yml, scripts/ci-*.sh, Makefile/Compose check
targets, admin test/lint configuration, strict Android runtime locks and
docs/test-evidence/asos-011-ci.md.
