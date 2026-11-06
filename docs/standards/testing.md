# Testing and evidence

## Current checks

Changes are currently limited to documentation. Run git diff --check, verify
local Markdown links, check task IDs, dependencies and AC coverage, and scan the
diff for secrets. Product unit, build, device and integration tests are not yet
available. Their absence does not count as a product pass.

## After code is introduced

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

Add Makefile, Gradle and Xcode targets with ASOS-002/007/011 and document them
here after running them. Use only commands defined in this repository.
P1 introduces the CI pipeline under specification §16.6. GitHub Actions has yet
to be configured.

## Evidence

Save a short report in docs/test-evidence/: date, head and working tree state,
OS, toolchain, device, command, result, observed behavior and limitations.
Do not store real user data or tokens.

Record builds, simulator runs, physical device runs, provider proof, sandbox
and store approval separately. Reuse a result when code and environment are
unchanged. Repeat after a relevant edit, failure or unresolved concern.
