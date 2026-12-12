# Animal SOS review rubric

Review the current diff for actionable defects, security issues, data loss,
regressions and missing evidence. Prefer a precise file/line and concrete impact.
Avoid style-only suggestions and speculative architecture expansion.

Read AGENTS.md, docs/standards/index.md and only the routed standards needed.
docs/specification.md is the product contract; docs/implementation-plan.md is the
backlog, not implemented functionality.

Prioritize:

- server-authoritative roles, region scope and current object access;
- one active assignment and atomic state/event/outbox;
- mobile and staff awards share the case write path, with distinct eligibility,
  audit and replay checks for each channel;
- safe public projection, including spatial filters and idempotency replay;
- correct release/block/deletion revocation and restore behavior;
- private immutable media processing and safe logs;
- retry/conflict/pending states without false success;
- billing independence from rescue and verified purchase lifecycle;
- Kotlin source-set boundaries and lifecycle-safe mobile state;
- truthful evidence: a planned target, mock or build is not a device/store pass.

For documentation-only changes, check consistency, links, future/current
distinctions, task dependencies and consistency with the project requirements.
Do not require tests for runtime behavior that this diff does not implement.
Do not request additional review services or publish production changes.
