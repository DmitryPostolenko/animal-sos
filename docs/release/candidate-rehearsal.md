# Candidate identity and recovery evidence

This runbook separates reproducible local evidence from an approved signed
candidate. It does not authorize deployment, provider traffic or installation
on a device. See [ASOS-078](../plans/active/075-release-candidate-rehearsal.md),
[deployment](../runbooks/deployment.md) and
[isolated recovery](../runbooks/backup-restore.md).

## One candidate record

Record these items together, and keep the manifest and its digest in the
release evidence location. Do not put environment file contents, recipient
details, credentials, keys or private object names in the record.

| Item | Record |
| --- | --- |
| Source and tests | Exact source revision, test report links and the environment/profile that ran them. If the declared source differs from the tested commit, verify the exact build inputs match rather than treating the commits as interchangeable. |
| Runtime images | Immutable API, worker and admin IDs or registry manifest digests. Local daemon IDs are not portable registry references. Use immutable dependencies and record the runtime image IDs the containers actually use. |
| PostgreSQL | Expected migration ledger version and digest of the exact ordered migration files. Distinguish verified entries from legacy-unverified history as in [ASOS-077](../plans/completed/074-migration-integrity-and-delivery-health.md). |
| Configuration | Revision/digest of the Compose and operator-approved nonsecret configuration inputs. Put operational secrets in their established secret store, not in the manifest. |
| Android artifact | Byte digest, version name/code and package identity. For a signed release, verify the artifact's actual signature and certificate fingerprint against independently approved identity, and inspect release routing/policy settings. A file name, digest alone, fixture, debug build or operator claim is not proof of release signing. |

Verify each artifact before use. Do not permit an image pull or build as a
fallback if the selected image is missing. Compare the actual running IDs
and ledger after startup with the record. Treat a local-only configuration
or APK fixture as rehearsal evidence, not as an input to distribution.

## Reproduce the local no-build check

Run the tool in a checkout of the candidate's clean runtime inputs. A tested
commit can differ from the checkout only if the tool confirms the runtime
inputs are identical. The listed images and pinned dependencies must already
exist on the local Docker daemon. The [recorded example](../test-evidence/asos-078-local-candidate.json)
is evidence from one daemon, not a portable deployment manifest. Start with `DOCKER_CONTEXT` and `DOCKER_HOST`
unset; the runner verifies the default context is a local Unix socket.

```sh
python3 -B scripts/release_candidate.py create \
  --tested-commit "$tested_commit" --api "$api_image" --worker "$worker_image" \
  --admin "$admin_image" --subnet "$unused_private_subnet" --apk "$demo_apk" \
  > "$candidate_manifest"
python3 -B scripts/release_candidate.py check "$candidate_manifest" \
  --sha256 "$retained_manifest_sha256" --apk "$demo_apk"
python3 -B scripts/release_candidate.py rehearse "$candidate_manifest" \
  --sha256 "$retained_manifest_sha256" --apk "$demo_apk"
```

Capture the digest emitted on stderr at creation in an independent evidence
record. Use that trusted expected digest when checking the manifest later.
For rehearsal only, the APK path can be a nonempty synthetic fixture ending
in `.apk`. The displayed package/version are declared by the source, not
extracted from or verified on a fixture. The runner cannot promote a record to
signed release evidence. It uses a free private IPv4 /24 without published
ports, and removes only its own Compose project and volumes.

## Recovery evidence has its own clock

Use `make test-restore` for the standalone local drill. On a Docker host
with an exhausted default address pool, select two previously checked, unused
private subnets via `ASOS_RESTORE_SOURCE_SUBNET` and `ASOS_RESTORE_TARGET_SUBNET`.

Before simulating loss, capture an independent encrypted backup, the approved
private-object copy with content digests, escrow inputs, and a journal cutoff
authenticated by the existing recovery tool. Record the independent digest
and outage cutoff. Then take the source off the recovery path. Use a fresh recovered
database and object store. Verify the archive and replay the exact journal before
reconciling authorized object generations. Keep expired, removed, blocked and
revoked objects inaccessible. An older authenticated cutoff is not evidence
of the final writer state at a later outage.

Verify that the recovered system has no source-host dependency and no way
to serve private objects if archive, cutoff or journal freshness is unknown.
Keep delivery off and ingress private while checking. Record failure cases,
observed RPO/RTO, and whether evidence is synthetic or hosted. Local opaque
fixture bytes validate the custody and access path, not real media ingestion
or R2 durability.

## Handoff for ASOS-079

For the prepared Android rollout, obtain approval for the exact signed build,
isolated pilot environment, provider scopes, and two physical phones before
running the journey. Use the [Android distribution inputs](../runbooks/android-pilot.md#inputs-for-the-first-distribution)
to specify build identity, origin and authorized signing. Record the device,
OS and role for each test. Record actual provider delivery, inbox navigation
and fresh access after release or revocation as separate observations. Use authorized synthetic cases and
recipients first. Do not use development credentials or a real rescue case to
fill an evidence gap.

Two Android phones do not give iOS evidence or full M0 sign-off. Retain open
gates in the [M0 checklist](m0-checklist.md) and record ASOS-079 separately
from existing local ASOS-029/034 checks. The pilot owner controls rollout
approval, and Play or public publication are separate decisions.
