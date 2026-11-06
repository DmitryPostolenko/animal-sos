# Testing and evidence

## Current checks

For documentation, run git diff --check, verify local Markdown links, check task
IDs, dependencies and AC coverage, and scan the diff for secrets. The minimal
shared screen has no unit tests. Record build and device evidence separately.
A missing check does not establish product success.

## Behavior checks

| Change | Check |
|---|---|
| Go domain and permissions | Unit tests and negative scenarios |
| SQL, transactions and geo | Integration tests with real PostgreSQL/PostGIS |
| API and DTOs | OpenAPI, handler and client contract checks and privacy filtering |
| Mobile state and drafts | Common tests and Room or native persistence checks as applicable |
| Map, push, photo and auth adapters | Android and iOS platform or device scenarios |
| Purchases | Lifecycle tests and real store sandbox scenarios |
| Admin | Typecheck, build, access and CSRF flows, and relevant UI checks |
| Infrastructure | Configuration, provider failures and a backup/restore drill |

Critical gates: 20 concurrent claims → one success; a lost response → one case or
message; private replay after revocation exposes no data; a worker crash does
not lose inbox entries; overwriting an upload does not change the final object;
deleted data is not resurrected by a late worker or restore; payment does not affect rescue.

## Commands

Run these foundation commands from the repository root. The commands' presence
does not prove a successful build:

```sh
scripts/with-mobile-env.sh mobile/gradlew -p mobile :androidApp:assembleDebug
xcodebuild -project mobile/iosApp/iosApp.xcodeproj -scheme AnimalSOS -configuration Debug -destination 'generic/platform=iOS Simulator' -derivedDataPath .local/ios-build CODE_SIGNING_ALLOWED=NO build
```

Record results and limits in docs/test-evidence/p0-foundation.md.
Backend Makefile targets and CI are planned for P1. Do not use PrioPick commands.

## Evidence

Save a short report in docs/test-evidence/: date, head and working tree state,
OS, toolchain, device, command, result, observed behavior and limitations.
Do not store real user data or tokens.

Record builds, simulator runs, physical device runs, provider proof, sandbox
and store approval separately. Reuse a result when code and environment are
unchanged. Repeat after a relevant edit, failure or unresolved concern.
