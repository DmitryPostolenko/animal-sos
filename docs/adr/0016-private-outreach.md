# ADR 0016 — Use a private inbox for stalled-case follow-up

Accepted 2026-12-29 for [stalled outreach](../plans/completed/153-stalled-outreach.md).

## Context

An operator needs to request an update from a current participant without
using external providers. The case and grant can change while a form is
open. Volunteer verification data was provided for a separate purpose.

## Decision

Use an operator-selected template and a fixed participant reply. Staff
never reads a phone number through these actions. Both prompts require
scope, case version, CSRF, a reason and a request key. Contact also
requires fresh MFA. A successful response means a committed inbox item.
No worker, external channel or contact-details endpoint is necessary.

The unique stalled task represents the incident. Its event is written
with the task under the case lock. Bind each prompt to the active task,
event, assignment and participant. Use one slot per incident and recipient
across the two templates. Lock the case before the task. Recheck access
on reads, retries and replies. A concurrent case change may produce a
retryable busy response. A conflicting answer cannot overwrite the first.

## Consequences

The [procedure](../runbooks/provider-failure.md) requires staff to refresh
the case and evaluate actual replies. Task resolution or loss of eligibility
ends access. Case erasure clears the exchange with the case inbox. No
participant reply is copied to the audit reason, public case or push queue.
Older clients keep the existing list and cursor scope. Compatible clients
opt in on each page. Operator prompts are excluded from offline storage.
