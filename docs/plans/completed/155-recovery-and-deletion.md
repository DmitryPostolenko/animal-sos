# ExecPlan 155 — Rehearse runtime access and a dedicated account deletion origin

Status: Completed

## Purpose / Big Picture
Resolve B5 and B6 locally. Restore an encrypted backup into a distinct database with a verified access policy. Demonstrate an isolated privacy notice and deletion flow without publishing staff surfaces.

## Non-Goals / Out of Scope
No live cutover, public site activation, invented contacts, policy approvals or store evidence. Preserve the private API gateway denials. No live providers, release, deployment or hosted CI.

## Progress
- [x] 2026-12-29. Confirm the baseline and scope in docs/post-refactor-audit.md.
- [x] 2026-12-29. Implement the corrections and exercise failure paths.
- [x] 2026-12-29. Validate the integrated change and reconcile the backlog.

## Surprises & Discoveries
The first optional-origin rehearsal could not initialize Caddy state as its unprivileged user. The disposable data mount now has the intended owner and mode. The deployment migration client also targeted a fixed name. The database, health probe and migration client now share one setting. Disabled mail and an interrupted SMTP connection have different reservation behavior. The final exercise covers both.

## Decision Log
- 2026-12-29. Apply grants by current database identity, verify PUBLIC and runtime separately with login locked, and require controlled activation for a smoke after replay. Keep the public host optional and allowlist only the dedicated web build, privacy and help text and two account deletion operations.

- 2026-12-29. Reject a missing, elevated or live runtime role before creating a target. Apply only database-level grants during recovery and reject incorrect object privileges. Leave login activation to the operator after reconciliation. Test that regular migrations preserve an existing NOLOGIN role.
- 2026-12-29. Use a separate single-entry web build and an opt-in proxy overlay with two literal upstream paths. Supply public notices through two required read-only files. Keep private ingress unchanged and pin local rehearsals to a local Docker socket.

## Outcomes & Retrospective
B5 and B6 have local recovery and ingress evidence. The isolated API and worker connected with the restricted runtime identity. An anonymous web request required consent and a valid code and produced a matching job, journal record and receipt. Failure paths kept the account active. Public hosting is off by default. Hosted recovery, real DNS and TLS, approved multilingual text and an operator-monitored escalation path require separate field acceptance.

## Context and Orientation
Recovery uses the backup image, a new PostGIS database, a journal cutoff and verified object copies. The web deletion entry needs an explicit public host, an isolated build and approved text inputs.

## Architecture
Apply grants by current database identity, verify PUBLIC and runtime separately with login locked, and require controlled activation for a smoke after replay. Keep the public host optional and allowlist only the dedicated web build, privacy and help text and two account deletion operations.

## Plan of Work
1. Exercise the permission mismatch, target policy, role activation and identity checks on an internal network.
2. Add the optional web origin and failure path. Check routing, successful confirmation, denied surfaces and unavailable mail.
3. Reconcile procedure, readiness, audit coverage and release limitations.

## Concrete Steps
Use the existing test fixtures and reproduce the affected states, implement the smallest changes that preserve unrelated behavior and verify the outcomes below. Run make pr-check on the committed tree.

## Validation and Acceptance
Run the encrypted and independent restore drill, including role restrictions, repeated replay, original-source removal, object checks and actual API and worker identity. Run a synthetic web exercise with local mail and denied routes. Verify older ingress behavior, targeted client tests, shell and repository checks.

## Risks and Mitigations
A role is cluster-wide. Never activate it in a shared cluster during a rehearsal. Keep all traffic private and delivery off until reconciled. Keep approval inputs outside the image. Never serve a staff build on the public host.

## Idempotence and Recovery
Discard failed isolated targets, never overwrite a database, and keep the original snapshot, custody and journal intact. Disable optional ingress without moving staff routes. Keep role activation separate from restore.

## Interfaces and Dependencies
PostGIS, age, Compose, runtime credentials, Caddy, public web client, Mailpit and the existing deletion API. Physical and release checks stay open.

## Artifacts and Notes
Use synthetic data only. Retain private logs outside the checkout and report results separately from field evidence.

- Two independent encrypted Docker runs of `make test-restore` used private source and recovery networks. Both removed original data, replayed the journal, retained two authorized objects and excluded six. Each rejected 19 invalid cases. The final run verified distinct API and worker sessions via PostgreSQL while delivery stayed off. Observed local RPO/RTO were 16/51 and 14/38 seconds respectively. These small synthetic runs do not establish hosted performance.
- An isolated PostGIS container ran the deployment entry point twice. All 26 migration digests were present on the selected database only, the default database remained empty, PUBLIC had no database privileges, and a locked runtime role stayed locked on repeat. Eight invalid target names failed before password reads.
- `make test-public-deletion` passed four checks over private HTTP. Checked three origins, public assets and help, forbidden surfaces, refusal without consent, a local Mailpit confirmation, the persisted receipt, rejected replay, access and refresh revocation, disabled email and an interrupted SMTP connection with immediate retry suppressed. No external ports were bound.
- Checked the merged Compose configuration, both Caddy configurations, ShellCheck, local socket guard, Go formatting, secret scan, TypeScript, Vite, 121 browser-component and unit tests, and Biome. Client tests used a simulated DOM. The separate HTTP checks exercised real Caddy, API, Mailpit and PostGIS. No real browser or live HTTPS acceptance is claimed. Record the committed-tree PR checks with the review.
