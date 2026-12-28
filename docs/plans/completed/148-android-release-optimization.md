# 148: Optimize Android release builds

Status: Completed

## Purpose / Big Picture
Reduce shipped Android bytecode and resources while preserving offline use and the existing pilot gates.

## Non-Goals / Out of Scope
No debug or iOS changes, version bump, production signing, provider access, deployment, distribution or store operations.

## Progress
- [x] 2026-12-28: Inspect the release host, dependency versions and pilot asset requirements.
- [x] 2026-12-28: Measure the baseline and candidate with identical rehearsal inputs.
- [x] 2026-12-28: Exercise the optimized app offline and verify the release restrictions.

## Surprises & Discoveries
The baseline contains D8 bytecode and no R8 statistics. Its DEX obfuscation heuristic is a separate estimate. The optimized bundle includes a mapping matching the local file byte for byte.

## Decision Log
- 2026-12-28: Use the AGP 9.3.1 release optimization switch for code and resources. The builds and offline checks required no additional keep rules or warning suppressions.
- 2026-12-28: Use the keyless rehearsal origin and synthetic policies so both variants have identical inputs without enabling field services.

## Outcomes & Retrospective
The release build runs R8 9.3.16 in full mode. The analyzer reported optimized resources and an exact DEX checksum match. Sizes are local file and uncompressed DEX bytes, not Play download estimates.

| Measurement | Baseline | Optimized |
| --- | ---: | ---: |
| Unsigned AAB | 31,770,347 | 26,915,578 |
| DEX bytes | 32,617,968 | 4,856,288 |
| DEX files | 3 | 1 |
| Unsigned APK | 77,562,863 | 49,664,664 |
| R8 shrinking | unavailable | 90.63% |
| R8 optimization | unavailable | 90.01% |
| R8 obfuscation | unavailable | 90.67% |
| Mapping bytes | absent | 57,194,960 |

## Context and Orientation
The application in `mobile/androidApp` consumes the shared KMP module. The version catalog pins AGP 9.3.1. The release host requires generated policies and an HTTPS origin even for a local bundle.

## Architecture
Enable optimization on the release build type in `mobile/androidApp/build.gradle.kts`. Retain the existing asset generator and runtime locks.

## Plan of Work
Measure the current bundle, enable R8 on release only, then compare and smoke-test the release APK.

## Concrete Steps
1. At the baseline and with the release switch enabled, use JDK 25 and the same synthetic four-language directory described in [the pilot runbook](../../runbooks/android-pilot.md).

   ```sh
   scripts/with-mobile-env.sh mobile/gradlew -p mobile --max-workers=2 --offline \
     -PanimalSosPilotApiOrigin=https://api.animalsos.test:18443 \
     -PanimalSosPilotMapStyle=rehearsal -PanimalSosPilotPolicyDir="$policy_dir" \
     :androidApp:bundleRelease :androidApp:assembleRelease
   android --no-metrics analyze --analysis=optimization --format=json "$bundle"
   ```

2. Save each output before rebuilding. Sum the uncompressed DEX entries, check the bundled mapping against the release output and compare the manifest settings and hashes of the 13 pilot assets.
3. Sign separate APK copies with the same disposable local key. Start the baseline on an offline API 28 arm64 emulator, save a guest draft, seed a synthetic public snapshot in Room and install the optimized copy over it.

## Validation and Acceptance
The upgrade restored the draft and cached case with the offline notice. The local terms opened. A draft edit survived process restart. An extra field in the cached JSON caused the app to clear the invalid snapshot and retain the draft. SQLite integrity passed. Package, version, permissions, backup and cleartext restrictions and pilot asset bytes matched.
`:androidApp:generateReleasePilotAssets` rejected both a missing origin and the rehearsal map with a field origin.

## Risks and Mitigations
Reflection and native integrations require testing on the exact candidate. Keep the matching mapping for crash retracing. Physical devices, online providers, production signing and store delivery remain unverified.

## Idempotence and Recovery
Repeat the comparison with the same inputs. Revert the release optimization block and rebuild to roll back.

## Interfaces and Dependencies
No new dependencies, permissions, service contracts or schema changes. Pilot requirements remain independent of this build change.

## Artifacts and Notes
Base `e7ba861da3a843a3747008e5164ae5e340457786` in a clean checkout. Only the release switch changed the candidate build inputs. Keep the local measurements, test binaries and mapping in ignored private storage outside the checkout used for the build.
