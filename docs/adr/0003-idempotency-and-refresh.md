# ADR 0003 Idempotency, version conflicts and refresh rotation

Status: Accepted for ASOS-008. Implementation follows the owning tasks.

## Case command order

1. Validate the wire shape, authenticate and resolve the current actor and
   grants. Return 401 for invalid credentials. Use the same 404 for a private
   resource that is absent or inaccessible, subject to a route's expressly
   allowed safe receipt for its own prior actor. Defer mutable authorization
   to execute a new action until after a possible committed replay.
2. Parse If-Match as one quoted positive case version in the safe integer range.
   Return 428 VERSION_REQUIRED when it is absent and 400 VALIDATION_FAILED for
   a wildcard, weak tag, list, overflow or other invalid form. Versioned
   operations accept the header as their only version for the addressed case.
   A staff merge also carries the target version in its body.
3. Find a matching idempotency record before testing the old version against
   current state. A retry of a committed operation can therefore recover its
   result after the operation advanced the version. Apply the replay rules
   below. Preserve current authorization throughout this step.
4. For a new command, lock the case and recheck mutable authorization and
   domain conditions in the transaction. A known resource with a forbidden
   new action can return 403. Lock both cases in stable ID order
   for a merge. The losing otherwise eligible claim on an already assigned
   case returns 409 CASE_ALREADY_ASSIGNED. Other stale writes return
   409 VERSION_CONFLICT. A fresh version with an invalid transition returns
   409 TRANSITION_NOT_ALLOWED. The 409 status for a stale version is the
   application contract from specification §13.1.
5. Commit the state, version, event, outbox and durable result reference in
   one transaction. Return success after commit. The partial unique index on
   the active assignment also guards a claim race. Map its conflict to
   CASE_ALREADY_ASSIGNED without including the winner or their data.
6. A release ends the assignment, returns the case to open, increments version
   and dispatch generation, records the event and outbox, and revokes private
   grants in the same operation. A relationship block that affects a case
   checks current assignments under lock and advances affected case versions.
   Its request is addressed to the relationship, so it has no case If-Match.

## Durable retries

- A required Idempotency-Key is scoped to the current principal and operation.
  Its request digest binds the target IDs, validated command fields and
  normalized conditional headers. Reject duplicate JSON members before
  digesting. Serialize normalized JSON deterministically, including defaults
  the operation applies. Use an environment-specific keyed digest for requests
  with private inputs.
- The same key with a different digest returns 409 IDEMPOTENCY_KEY_REUSED
  after current access checks. A matching in-flight retry waits within the
  request deadline, then returns 409 REQUEST_IN_PROGRESS if still pending.
  Clients back off and retry with the same key.
- Store a result reference and original success status for 24 hours by default.
  Authentication, validation, conflicts and transient failures do not create
  committed success records. A losing or rolled-back transaction leaves no
  successful result or second event.
- Reauthorize before replay and construct any body from the current allowed
  projection. Preserve the original effect and identifier. A narrowed view may
  replace a private body when the operation permits that view. Otherwise return
  the same 404 used for inaccessible resources. Never store a private response
  blob for generic replay. A matching release replay by the same authenticated
  actor may return a safe case view or a bodyless 204. A closing assignee may
  replay completion only while a current outcome-summary grant permits it.
  These replays confer no mutation authority. No-store applies to private responses.
- UNIQUE (author_id, client_request_id) survives HTTP record expiry for the
  lifetime of a case. A matching retry returns the existing case and never
  schedules a second dispatch. A changed command for the same draft ID returns
  409 CLIENT_REQUEST_ID_REUSED. Message sends follow the same rule with
  UNIQUE (case_id, sender_id, client_message_id) and CLIENT_MESSAGE_ID_REUSED.
  The message digest includes the assignment ID so a retry cannot deliver to
  a different assignment. Compare a retained digest of the original create
  command. Current access is
  checked even if the HTTP replay record expired.
- After a timeout, resolve the result using the same key or fetch current
  state. A new key represents a new command. Refresh the visible case before
  choosing a new action after a version conflict. Automated retries of claim,
  completion or payment are bounded.

## Mobile refresh

Access tokens are opaque and expire after 15 minutes. Refresh tokens rotate
and expire after 30 days. The refresh endpoint requires an independent
Idempotency-Key and a refresh token in its JSON body. The mobile client allows
only one rotation at a time per session and retains that attempt's key for a
retry after a lost response.

1. Under a family lock, check the token hash, account state, expiry, session and
   revocation. A current parent token can be consumed once. A retry key already
   committed for another parent in the same family during its replay window
   returns 409 IDEMPOTENCY_KEY_REUSED. Persist the child
   hashes, consumed-parent marker and attempt key digest atomically.
2. For a matching retry with the consumed parent and same attempt key within
   60 seconds, return the original pair and absolute expiries if the child is
   still current and the account and family remain active. The retry does not
   rotate again or extend expiry.
3. Recover the original pair through a short-lived encrypted replay record
   committed with the rotation. Bind the ciphertext to the family, parent,
   attempt and child. The durable credential store contains hashes. Keep the
   replay encryption key separate per environment, never log or persist
   plaintext tokens, and delete the replay record after its 60-second window.
   Revocation disables replay immediately, regardless of record cleanup.
4. A consumed parent presented with a different key is reuse. Atomically revoke
   the family and its access sessions, clear replay material and return 401.
   Retain consumed token markers for the period in which reuse must be detected.
   A same-key retry after expiry or after the child was consumed returns 401
   without rotating or revoking the current family. Unknown, expired or
   revoked credentials return the same neutral 401 shape.
5. Logout, logout-all, suspension and deletion invalidate the affected
   sessions and device bindings according to scope. Enforce the current
   database decision before every private read, including any replay.

### Concurrent client requests

A login establishes a session generation separate from token rotation. An
authenticated call snapshots the owner and generation, releases the state lock
for network I/O and checks the generation again before delivering the result.
Replacing or clearing the login invalidates outstanding calls even when the
next login belongs to the same account.

Concurrent challenges for one access token share a refresh result, including
failures. Persist the retry key before sending. If the caller performing the
refresh is cancelled, a waiting caller can resume with that same key. A late
challenge must join any newer rotation before retrying. Confirmation of account
deletion fences ordinary calls until the server decision so a late denial
cannot interrupt local cleanup.

## Cursor and enum behavior

Bind an authenticated opaque cursor to normalized filters, ordering and access
scope. Recheck scope on every page. Use a unique tie-breaker, such as
(updated_at, id) for cases and (sent_at, id) for messages. A mismatched or
tampered cursor is 400 VALIDATION_FAILED. Cursor contents exclude exact
coordinates and private text. List pagination is not a database snapshot.

Use the OpenAPI request enum values exactly. Reject unknown values on input.
Clients render a neutral label and suppress gated actions when a newer server
returns a value their client does not recognize.

## Evidence

Contract fixtures check envelopes, headers, field boundaries and the wire
shapes of success and conflict examples. Transactions, token rotation and
authorization require handler and database tests in the owning tasks.
