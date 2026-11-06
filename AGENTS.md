# Repository Agent Map

## Sources of truth

- [Specification](Animal_SOS_MVP_TZ.md): product, INV/FR/AC, stack and release constraints.
- [Standards](docs/standards/index.md): entry point before making changes.
- [Implementation plan](docs/implementation-plan.md): ASOS tasks and dependencies.
- [ExecPlan rules](.agent/PLANS.md): format and lifecycle.
- [Progress](docs/progress.md): current stage, next step and limitations.
- Executable artifacts and check results establish what actually works.
- [PR template](.github/pull_request_template.md) and [review rubric](.github/copilot-instructions.md).

User instructions take precedence over workflow templates. Memory helps locate
context but does not replace current verification.

## Project language

English is the primary project language. Use English for documentation, code
comments, API names and identifiers, commit messages, and pull request metadata.
Keep localized user-facing resources in their intended language. Reply to the
user in their language; use Russian by default if no language is specified.

## Workflow

Follow the repository-local ExecPlan workflow. Use the full SDD or Superpowers
process only when explicitly selected by the user. Apply individual debugging
and review skills as appropriate. Do not change global skills or settings.

For complex work, first establish the goal, scope, constraints and verification.
Use one branch and one PR per ExecPlan. Finish the current plan before starting
the next one. Small mechanical fixes do not require a separate full plan.

Carry agreed work through verification. Clarify only decisions that change scope,
the product contract or data. Preserve unrelated changes. Do not declare work
complete while a mandatory check remains open.

## Architecture boundaries

The target stack is KMP/Compose + Go/Gin + PostgreSQL/PostGIS. Mobile, backend,
admin and infrastructure are parts of one repository. Mobile has a minimal
shared screen and platform hosts; backend and integrations are not implemented
yet. Keep Room and Ktor outside the domain and platform SDKs in adapters.
The server determines roles, eligibility, assignments and transitions.

External SDK boundaries: AnimalMap, LocationProvider, SecureSessionStore,
PushRegistration, PhotoPicker/Camera, ExternalNavigation, SupportBilling.
State, event and outbox changes in the API or worker use one database transaction.

## Key invariants

- SOS and coordination are free. Payment does not change permissions or priority.
- Each case has one primary responder. A transaction and a database constraint enforce claims.
- Public and private DTOs are separate. Public spatial search uses the public point.
- Photos and protected exact data stay private.
- Photos, GPS and geocoding are optional. A valid confirmed point is required.
- Do not promise dispatch or rescue. Completion records a concrete outcome.
- Do not invent real accounts, contacts, keys or confirmations.
- Dev adapters, builds, device proof, sandbox and store acceptance are separate results.

## Git and review

Do not use `codex` in branch names, commit messages or PR metadata. After the
initial GitHub README, all changes go through a branch and PR. Direct pushes to
main and history rewrites are prohibited in the normal workflow. The owner
authorized a one-time English history cleanup on 2026-11-06; see
[ExecPlan 005](docs/plans/active/005-english-project-history.md) for its scope.
When using exec-plan-to-merge, follow its current review gates, including required
delayed checks. Do not run additional review systems outside the selected workflow.

## Verification and security

Read the routed standards before editing and run behavior checks afterward.
Repeat a passing check on unchanged code only for a new reason. Missing runners,
keys or devices do not count as a pass.
Do not commit or log secrets, raw media, exact coordinates, chat, OTPs or signed URLs.

Production deployment, publication, paid resources, real payments and notifications
require separate authorization. The owner authorized creation of this private
GitHub repository and pushes of technical documentation on 2026-11-06.
