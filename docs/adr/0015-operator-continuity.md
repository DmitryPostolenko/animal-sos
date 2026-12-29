# ADR 0015 — Monitor restricted assignments and resume interrupted matching

Accepted 2026-12-29 for [operator continuity](../plans/completed/152-operator-continuity.md).

## Context

Public matching excludes restricted cases. An ordinary primary responder
can lose access while their assignment still occupies the only slot.
The reporter needs an accurate account of that state. A regional outage
can also interrupt matching before the worker records any observation.

## Decision

Keep the primary slot and require regional staff oversight until the
assignment ends or current eligibility permits coordination again. This
avoids a second assignment while preserving immediate access revocation.
Use the same grant as private reads. Keep contact withdrawal available to
the reporter. A task acknowledgement cannot restore access.

Materialize the review or hold in the case transaction. A notice of
voluntary release survives a fast claim because it records a past action.
An assignment hold describes a current condition and retires automatically.
Keep the three signals separate from the public matching projection.

Record a specific cause at worker acknowledgement when only regional
availability prevents a current dispatch. On activation, use the existing
job, event and generation. Preserve earlier failures and refund the attempt
lost during the outage. The worker checks current access again before
delivery. The region writer must not take case locks in reverse order.

## Consequences

The [cutover](../runbooks/deployment.md) requires compatible API, worker
and staff versions. Existing active restricted cases enter the workflow.
Historical skips with an ambiguous reason require individual review.
Regional staff must check the queue even when private media is disabled.
These tasks convey no guarantee of response time or assistance.
