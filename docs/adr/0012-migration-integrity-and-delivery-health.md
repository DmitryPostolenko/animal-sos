# ADR 0012 — Verify applied SQL and report delivery backlog separately

Accepted 2026-12-14 for ASOS-077.

## Context

The migration ledger used to record only a version and time. A changed
file with an already-recorded version could go unnoticed. The staff
operations screen also showed several job counts without identifying the
notification work that was due. Neither that work nor a provider outcome is
an API or worker readiness check.

## Decision

Treat tracked migration versions as immutable. Verify the recorded SHA-256
values before executing new scripts. Hash the exact client-side bytes used in
the migration transaction. Serialize runs with the existing advisory lock
and keep schema and ledger changes atomic. Version files are plain UTF-8 SQL;
qualify application objects with `public`. Keep psql commands and transaction
control in the runner, not in version files.

Explicitly classify rows from the old ledger as legacy-unverified. A warning
does not attest to historical bytes, and an ordinary migration must never
replace it with a digest of whatever file happens to be present. Preserve
the old timestamp. Do not automatically repair drift or skip a missing version.

For authorized staff, show scoped notification delivery work that is due and
how long the oldest task has waited. Ready/retry work already due counts;
scheduled, active-lease and terminal work do not. Start a rehearsal advisory
at 20 due jobs or 60 seconds overdue: one inbox sweep handles up to 16 jobs,
and the inbox lease lasts 30 seconds. These mixed outbox and push counts are
not a throughput model. Preserve the existing internal database-plus-worker
readiness check, liveness, and gateway exclusions.
The queue observation is not proof of delivery, a service-level objective,
or grounds to change readiness without separate pilot evidence.

## Consequences

Use independent release evidence to reconcile legacy migration history.
On drift or missing history, investigate before running the release again.
The operator can tell work delay from a process or dependency failure
without gating API traffic on a queue threshold.

See [ExecPlan 074](../plans/completed/074-migration-integrity-and-delivery-health.md) for validation.
