# ASOS-049 — Public marker selection and spatial filters on Android

Status: Completed

## Purpose / Big Picture

Verify AC-22 across the live Nearby screen and the local public API when two animals share a public point.

## Non-Goals / Out of Scope

No hosted tiles, physical device acceptance, release approval or change to the privacy contract.

## Progress

- [x] 2026-12-12 — Compare the separate map and query checks with the current screen.
- [x] 2026-12-12 — Verify public projections, bounds and radius in Docker.
- [x] 2026-12-12 — Run the combined Android scenario with the local API.

## Surprises & Discoveries

Previous checks exercised viewport selection and overlapping markers separately.

## Decision Log

2026-12-12 — Use a disposable PostGIS database with synthetic cases so the public overlap is deterministic and independent of private geometry.

## Outcomes & Retrospective

The chooser opened the selected case, filtering retained the bounds and each reset restored the expected rows. Physical map acceptance is open.

## Context and Orientation

ASOS-014 and ASOS-048 provide the public list, viewport, marker chooser and filters. The instrumentation runs in the Android app test source set.

## Architecture

Use the bundled MapLibre style and the existing anonymous GET /api/v1/cases route. The server filters public points. The screen presents the same results as pins and list entries.

## Plan of Work

Add a repeatable fixture and a regression covering grouped pins, selection, filtering within bounds and reset.

## Concrete Steps

Start the Docker development API with PostGIS. Assemble the debug app and Android test APK offline. Run the new opt-in test on API 36 and the Docker case view integration test.

## Validation and Acceptance

Check both candidate identities, the selected detail, exclusion of a distant case under bounds, a single matching pin and restoration after clearing. Check public bbox and radius behavior against private points.

## Risks and Mitigations

Use positive waits for each completed query and scroll the list before drawing conclusions about absent entries. Keep synthetic data in a dedicated stack.

## Idempotence and Recovery

Start with an empty database and a clean app. Discard only the test project volumes after the run.

## Interfaces and Dependencies

No DTO, migration, access, authentication or external provider changes.

## Artifacts and Notes

[Commands, results and limitations](../../test-evidence/asos-049-android-nearby.md).
