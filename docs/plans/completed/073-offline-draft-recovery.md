# ASOS-076 — Isolate offline guest editing and recover a pending chat send

Status: Completed

## Purpose / Big Picture

A mobile user who cannot verify the previous account can start a separate guest
SOS draft without seeing or overwriting the old draft. A private message whose
send was not confirmed survives process loss and can be retried deliberately,
with the same client message ID, after current authority is verified.

## Non-Goals / Out of Scope

No photo recovery, automatically dispatched chat, multi-account content
visibility, backend/API changes, native packaging, signing, device changes,
real provider use or pilot release. Do not change permissions or retention
outside this workflow.

## Progress

- [x] (2026-12-14) Verified ASOS-075 merge at
  `ac11d3e0a51e8ae57a1ef979bd5e60c6133b03a3`.
- [x] (2026-12-14) Isolated guest editing in Room slot 2, without changing the
  schema. Added explicit switch and guarded attachment when slot 1 is vacant.
- [x] (2026-12-14) Stored a bounded pending command before sending. Fresh
  access and manual retry both use the original identities.
- [x] (2026-12-14) Ran 199 Android host tests with no failures or skips,
  including a stale button from the prior account. Compiled Android main and
  iOS arm64 main/test; validated generated SQLite statements in memory.
- [x] (2026-12-14) Passed committed server-only checks and secret scan. No
  native packaging, signing, device, live-provider or hosted CI action.

## Surprises & Discoveries

The current draft row is active-slot based, and opening it as a different owner
can purge the prior row. The current chat path clears its protected editable
draft before posting and keeps the unconfirmed command only in process memory.
Room and the existing protected Keychain/Keystore-backed message store have
different confidentiality boundaries; do not move chat text into Room.

## Decision Log

- Decision: Keep unverified guest editing separate from the existing account
  slot and do not automatically promote or overwrite either draft during
  restoration. Preserve sign-out, account deletion and different-owner privacy.
  Date: 2026-12-14.
- Decision: Save a bounded pending command before the first write. Restore it
  only as an explicit retry under a fresh current grant for the same owner,
  case, role and assignment. No automatic replay or newly minted client ID.
  Date: 2026-12-14.

## Outcomes & Retrospective

Mobile source `3c67bd62b149f1031922c16cc536d6a9f1dd184b` passed Android host and Android/iOS compilation.
The host tests exercise isolated guest edits, stale actions and pending chat
recovery with synthetic failure and acknowledgement. A disposable SQLite
probe checked the exact guarded UPDATE and generated Android/iOS bind order.
Room schema exports are unchanged, and native Room/device behavior is
unverified. The unchanged server/admin tree passed the local server-only
suite from the source snapshot `d6709e7710da6abb220e5078494987af890b6993`;
no APK/AAB, signing, installation or provider test was attempted.

## Context and Orientation

Session restoration controls whether an account is known. The report controller
uses Room through draft repository ports; keep the owner row closed until
verified. The chat controller already checks current chat access and supplies a
stable client ID to the server. The device stores editable text behind
`SecureSessionStore`. A pending command is a frozen request whose result is
unknown to the sender, not authorization or evidence that it was delivered.

## Architecture

Use separate guest persistence that does not consume the owner’s row. Serialize
ownership transitions and queued writes to avoid replacing an active owner or
the saved guest version. Guest edits cannot publish directly without the
existing signed-in, fresh review and consent gates.

Persist only the minimum protected pending record before the network side
effect. The secure store keeps one editable draft plus up to four pending
targets, with the existing 30-minute lifetime. Use generation checks, assignment binding and typed error handling.
Skip restore until current access is established. Clear protected data on
definitive invalidation or expiry; keep it hidden when a temporary network
failure prevents verification. Cancelled or ambiguous work may be retried only
at the user’s choice using the exact prior command. Leave server-owned
authorization and deduplication unchanged.

## Plan of Work

Implement and test isolated guest editing and durable chat recovery
independently. Integrate at the session and screen boundaries. Verify on
host tests with storage reopen and synthetic API failures; compile the same
Kotlin code for both native targets without packaging.

## Concrete Steps

Use the repository environment helper and confirm the Gradle task graph before
running. Use isolated builds and disposable fixtures only.

~~~bash
scripts/with-mobile-env.sh mobile/gradlew -p mobile --offline --console=plain \
  :composeApp:testAndroidHostTest :composeApp:compileAndroidMain \
  :composeApp:compileKotlinIosArm64 :composeApp:compileTestKotlinIosArm64
git diff --check
make secret-check
~~~

Run the relevant local server gate without authorizing application assembly
or a signed candidate. Record what evidence is actually available.

## Validation and Acceptance

During unavailable restoration, the previous owner's text and coordinates
remain hidden; the guest can save and reopen an independent draft. Reconfirming
the owner still shows the previous draft without losing the separate guest
draft. Wrong owners never see another owner's data. A recreated process
with the same chat grant offers manual retry and does not send before a tap.
An unavailable grant does not expose the pending text. Different assignees,
revocation, expiry and confirmed sign-out cannot replay it. A successful
or definitive send clears pending state, preserving exactly one message ID
when the acknowledgement was lost.

## Risks and Mitigations

A storage failure must not silently send an untracked write. No private chat
text, request bodies, exact locations or tokens in logs, route state, test
evidence or plaintext report storage. On an owner or access transition discard
stale UI work before using results. Document platform compilation separately
from physical-device evidence.

## Idempotence and Recovery

Use the existing server-side same-ID replay contract. Do not create a new
request when retrying an unconfirmed send. Use new synthetic sessions for
tests and never mutate any real account or data.

## Interfaces and Dependencies

No new external interface or library. Use the current mobile report storage
and secure chat port; keep any storage compatibility change explicitly tested.

## Artifacts and Notes

One ExecPlan/PR for ASOS-076. Photo recovery and device/pilot acceptance are
separate gates.
