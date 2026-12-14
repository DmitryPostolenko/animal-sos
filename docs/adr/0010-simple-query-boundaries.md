# ADR 0010 — Simple typed reads without a synthetic domain layer

Accepted 2026-12-14. Narrows the placement guidance in
[ADR 0006](0006-module-contracts.md) for a verified public read-only leaf.

## Context

A module's directory count does not prove its behavior is separated.
Public configuration already has a typed operation, independent fake-port
tests, and a transport adapter. A single-use intermediate availability model
does not own persisted state or an invariant shared by another operation.
Moving the projection next to its sole consumer removes an unnecessary hop
while preserving the coverage and feature gates.

## Decision

A pure typed public read can project validated input or an explicit read
contract directly to its application result. Keep business decisions at the
owning operation, HTTP parsing and response mapping in transport, and any
SQL inside its owning adapter. Do not create a pass-through domain or command
layer to certify directory symmetry.

The architecture test records `publicconfig` as a deliberately limited
read-only leaf. Its root still wires the typed application query and HTTP
adapter. It may omit domain when it has no independent domain rules. It
cannot introduce a write use case, a repository implementation, or a
database or Unit of Work dependency. Cross-module calls still use explicit
contracts. Other modules keep their existing composition and domain checks;
interposed helpers do not permit database access from transport.

Protected reads, scoped reads, audit writes and multi-step commands remain
with their current application owners and transaction policy. An operation
is not exempt because its HTTP method is GET or its name ends in Query.
The existing rules for staff history, media grants, and writes do not change.

## Consequences

Public configuration still fetches the enabled region IDs through the geo
contract and cannot enable reports or media without coverage and the
existing flags. The result, limits, failure semantics and headers stay
unchanged. Keep an independent test of the query and positive and negative
architecture examples. To add a new leaf or to give this leaf a command,
review its explicit classification instead of broadening the rule.

See the [ASOS-074 ExecPlan](../plans/completed/071-simple-query-boundaries.md)
for validation.
