# ExecPlan 147: Mobile draft geocoding
Status: Completed

## Purpose / Big Picture
Implement specification §7.3–7.4 in the draft's Where step: optional address suggestions and separately requested lookup after confirmation.

## Non-Goals / Out of Scope
No provider, credentials, backend changes, eager disclosure, automatic pin confirmation, analytics, new storage schema, or deployment.

## Progress
- [x] 2026-12-17: verified canonical #166 source, mobile entry point and existing OpenAPI.
- [x] 2026-12-17: explicit lookup is separate from confirmation; synthetic Android host draft and HTTP checks passed (12 of 12, no skips).

## Surprises & Discoveries
Drafts already persist a source string; the server accepts address alongside manual and GPS. No provider text or response reference is serialized to a draft. Reverse alone never changes a saved landmark.

## Decision Log
- 2026-12-17: keep search and reverse data transient; selecting a result records an unconfirmed address pin, and the reverse label may become a private landmark only by explicit user action. Pin confirmation alone never sends the location; a separate look-up button discloses the exact point transfer and requests it only on a tap.
- 2026-12-17: require a signed-in editable draft, enabled typed config, and selected enabled region before requests.

## Outcomes & Retrospective
The Where step now enables search only for a currently eligible signed-in draft, and asks separately before looking up a confirmed pin. The focused host tests exercised the draft controller and HTTP entry point. Device UI acceptance and deployment were not run.

## Context and Orientation
The existing DraftScreen wraps LocationPicker; DraftController owns pin confirmation and draft persistence. Shared ApiTransport binds the current account and sends no-store requests.

## Architecture
Place the wire adapter beside the draft feature and bind it in FeatureClients/AppGraph. A Where-scoped state machine owns transient requests, with owner, slot, draft and config checks. The draft stores only its existing fields.

## Plan of Work
Add tests; implement configuration parsing, authenticated POSTs, transient request state, and the Where UI integration.

## Concrete Steps
1. Give valid authorized config a typed status, enabled region IDs and existing server lookup limits.
2. Debounce searches, cancel stale jobs, render results and set a candidate pin without confirming it.
3. Only look up the address on a separate action after explicit pin confirmation, never move a confirmed pin, and make the label separately actionable only as a private landmark.

## Validation and Acceptance
Synthetic mobile tests cover short/disabled input, debounce/race, selection and explicit reverse confirmation; run exact stock PR checks with an explicit base. No live provider or deployment acceptance.

## Risks and Mitigations
No locations or provider data are logged. Ignore stale results after edits or session changes. Existing GPS and manual path bypass geocoding.

## Idempotence and Recovery
Offline/network/provider failures leave manual pin and manual landmark usable. No automatic reverse on rendering, restoring drafts, or confirming a pin. The optional UI must remain off in environments where rolling back to a binary that cannot read the address source is still required. Existing Room schema is retained; a binary predating this change uses a strict enum decoder and would not recognize an address-sourced draft.

## Interfaces and Dependencies
Existing /config, /regions and authorized /geo/search and /geo/reverse in contracts/openapi.yaml. No providers are called by tests.

## Artifacts and Notes
Base 4857d94d3a8e4cd0a2499ada13b92333635cac01; default provider remains independently gated. Exact delivery gate: `PR_BASE=<canonical merge base> make pr-check` on the immutable commit. Recheck against current main at publication; no test sends real addresses or coordinates to a provider.
