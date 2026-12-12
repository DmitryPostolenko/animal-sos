# ASOS-053 — Case assignment boundaries

12 December 2026. Base 7e6dd6a, isolated working tree with the changes for this
task. Linux arm64 containers on macOS, Docker Engine 29.9.3, Go 1.27.3,
PostgreSQL 18 with PostGIS 3.6, Mailpit and synthetic accounts. Disposable
Compose projects used separate subnets and random host ports. Push and worker
delivery were disabled.

## API behavior

Before moving code, the original assignment, policy and lifecycle suites passed.
The additional replacement failure test then passed against the original paths
in both the lifecycle and volunteer onboarding fixtures. A missing actor argument
in the second fixture was corrected before that run.

After the change, the default `case-publication-test` selection passed all ten
top-level tests. Reproduce using the reports-enabled section of
[scripts/ci-integration.sh](../../scripts/ci-integration.sh) in an isolated project.
Four more top-level tests passed using the notification, operator response,
report moderation and moderation action selectors in that script.
The checks exercise both the mobile HTTP API and staff session, scope, MFA and
audit through the API. No device or browser UI was exercised.

- Twenty eligible responders competed for one case. One received the private
  grant and the other nineteen received the safe conflict.
- The [replacement fixture](../../backend/internal/integration/case_lifecycle_test.go)
  failed the assigned event's outbox insert after ending the old grant. The
  response was 503 and the old assignment, version, event count, job count
  and access remained intact. The new candidate saw only public fields.
- After removing the failure trigger, retrying the same key succeeded. The
  case advanced once with two operator-attributed events and two notices.
  The dispatch generation stayed unchanged. The new volunteer gained private
  access and the previous one lost it.
- Role changes, blocks, stale views, idempotent replay and late specialist
  assignment passed with the existing access rules.

## Local checks

| Check | Result |
|---|---|
| `make backend-lint` | gofmt, vet, module verification, golangci-lint configuration and depguard passed |
| `make test-backend` and `make test-backend-race` | Passed, including pure rule and command tests. Database probes require the separate integration run |
| `make contract-check` | 119 operations, 69 fixtures and 46 inline examples passed |
| Disposable `sqlc generate` followed by `diff -ru` | Identical generated bindings |
| `make workflow-check` | Local workflow syntax check passed |

In a disposable lint container only, add a file importing `net/http` to the
domain, one importing `database/sql` in a nested domain package and one
importing pgx to the application. The ASOS-053 check ran against the original
case package. To reproduce after ASOS-062, run
`golangci-lint run ./internal/modules/cases/internal/...` in the lint container.
The original nested-only pattern missed the direct files. The final rules
rejected all three imports. The positive checks ran without the probe files.

The new gate covers the case domain and application. Legacy coordinators,
other modules and runtime authorization remain outside this static check.
No database migration, provider call, hosted CI or pilot sign-off was involved.
