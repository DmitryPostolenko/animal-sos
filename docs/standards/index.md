# Animal SOS standards

Read this file before making changes, then read only the documents relevant to
the task. The Animal SOS target
architecture includes its own backend, network permissions, Room and voluntary
support without paid rescue features.

## Routing

| Change | Read |
|---|---|
| Any | This file and AGENTS.md if not already in context |
| Product, scope, acceptance | docs/specification.md, docs/implementation-plan.md |
| Workflow, Git, skills | agent-workflow.md, .agent/PLANS.md |
| Architecture, placement, API/database | architecture.md |
| KMP, Go, dependencies, native SDKs | stack.md |
| Auth, privacy, media, payments, deletion | security.md |
| Checks, evidence, CI | testing.md |

## Current and target structure

mobile/ contains KMP UI, Android/iOS hosts, the MapLibre adapter and location
selection domain plus a Room-backed local draft. backend/, admin/ and infra/
contain the Docker development stack. [OpenAPI](../../contracts/openapi.yaml)
defines the product wire contract.
ADR-0001 describes the
separate Android host.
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
- Use English for project documentation, code comments, commit messages and PR
  metadata. Keep localized user-facing resources in their intended language and
  reply to the user in their language.

## Definition of Done

Complete the stated scope, run appropriate checks and document concrete
limitations. Unknown results and checks not run do not count as passes.
