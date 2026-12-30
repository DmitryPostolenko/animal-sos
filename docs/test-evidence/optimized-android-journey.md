# Android recovery and reassignment rehearsal

## Scope

This is a local check for step 4 of the [post-refactor audit](../post-refactor-audit.md#recommended-sequence-and-remaining-decisions).
Keep the [field checklist](../release/m0-checklist.md) separate. An optimized test
build has different trust roots and instrumentation dependencies from a signed
distribution candidate.

## Set up the isolated target

Start with the [local rehearsal](../runbooks/private-pilot.md#local-docker-rehearsal).
Use only synthetic versions and an empty disposable PostGIS database. Include
both [receipt truncation](../../infra/compose.pilot-journey.yaml) and
[local photo processing](../../infra/compose.pilot-photos.yaml) with the media
profile. Start the API, worker, Mailpit, rehearsal TLS proxy and media services.
Seed and enable the single DEMO region as in the
[existing journey](asos-040-android-pilot-case-journey.md#reproduce-locally).
Check that reporting and media are on. Disable push and external providers.

Keep the backend network internal and publish only three loopback TLS listeners
from the rehearsal gateway and media store. The API uses port 18443, read-only
Mailpit uses 18444 and photo upload uses 19443. Check the API policy versions,
the two different test roots, and denial of the operator and readiness routes.
Use a fresh API 36 Play ARM64 emulator with English (US), no accounts and no
photos. Restrict its network to those listeners and local emulator control.
Verify the exact emulator serial and AVD before installation or cleanup.

## Build and installation

Prepare two disposable copies. Use the same synthetic policies, keyless map
style and test API origin for both. In the first one use the ordinary release
sources. Sign locally with a short-lived test key. Verify rejection of the
private root on the emulator before installing the second copy. This check
uses the TLS handshake from [PilotPoliciesTest](../../mobile/androidApp/src/androidTest/kotlin/dev/animalsos/spike/PilotPoliciesTest.kt)
in an Android instrumentation class with no dependency on Compose.

For the second copy use the [photo preparation helper](../../scripts/prepare-pilot-photo-rehearsal.py)
and both test roots. Configure only this copy with the release test build type
and a disposable signing configuration shared by the app and test APK.
Run `:androidApp:assembleRelease` and `:androidApp:assembleReleaseAndroidTest`
in the same build. Check both R8 tasks, both mappings, package IDs and signatures.
An older debug test APK can reference eliminated or renamed library members.

### Test-only library boundary

The local build used AGP 9.3.1 and R8 9.3.16. In the scratch application module
set `android.testBuildType = "release"` and select the disposable signer for
the release build type. Do not copy these settings into a distribution build.
The stock rules are sufficient for the application but can remove methods
used exclusively by instrumentation. Pairing alone did not solve this.

- Collect the class inputs for `minifyReleaseAndroidTestWithR8` as the source
  and `minifyReleaseWithR8` as the target, with the release boot and reference
  classpaths as libraries. Package directory inputs as jars for analysis.
- Inspect Build Tools 37.0.0 TraceReferences output for exact references
  from instrumentation to the shared AndroidX, Kotlin, coroutines, Guava
  and injection libraries. This diagnostic reported unresolved references
  in dependency code, including optional JVM test frameworks and inherited
  methods. It was a source of candidate rules only. It did not pass as a
  dependency check.
- Include callbacks implemented by test code. Match each virtual method
  by name and JVM descriptor against its superclasses and interfaces in
  the target. For example, the test dispatcher needs the original
  `MainDispatcherFactory.createDispatcher(java.util.List)` signature.
- In the scratch application's `src/release/keepRules/` only, retain the
  exact referenced library classes and members. Allow class obfuscation for
  non-enum types, with a matching `-keepclassmembers` entry for the referenced
  methods and fields. Renaming a Kotlin default method independently caused
  a missing method in the runner. Freezing library class names also broke
  access to a package-private superclass. Use no package wildcards, application
  rules or warning suppression. The local inventories had 365 directly
  referenced types and 34 types with callbacks, with overlap. Re-evaluate the
  inputs after dependency changes.
- Rebuild both APKs together. Verify that only the test build can connect to
  the local roots. Keep the matching mapping and private fixture files outside
  the repository history. The scratch fixtures are specific to this toolchain.

## Scenario

Use the [opt-in test](../../mobile/androidApp/src/androidTest/kotlin/dev/animalsos/spike/PilotCaseJourneyTest.kt).
Both gallery and test flags are deliberate. Never pass them on a personal device.
Keep the private API and mail listeners reachable for the full run.

```sh
adb -s "$emulator_serial" shell am instrument -w \
  -e class 'dev.animalsos.spike.PilotCaseJourneyTest#recoversAndReassignsOneCase' \
  -e pilotOptimizedJourney true -e pilotEmptyDemoGallery true \
  -e pilotPolicyMailpitPort 18444 \
  dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

1. On `PUBLISHED`, retain the synthetic case ID locally. The first successful
   creation response was interrupted. The retry must show the same report.
2. On `AWAITING_APPROVAL`, have a scoped synthetic moderator with fresh MFA
   approve only the single ready, pending, non-graphic photo for that assigned
   case through `POST /api/v1/admin/media/{id}/decision`. Use the existing
   [moderation procedure](asos-045-android-photo-moderation.md) within 75 seconds.
3. At `PHOTO_RENDERED`, confirm that both author and volunteer can see one
   photo through `mobile_case_media`. At `MESSAGE_RECOVERED`, the volunteer
   has manually retried after the interrupted send receipt.
4. At `BLOCKED`, verify the author block, open status, no active assignment,
   no first-volunteer match or assignment grant, and no photo returned for
   that volunteer. The author still sees the photo. The UI checks the private
   offer list and then the public card at `PUBLIC_ONLY`. The latter alone
   cannot establish server-side access revocation.
5. At `REASSIGNED`, check a different responder on the same case with an empty
   conversation. At `CLOSED`, check the concrete outcome, no active assignment
   and one creation and message despite both retries. Match every phase to
   the same ID. Record aggregate counts without message bodies, locations,
   OTPs, photo content, grants or personal information.

### Database checks

In a second terminal connect only to the same disposable PostGIS service.
Bind the one synthetic ID as the psql variable `target`. Run the following
at the corresponding markers. Discard a sample if the next transition has
already committed. Run the event and receipt counts after closure.

```sql
WITH first_assignment AS (
    SELECT id, responder_id FROM public.case_assignments
    WHERE case_id = :'target'::uuid ORDER BY started_at LIMIT 1
)
SELECT c.status,
       (SELECT count(*) FROM public.case_assignments
        WHERE case_id = c.id AND ended_at IS NULL) AS active,
       (SELECT count(*) FROM public.mobile_case_media(c.author_id, c.id)) AS owner_photos,
       (SELECT count(*) FROM public.mobile_case_media(a.responder_id, c.id)) AS first_photos,
       (SELECT count(*) FROM public.mobile_media_grants WHERE assignment_id = a.id) AS first_grants,
       (SELECT count(*) FROM public.responder_case_matches
        WHERE case_id = c.id AND responder_id = a.responder_id) AS first_matches,
       (SELECT count(*) FROM public.user_blocks
        WHERE blocker_id = c.author_id AND blocked_user_id = a.responder_id) AS blocks,
       (SELECT count(*) FROM public.case_messages
        WHERE case_id = c.id AND sender_id = a.responder_id) AS first_messages
FROM public.cases c CROSS JOIN first_assignment a
WHERE c.id = :'target'::uuid;

SELECT type, count(*) FROM public.case_events
WHERE case_id = :'target'::uuid GROUP BY type ORDER BY type;
SELECT operation, count(*) FROM public.idempotency_records
WHERE case_id = :'target'::uuid GROUP BY operation ORDER BY operation;
```

## Recorded result on 29 December 2026

The application sources were based on `e90f0ef`. The unmodified release client
rejected the test trust anchor. The second release used the scoped DNS, trust,
signing and test-only library settings described above. No new rule referenced
project classes. The stock and instrumented application APKs contained one DEX
each, 4,888,364 and 5,285,520 uncompressed bytes respectively. The APKs and
mappings differ. Only the instrumented build ran the full local journey.

The first attempts failed during runner setup before publication. After
resolving the test library boundary, the API 36 run reached all eight phases
in order and the runner reported one passing test. The step-up and photo
decision used the regional staff API with a synthetic moderator. The mobile
client rendered the approved photo. The following counts are direct reads
from the isolated PostGIS database.

| Phase | Status | Active assignments | Author photos | First volunteer photos | First volunteer matches | Author blocks | Messages |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Photo opened | accepted | 1 | 1 | 1 | 1 | 0 | 0 |
| Blocked | open | 0 | 1 | 0 | 0 | 1 | 1 |
| First volunteer signed back in | open | 0 | 1 | 0 | 0 | 1 | 1 |
| Replacement accepted | accepted | 1 | 1 | 0 | 0 | 1 | 1 |
| Closed | completed | 0 | 1 | 0 | 0 | 1 | 1 |

The author had one case. There was one creation event, one message event,
two assignments to distinct responders, one release event and one completion.
The idempotency ledger contained one create receipt, one message receipt and
two claim receipts. Both assignments ended. The outcome was
`assistance_provided`. The original volunteer had no assignment-bound grant
after the block. The test did not try to fetch an already issued signed
address or measure its expiry.

After closure, the rehearsal stopped the synthetic app and expired the
replacement volunteer's current access session in the disposable fixture.
A cold start with no new sign-in produced one consumed session, one current
session and one refresh replay receipt. No refresh credential was inspected.

The unmodified Gradle configuration also passed `:androidApp:assembleDebugAndroidTest`
and `:androidApp:lintDebug`. The temporary emulator, signer and Compose resources
were removed. No private roots, test library rules or generated artifacts ship
in the application. This does not certify external delivery, an approved
candidate, physical devices or a store build.
