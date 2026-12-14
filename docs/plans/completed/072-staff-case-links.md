# ASOS-075 — Restore staff case links and queue filters

Status: Completed

## Purpose / Big Picture

Staff can reload or return to a case and its queue filters using browser
navigation. Region choices are readable names from the scoped staff directory,
not UUIDs the operator must type. The browser remembers navigation, not access.

## Non-Goals / Out of Scope

Do not persist case contents, reasons, messages, coordinates, tokens, or opaque
page cursors. Do not change region grants, backend routes/wire contracts, audit,
write actions, login requirements or provider integrations. No pilot or deploy.

## Progress

- [x] (2026-12-14) Started from merged ASOS-074
  `a43bd124af8181524838a8b4d09e25e166d00d3e`.
- [x] (2026-12-14) Implemented canonical safe routing, fresh authorized reads,
  and scoped named region filters.
- [x] (2026-12-14) Grouped existing case workflows and tested the new navigation
  and canonical fragment on the local host.
- [x] (2026-12-14) Passed the committed local PR snapshot and secret check.

## Surprises & Discoveries

The staff static server does not route arbitrary application paths to the shell.
A fragment restores navigation without adding server routing or putting the
case identifier in static access logs. Case details already have an
authorization-dependent endpoint and an abortable load. A traversal can emit
both popstate and hashchange; deduplicating the URL prevents a double fetch.

## Decision Log

- Decision: Encode only a typed case route and allowlisted filters in the URL
  fragment. Rationale: Share navigation within the authorized staff tool
  without persisting case data or forwarding the hash to the server.
  Date: 2026-12-14.

## Outcomes & Retrospective

On source `df0d373b3dd51940e5b602b0631a8c3051a06ead`, all 41 admin tests
passed on the macOS host and the pinned Docker tooling. They include five
codec tests and seven navigation workflows. TypeScript, Vite, Biome,
`make pr-check`, `make secret-check` and whitespace checks passed. Browser
evidence is a DOM runner with synthetic staff responses; no live account,
device, pilot or deployment was used.

## Context and Orientation

The staff login mounts `StaffWorkspace` after the current session succeeds.
The workspace coordinates navigation; the cases panel uses the staff API for
list and detail. The existing regions endpoint supplies scoped names and
paging; the backend remains the only authority.

## Architecture

Parse and canonicalize the fragment independently of UI. Use browser history
for navigation; do not save a result, role, or access decision there. Reload,
Back and Forward restore only a validated route and re-fetch the selected
detail. Initial list fetch uses the restored filters. History creates a fresh
queue projection and drops unsubmitted form edits and transient page cursors. Discard late results
when the destination changes or the session expires. Keep staff writes and
private child reads behind the existing authorized view.

## Plan of Work

Add codec and validation cases, mount scoped named options for the case queue,
connect history navigation, and cover unauthorized, restored and filtered
workflows with synthetic API responses. Group related frontend tests.

## Concrete Steps

~~~bash
cd admin
npm run check
npm run lint
cd ..
git diff --check
make pr-check
make secret-check
~~~

## Validation and Acceptance

Reload and browser Back/Forward restore a case/list with filters and always
perform a fresh authorized detail read. An invalid or denied link can't render
private content or make child requests. Region options show names across pages
from the authorized directory, and the API receives IDs. No disallowed value
is serialized in the fragment; paging uses only application memory.

## Risks and Mitigations

A saved region that is no longer visible must not silently widen the query.
Preserve the selected filter until the operator clears it. Abort old reads
on navigation and use a new view state for another case. A URL is not proof
of region or case access.

## Idempotence and Recovery

Canonical formatting is deterministic. Refresh is read-only. The change can
be rolled back without data or schema migration.

## Interfaces and Dependencies

No new dependency, database migration or external service. Use existing staff
session, list/detail, and regions endpoints.

## Artifacts and Notes

One PR. Tests use synthetic in-browser requests and local checks, not the pilot.
