# ASOS-050 — Identify Nearby filters at large text sizes

Status: Completed

## Purpose / Big Picture

Check the AC-33 local Android gate for Nearby. Each filter should identify its category and value even when reached directly by button navigation.

## Non-Goals / Out of Scope

No physical TalkBack or VoiceOver claim, language expansion, service configuration or server changes.

## Progress

- [x] 2026-12-12 — Inspect the Nearby picker labels and the existing font-scale probes.
- [x] 2026-12-12 — Reproduce ambiguous button text in both languages and combine title and value.
- [x] 2026-12-12 — Verify both locales, the live Android screen and the shared build targets.

## Surprises & Discoveries

Each filter starts with the same value. The existing category heading is outside the clickable control.

## Decision Log

2026-12-12 — Keep the title and value in a single localized action for Nearby. Retain the existing layout for unrelated draft and lifecycle choices.

## Outcomes & Retrospective

Both locale tests failed on the original labels and passed after the change. The live map scenario passed with doubled system font size. Physical screen reader work remains open under ASOS-029.

## Context and Orientation

ASOS-029 establishes the mobile accessibility checks. ASOS-048 introduced the filters and ASOS-049 verifies the Docker-backed map flow.

## Architecture

The shared NearbyFilterPanel calls DraftChoice. Keep rendering in commonMain and device assertions in androidDeviceTest. No changes to filters, DTOs or authentication.

## Plan of Work

Exercise each picker before selection, after selection and after reset. Use long translated labels, scrolling, enabled button roles, layout checks and large type.

## Concrete Steps

Build the standalone device test APK offline. Run on the isolated API 36 emulator and check the app against the disposable ASOS-049 Docker fixture. Compile the shared iOS target and run Android host tests.

## Validation and Acceptance

Each button must provide the full label at 200% font, a 48 dp minimum target and unclipped text. Selection and clearing must update the same state and leave the live query path functional.

## Risks and Mitigations

Check actual button nodes separately from nearby headings. Layout evidence does not establish spoken feedback or focus order on a physical device.

## Idempotence and Recovery

Keep overrides local to the test or disposable emulator. Clear the synthetic app state before the full screen run. Revert the UI change and tests together if needed.

## Interfaces and Dependencies

Uses the existing English and Bulgarian resources and Compose test APIs. No migrations, permissions or keys.

## Artifacts and Notes

[Device tests, reproduction and limitations](../../test-evidence/asos-050-nearby-accessibility.md).
