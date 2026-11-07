# ASOS-008 API contract and access rules

Status: Completed

## Purpose / Big Picture

Define the product API before adding handlers. Make the contract and examples
checkable in Docker so later changes can detect privacy and compatibility regressions.

## Non-Goals / Out of Scope

Product handlers, auth implementation, migrations and provider integrations
belong to later tasks. The dev health routes remain outside the product API.

## Progress

- [x] 2026-11-07 Read the specification and verified the ASOS-007 base.
- [x] 2026-11-07 Assembled OpenAPI and decisions for access, conflicts and refresh.
- [x] 2026-11-07 Validated the OpenAPI and fixtures in Docker.
- [x] 2026-11-07 Reviewed and corrected privacy and replay boundaries.

## Surprises & Discoveries

Appendix A of the implementation plan gives the proposed route inventory.
Specification §13.2, the staff requirements in §9 and §15, and the relevant
implementation tasks define the complete contract scope.

## Decision Log

- 2026-11-07 Use OpenAPI 3.1 and closed response schemas for the public, eligible
  responder, participant and staff projections.
- 2026-11-07 Publish one product contract with /api/v1 as the server prefix.
  Case mutations use a quoted positive integer in If-Match and the specified
  428/409 responses. Retries re-evaluate access before returning private data.
- 2026-11-07 Require scoped approval of responder area changes. Keep a moved
  case's new location private until a conflicting assignment is released.
  Bind messages and optional phone consent to the current assignment.

## Outcomes & Retrospective

Published a contract with 114 operations. Docker validation passed 61 fixtures
and 42 inline examples. Runtime authorization, database races, token rotation
and provider checks remain with the owning tasks.

## Context and Orientation

ASOS-008 depends on ASOS-007. Requirements are INV-08/10, §3, §12–13 and
AC-06/21/22/26/34/36. Use contracts/openapi.yaml, contracts/examples/,
ADR 0002 for access and ADR 0003 for retries and conflicts.

## Architecture

Public search uses public coordinates. DTOs separate public and private
projections. Current account, assignment, block and regional staff grants
authorize object operations. Mobile bearer and staff cookie/CSRF flows use
distinct credentials.

## Plan of Work

Document routes, request and response DTOs, visibility, status codes, limits
and cursor bindings. Define concurrency and replay ordering. Use synthetic
fixtures to exercise strict schemas and freeze high-risk cases.

## Concrete Steps

Build the contract tooling in Docker. Validate the OpenAPI document and
positive/negative fixtures through make contract-check. Review route coverage
against the specification and link the contract from the project standards.

## Validation and Acceptance

The complete contract resolves its references. Public schemas reject private
fields, including nested coordinates. Examples cover conditional writes,
claim conflicts, revoked access, refresh retry, staff MFA and CSRF. Document
which guarantees require future handler and database tests.

## Risks and Mitigations

Use a single schema source with strict input validation and safe output enum
fallback. Keep credentials synthetic and all validation local to Docker.

## Idempotence and Recovery

Same-key retries compare a canonical request digest and current authorization.
Durable request and message IDs prevent new effects after HTTP replay expiry.
Refresh retry and token family revocation are specified separately.

## Interfaces and Dependencies

OpenAPI 3.1 and JSON Schema 2020-12. Pin the validator image and dependencies.
Review all product behavior against the specification before implementation.

## Artifacts and Notes

Record reproducible checks in docs/test-evidence/asos-008-api-contract.md.
