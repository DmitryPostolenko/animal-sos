# ADR 0007 — Restore mobile destinations through current access checks

Status: Accepted, 2026-12-13

## Context

A new Android Activity can lose the selected screen while an application controller still owns a request. The process can also disappear entirely. An account or an assignment can change while the app is away.

## Decision

The application owns clients and storage. The session owns credentials and access to private projections. The screen owns the navigation path and visible reads.

Use a bounded stack of typed routes rooted at the report form. Primary tab selection starts a path from the root. Revisiting a secondary screen pops to it. Nested screens handle Android Back first. At the root the host handles Back. The iOS host retains the on-screen actions.

Save route names and opaque account, case or notification identifiers. Keep inbox and assignment detail selections with their parent screens. While the session is unverified, hold the protected path out of view. Discard it on owner mismatch. Read the current grant before displaying a private case, notification target or embedded chat. A new push takes priority over a saved notification.

## Consequences

A restored destination may show loading or a denial. No saved route can authorize access, replay a write, acknowledge a notice or repeat a publication confirmation. Do not put content, coordinates, media credentials or message text in route state. This decision does not change how the app persists forms or pending commands.

See the [verification record](../plans/completed/068-restore-android-navigation.md).
