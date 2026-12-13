# ADR 0009 — Staff case projections and HTTP contracts

Status: Accepted, 2026-12-13

## Context

A staff case read used to pass a JSON document from SQL through the case and staff modules. The staff UI maintained a second description of part of that document. An example can match the schema even when the actual query returns a different shape.

## Decision

The [cases contract](../../backend/internal/modules/cases/contract/staff_case_detail.go) owns the detail and event types, including nullable values and nested observations. The [PostgreSQL reader](../../backend/internal/modules/cases/internal/infrastructure/postgres/staff/case_reader.go) applies region and disclosure rules before scanning rows. Only media and queued review requests use ordered JSON aggregates, which the adapter decodes into typed slices. Preserve required null keys, empty arrays and UTC instants. For completed cases a deletion request masks both reporter ID and outcome note. The outcome remains visible.

The staff module authorizes and audits reads, binds cursors to the account, roles and case, and orders comparison results by source and target. Commands and replays read the current permitted projection in the existing transaction. Neither the generated types nor the caller's choice of screen grants access.

Generate the [staff UI wire types](../../admin/src/cases/wire.generated.ts) from the [OpenAPI document](../../contracts/openapi.yaml) with a [locked build tool](../../contracts/typescript/generate.mjs). Select the staff case schemas and follow local schema references. Type-only imports keep the generator out of the browser. TypeScript checks consumers at compile time. JSON Schema checks actual HTTP values, including status-dependent constraints and the distinction between optional properties and required nulls.

## Kotlin transport evaluation

Keep the current KMP adapters. The case detail response is a union of four possible grants. A decoder that accepts any matching variant can accept a private response for an anonymous read. [CaseWire](../../mobile/composeApp/src/commonMain/kotlin/animalsos/cases/CaseWire.kt) checks the public key set and status, and [JsonValues](../../mobile/composeApp/src/commonMain/kotlin/animalsos/wire/JsonValues.kt) distinguishes missing keys, explicit nulls and wrong primitive kinds. [ApiTransport](../../mobile/composeApp/src/commonMain/kotlin/animalsos/network/ApiTransport.kt) and feature clients already own authentication, expected statuses and error mapping.

A future trial can generate only common Kotlin DTOs for one endpoint behind the feature mapper. Require equivalent rejection tests for a wrong grant, missing nullable keys, unknown enum values and mismatched identities. Compare Android and iOS compilation, generated size and build cost before adoption. This evaluation covers the adapter design only. No Kotlin generator was added or benchmarked.

## Verification and consequences

Run `make admin-wire-generate` after changing selected schemas, review the output and run `make contract-check admin-check`. The local PR suite rejects stale output. Run `make test-integration` for [live case responses](../../backend/internal/integration/case_response_contract_test.go). The validator reads the batch from standard input and reports the scenario and failed rule without saving response bodies. These samples cover selected grants and transitions. Other routes still rely on their own behavior tests and static contract checks.
