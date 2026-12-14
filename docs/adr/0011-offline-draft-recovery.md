# ADR 0011 — Isolated guest recovery and protected chat retry

Accepted 2026-12-14 for ASOS-076. Updates the earlier memory-only ambiguous
send decision in [the M0 readiness plan](../plans/active/030-mobile-m0-readiness.md).
It does not change the historical device observations in that plan.

## Context

A cold start may not establish ownership. Opening the ordinary report slot
as a guest can overwrite a report that belongs to a signed-in account. Losing
a chat response or process does not prove the message failed to reach the
server. Retrying as a new send can duplicate it.

## Decision

Keep the temporary guest report separate from the active account slot.
Before confirming the current account, load only the guest record and don't
enable publication. When access is known, keep both drafts separate and let the
user choose the guest draft without silently replacing an existing report.
An explicit adoption must use normal report and publication review; it cannot
take ownership of a prior account's record. Keep existing expiry, confirmed
logout and deletion behavior and never display a different owner's draft.

Save the frozen pending chat command in the existing device-protected store
before a send. Keep its original message and request identities. Do not
persist received messages, credentials or chat text in Room or navigation.
An uncertain command can be recovered only under a fresh current grant for
the same account, case, role and assignment. Restoring it presents a manual
retry; no automatic send is performed. Retry uses the original identities and
the existing server deduplication and grant checks.

Keep pending records bounded and expiry-limited. Storage failures fail closed.
Do not retain a command after definitive authorization loss, changed
assignment, confirmed sign-out or successful acknowledgement. Temporary
verification failures keep the command hidden and never authorize a retry.

## Consequences

This gives deliberate recovery after process loss but not an offline outbox
or automatic delivery. A report or chat window may become read-only while its
authority is uncertain. Preserve both storage barriers in the tests. Photos
and physical device acceptance are separate decisions.

See [ExecPlan 073](../plans/completed/073-offline-draft-recovery.md) for evidence.
