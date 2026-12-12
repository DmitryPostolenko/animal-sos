# ASOS-060 — Backend development tooling

Status: Completed

## Purpose / Big Picture

Make local backend checks reproducible from Make and optional Git hooks. Provide lint, typed mock generation, SQL validation and conventional commit checks with pinned tools.

## Non-Goals / Out of Scope

Preserve product behavior, access policy, wire contracts, database schema and
mobile clients. No hosted jobs, external keys or delivery to real providers.

## Progress

- [x] 2026-12-12 — Check the starting revision, constraints and verification scope.
- [x] 2026-12-12 — Exercise the toolchain on current code and deliberate regressions.
- [x] 2026-12-12 — Validate the result and record evidence.

## Surprises & Discoveries

Only depguard was enabled in golangci-lint. The backend has no protobuf definitions. The repository uses sqlc with PostgreSQL and a separate OpenAPI contract.

SQLFluff reported parser failures on PostgreSQL locking syntax in the named queries. Use it for migrations and the sqlc parser for the queries. A negative probe showed that sqlc did not reject SELECT * using the proposed projection check. Replaced the ineffective rule with a tested query-level check for DELETE without WHERE. It is a lexical check. It cannot prove row scope or analyze multiple statements separately.

## Decision Log

2026-12-12 — Use Docker tools with fixed versions, local hooks and a dependency-free generated test double. Avoid a new runtime framework or changes to hosted workflows.

## Outcomes & Retrospective

Twelve Go linters including staticcheck correctness rules found no remaining issues under the selected configuration. Removed two unused Go helpers. Backend tests, generation and comparison, SQL lint, sqlc regeneration, ShellCheck, message validation and the disposable hook suite passed. The hook suite checked both directions of partial staging, a stale generated mock, an invalid migration and a DELETE query with no WHERE clause. The actual clone retained its previous Git settings.

The additional MIT-licensed development tools are Moq 0.8.1, SQLFluff 3.4.2 and commitlint 20.1.0. They run in Docker and add no runtime module dependencies. Moq generates a plain Go test double for the delivery port. The alternative of a mock framework would add a Go testing dependency here. The first build downloads tools. Tool runs use local snapshots without network access. No pre-commit daemon or host language runtime is required.

## Context and Orientation

Depends on ASOS-059. See [architecture](../../standards/architecture.md)
and [testing](../../standards/testing.md). Update the Makefile, local developer checks, backend lint and test tooling, Git hooks, compatibility and standards.

## Architecture

Tools execute in separate containers. Hook checks use the staged snapshot. No install step may change global Git or host settings.

## Plan of Work

Probe the existing linter and sample SQL. Pin and exercise development tools. Check generated files for drift, validate commit subjects, wire Make targets and test staged input.

## Concrete Steps

From the repository root, use Docker for backend tools and run
`make backend-lint test-backend sql-lint mocks-check`, checks for valid and invalid commits, staged snapshots and `make secret-check`.

## Validation and Acceptance

Existing code passes. Malformed SQL, bad commit messages, stale mocks and invalid staged Go changes fail. Hook installation is opt-in.

## Risks and Mitigations

Preserve unstaged work. Avoid host tool dependencies and credentials. Leave manual-only workflows unchanged. Document any SQL dialect limitations.

## Idempotence and Recovery

Repeat checks in disposable containers. Revert this change as a unit. No data conversion is required.

## Interfaces and Dependencies

Additional developer-only tools run in Docker. Select a Go mock generator that emits plain test code, a PostgreSQL-aware linter and commit validation. Prefer isolated, pinned tools over more application dependencies. Check licenses and verify output. No client size or data impact.

## Artifacts and Notes

Use synthetic data only. Keep generated evidence and local credentials out of version control.
