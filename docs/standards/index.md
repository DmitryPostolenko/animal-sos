# Animal SOS standards

Read this file before making changes, then read only the documents relevant to
the task. The Animal SOS target
architecture includes its own backend, network permissions, Room and voluntary
support without paid rescue features.

## Routing

| Change | Read |
|---|---|
| Any | This file and AGENTS.md if not already in context |
| Product, scope, acceptance | Animal_SOS_MVP_TZ.md, docs/implementation-plan.md |
| Workflow, Git, skills | agent-workflow.md, .agent/PLANS.md |
| Architecture, placement, API/database | architecture.md |
| KMP, Go, dependencies, native SDKs | stack.md |
| Auth, privacy, media, payments, deletion | security.md |
| Checks, evidence, CI | testing.md |

## Current and target structure

The specification, plans, standards and GitHub metadata exist. Source code has
yet to be created.

The specification identifies mobile/, backend/, admin/, contracts/ and infra/
as planned areas. P0 determines the exact Gradle topology.
docs/compatibility.md lists the versions that were actually checked.
docs/progress.md identifies the next step.

## Rules

- The server is authoritative for permissions, assignments and transitions.
- Implement public and private projections and public-point search before the public map.
- Write state, event and outbox in one transaction.
- Mobile UI receives immutable state and sends actions without calling SDKs or databases.
- commonMain uses only multiplatform-safe APIs.
- Keep migrations, OpenAPI and clients in sync.
- Each case has at most one active primary responder; payment does not affect rescue.
- Update standards and ADRs in the same PR as an architecture change.
- Select dependency versions, package IDs and production settings explicitly
  for the project.

## Definition of Done

Complete the stated scope, run appropriate checks and document concrete
limitations. Unknown results and checks not run do not count as passes.
