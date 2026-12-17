# ExecPlan 146: Wire optional MapTiler address lookup

Status: Completed

## Purpose / Big Picture
Implement specification §7.4's server-side forward/reverse adapter behind the existing Geo port. The public flag advertises a configured provider in normal service mode, not provider health. Manual point validation and SOS do not depend on lookup.

## Non-Goals / Out of Scope
No mobile UI, credentials, provider contact, commercial agreement, live requests, deployment, cache, contract schema or database changes. Deployment and any real lookup require a separate approval.

## Progress
- [x] (2026-12-17) Verified current main and provider/license constraints.
- [x] (2026-12-17) Implemented the opt-in adapter and offline checks.
- [x] (2026-12-17) Stock local PR gate passed on the isolated initial base; the final serialized PR must independently verify its new exact head.

## Surprises & Discoveries
The API registers both Geocoding routes already but wires a nil provider; the mobile app has no lookup UI. MapTiler Cloud requires written approval for server-proxied end-user requests and restricts certain higher-risk uses. Live use of optional address suggestions needs written confirmation of applicability/permission, attribution and review of user disclosures.

## Decision Log
- 2026-12-17: Keep the specified MapTiler design with explicit operator approval and file-only separate server credential gates, disabled by default. Never send traffic merely to check startup.

## Outcomes & Retrospective
The adapter, API wiring, public config, and disabled-by-default overlay are implemented. Native targeted and race checks passed. MapTiler returns only synthetic in-memory responses in our provider tests. The two isolated API/PostGIS regional suites passed the same 17 named checks without skips on base and candidate; provider access remained disabled. The first Compose attempt hit exhausted default subnet pools and was rerun on a dedicated temporary subnet. The optional merged production Compose schema validated with example settings, without starting it. No real provider service or signed mobile device was used. Stock `make pr-check` against initial base `4857d94` passed on code tree commit `0671b75`: lint reported 0 issues, migration checks passed, the route inventory reported 113 mapped + 6 contract-only routes, and 44 admin tests passed. Integration onto the final parent, Codex review and all live/pilot acceptance remain separate.

## Context and Orientation
The Geo application command already authenticates through transport, checks regional coverage, meters requests (30/minute/account), imposes its provider deadline, and rechecks suggestions. The API composes Geo and the public configuration flag.

## Architecture
Geo infrastructure owns provider HTTP and converts GeoJSON center arrays into the existing contract. The Geo root exposes adapter construction; API composition shares the effective provider state with public config.

## Plan of Work
Implement gated configuration, then the fixed-origin adapter and focused fake-transport/flag tests. Document operational approval and manual fallback.

## Concrete Steps
Use a disposable clone at the accepted main revision. Exercise transport behavior without DNS/provider traffic, then run architecture, targeted native, race and exact local PR checks.

## Validation and Acceptance
Disabled by default and in emergency read-only mode; an enabled configuration requires written proxy and use approval asserted by the operator and a separate file-only server credential. Forward and reverse requests use existing authentication, regional checks, quotas and response formats. Synthetic cases check request encoding, result mapping/limits, cancellation, bounded response and non-followed redirects; no public requests.

## Risks and Mitigations
Addresses and exact coordinates are private and sent only to the configured licensed processor when a lookup is requested. No user ID, case ID, device/session headers, logs or cache; never echo provider errors. Fixed HTTPS destination; no custom runtime origin or redirect.

## Idempotence and Recovery
Disable the flag or remove the optional overlay to keep manual reporting. No data or database migration to unwind.

## Interfaces and Dependencies
Existing Geo contract and routes; standard library HTTP only. No third-party Go package, lockfile, OpenAPI or database changes.

## Artifacts and Notes
Provider docs: https://docs.maptiler.com/cloud/api/geocoding/ and https://www.maptiler.com/terms/cloud/. Keep the live service unconfigured.
