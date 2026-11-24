# ASOS-011 — Reproducible checks and CI

Date: 2026-11-24. Branch: feat/ci-checks. Base: 0adc98e.
Local checks ran against the implementation working tree; the PR records the
reviewed commit and actual hosted Actions result separately.

## Environment

macOS arm64, Docker Engine 29.9.3 / Compose 5.7.0. Pinned Go 1.27.3 and Node
24.22.0 tooling run in Linux containers; PostGIS 18/3.6 runs as linux/amd64.
Mobile: JBR 25.0.4, Gradle 9.5.0, AGP 9.3.1, Android platform 37.0 rev2,
Xcode 27.2 (27B52), iPhone 18 Pro iOS 27.2 simulator.
No external provider keys, real accounts, real messages or payments were used.

## Local results

| Command | Result |
|---|---|
| `make lint` | PASS: Go formatting/vet/module checks, ShellCheck, actionlint and admin Biome lint/format |
| `make test-backend` | PASS: Go unit/handler packages; opt-in database probes are not counted here |
| `make contract-check` | PASS: 114 operations, 66 fixtures and 42 inline examples |
| `make sqlc-check` | PASS: committed bindings match generation in a temporary directory |
| `make admin-check` | PASS: TypeScript, Vite build and 2 staff UI tests in happy-dom |
| `make test-integration` | PASS: fresh/replayed/failed migrations and real mobile/staff authentication after the Go dependency update |
| `make secret-check` | PASS: redacted source snapshot scan, no leaks detected |
| `make dependency-check` | PASS after updating vulnerable Go libraries: no HIGH/CRITICAL findings in five manifest/lock types, including dev dependencies |
| `scripts/ci-mobile.sh` | PASS: 35 common host tests, debug APK, strict runtime locks and app/dependency lint; 9 existing warnings, one precise baseline |
| `scripts/ci-ios.sh` | PASS: unsigned simulator build and 38 tests, 0 skipped/errors |

The Docker integration command creates a separate project, random host ports,
an empty PostGIS volume and local Mailpit. It tests migration version coverage,
replay preserving schema/application timestamps, and atomic failure on another
empty database, then six mobile auth scenarios and the staff MFA/access/audit
scenario through the real API/admin proxy. The command removes only its own
containers, network and volumes on exit.

## Negative controls and findings

- Gitleaks rejected an untracked file with a synthetic token; its fully redacted
  output stayed local and the file was removed. No real credential was created.
- sqlc-check rejected a temporary change to a generated binding and did not
  overwrite it. The original file was restored afterward.
- Strict Gradle lock verification rejected a removed activity-compose entry in
  an isolated copy. Regeneration restored the lockfile byte for byte.
- Trivy initially failed with four HIGH advisories: CVE-2026-56854,
  CVE-2026-39821, CVE-2026-78661 and CVE-2026-78669. Updated x/net to 0.62.0;
  its compatible graph selects x/crypto 0.58.0, x/sync 0.24.0, x/sys 0.49.0 and
  x/text 0.43.0. Go itself remains 1.27.3. The full dependency scan then passed.
- Android lint exposed an existing Firebase notification-permission finding.
  A single relative-path baseline preserves the unconfigured SDK spike. The APK
  still omits POST_NOTIFICATIONS. Explicit includeSubdomains=false preserves
  the localhost-only debug policy. Other lint warnings remain visible.

## Hosted CI and review

[First hosted run](https://github.com/DmitryPostolenko/animal-sos/actions/runs/45338990823),
head 9898120: backend/contract/admin, PostGIS integration, scanners and iOS all
passed. The Android job failed during SDK setup because the action defaults to
the removed tools package, before the application build. Configure platform-tools
explicitly. [Second hosted run](https://github.com/DmitryPostolenko/animal-sos/actions/runs/45339781219),
head aa65f6a: all five jobs passed, including Android and iOS.
The iOS jobs used Xcode 27.2 on the standard arm64 runner and uploaded the Kotlin
test XML. Local results and a checked-in workflow alone are not a hosted CI pass.
The workflow uses standard ubuntu-24.04 and xcode-27 arm64 runners, pinned action
commits, read-only repository permissions, timeouts and seven-day test artifacts.
No paid runner or billing setting is provisioned or changed.

## Coverage and limits

The admin tests mock HTTP; real cookies, CSRF, TOTP and authorization are covered
by Docker integration. Native mobile tests are simulator/host evidence, not
physical-device, store, delivery or signed-release acceptance. The iOS check
runs common/iOS Kotlin tests and an unsigned host build; hosted XCTest/device
end-to-end authentication is not claimed.

Gitleaks scans current Git-visible source files, not Git history or ignored local
configuration. Trivy reads Go modules, npm lock, Python requirements, the locked
Android debug/release runtime graphs and SwiftPM Package.resolved. HIGH/CRITICAL
advisories and scanner/network errors block; lower severities and runtime image
OS packages are outside this gate. This is advisory matching, not proof of
exploitability or absence of vulnerabilities. Kotlin formatting is not enforced;
Go/admin formatting and Android lint are. Application toolchains remain pinned.
