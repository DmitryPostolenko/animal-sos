# Development workflow

## Process

Read AGENTS.md and the applicable standards, then use an ExecPlan for a
substantial implementation change. Use the full SDD or Superpowers process only
when explicitly selected.

Use the selected delivery skill as the source of truth for Git and PR procedures.
Project-specific review priorities are in .github/copilot-instructions.md.

When parallel work is authorized, assign non-overlapping file ownership and keep
integration and final verification with one coordinator.

## Environment

Inspect the installed tools and repository manifests before changing the toolchain.
Record compatibility checks in docs/compatibility.md. Use commands defined by
this repository and distinguish installed tools from successful builds.

## Release

Follow the specification's release gates. Provider configuration, device tests,
store sandbox results and production approval are separate evidence.
