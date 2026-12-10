# ASOS-028 account deletion and retention

Verified 2026-11-25 and 2026-11-26 using synthetic accounts and disposable
Docker databases and media storage. The full `make test-integration` suite
passed with separate core, media and deletion stacks. The deletion stack
starts with its own rate-limit counters and clones the recovery database
before opening API connections.

- Fresh migration, replay and forced rollback passed for versions 0020 and
  0021. Docker verified Go tests, formatting and vet, generated SQL, OpenAPI
  and shell checks.
- Real PostgreSQL and Mailpit exercised mobile and web proofs, shared send
  limits, expiry, incorrect attempts, concurrent confirmation, immediate
  session revocation and a rollback when the journal is unavailable.
- Staff checks exercised regional job isolation, global role enforcement,
  fresh MFA, a version conflict, idempotent confirmation, audit, and the
  operator handoff for an active assignment. The marked case returned a
  minimal staff projection. The Compose worker anonymized a synthetic
  account accepted through the API.
- The cleanup test exercised retry backoff, concurrent job acquisition,
  closed-case and audit retention boundaries, and physical removal of late
  media writes. It preserved unrelated cases and waited for the associated
  object cleanup records before completing.
- On an isolated copy of an older populated database, two replays preserved
  job IDs and deadlines, applied account, case, contact and access removals,
  and rejected corrupt and inconsistent records.
- The unchanged mobile clients passed 121 shared Android tests, build and
  lint and 125 shared iOS tests and simulator build. The tests exercise
  account deletion, clearing local credentials and drafts, and stale actions.
- The staff and public web builds passed 21 UI tests. A proxy smoke test
  exercised the public page and credential-stripping routes.

Independent backup and journal completeness, measured RPO/RTO, and the
signed-device and policy checks remain pilot gates.

## Android volunteer deletes an account with an active assignment

On 2026-12-10 an Android API 36 emulator ran the rehearsal release from
application source `805e67a` against local HTTPS, Mailpit and Docker PostGIS.
Both phases passed separately in Bulgarian and English with a fresh pair
of accounts for each locale. The cleanup worker stayed enabled throughout.

- A reporter published an ordinary case. A different account registered as
  a volunteer and accepted it. The next Android invocation restored the
  volunteer's session and opened the same active assignment with its private
  description and exact point.
- The volunteer requested deletion from account settings. Confirmation was
  disabled with an empty code. The app accepted a fresh deletion code from
  Mailpit, displayed a cleanup deadline, then showed the guest view of My
  Cases. Private details and the accepted-case list were no longer available
  on that screen.
- A second, independently signed-in client read the volunteer's profile
  before deletion. After the request, that same client's profile read and
  refresh both returned HTTP 401 while the credentials were still within
  their original validity periods. The deletion journal recorded revocation
  of both previously active mobile session families.
- The volunteer's cleanup job completed. The worker anonymized the account
  and removed its responder profile. The reporter's case remained open and
  readable through the public API, with zero active assignments. A synthetic
  regional moderator used email and TOTP to sign in. The staff queue returned
  the open handoff task for the exact case and dispatch generation.

In each completed run, the API accepted one mobile deletion challenge and one
confirmation (HTTP 202). PostgreSQL recorded the consumed proof, the release
at request time and the cleanup job moving from requested to completed. One
earlier English setup attempt timed out during location confirmation, before
publication. The fresh run passed with the same APK.

The separate Docker run passed `TestDeletionAuthIntegration`,
`TestDeletionReadProjections`, `TestStaffDeletionIntegration`,
`TestDeletionCleanupIntegration` and `TestDeletionWorkerCompose`. The Android
fixtures contained no media. Hosted object cleanup, hosted email, approved
policy wording and physical-device acceptance remain pilot gates.

### Repeat the Android check

Start a fresh [Docker pilot rehearsal](../runbooks/private-pilot.md#local-docker-rehearsal)
with reporting, the seeded pilot region and the cleanup worker enabled. Install
the [Android rehearsal release and its instrumentation APK](asos-040-android-pilot-case-journey.md#reproduce-locally)
on a dedicated API 36 emulator. Start with fresh app data for each locale.
Keep the app data between the two phases of a single run.

```sh
probe() {
  method=$1
  shift
  adb -s "$emulator_serial" shell am instrument -w \
    -e class "dev.animalsos.spike.PilotCaseJourneyTest#$method" \
    -e pilotDeletionProbe true -e pilotPolicyMailpitPort 18444 "$@" \
    dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
}
probe preparesAnActiveVolunteerForAccountDeletion
```

Use the emitted `PILOT_DELETION_CASE` as `case_id` in the shell and in psql.
Before deletion, capture the current assignment and volunteer in the same
psql session that will perform the final read. The worker removes their
association during cleanup.

```sql
SELECT a.id AS assignment_id, a.responder_id AS volunteer_id
FROM public.case_assignments a JOIN public.cases c ON c.id = a.case_id
WHERE c.id = :'case_id'::uuid AND c.status = 'accepted' AND a.ended_at IS NULL
  AND a.responder_id <> c.author_id
\gset
```

For the second-session check, sign in independently as the synthetic volunteer
`demo-deletion-volunteer-<case_id>@example.invalid` using the local email
challenge. Verify `GET /api/v1/me` succeeds. Keep that session in memory
while the emulator uses its original session to request and confirm deletion.

```sh
probe deletesTheSignedInVolunteerWithAnActiveAssignment -e pilotDeletionCase "$case_id"
```

Require `OK (1 test)` from both phases. With the independent session, repeat
the profile read and attempt a refresh. Both requests must return HTTP 401.
After the cleanup worker finishes, run the following in the same psql session.
Expect one row with case status `open`, cleanup status `completed` and an open
handoff. A regional moderator can match the case and task IDs in the staff
queue filtered to open `assignment_handoff` tasks in that region.

```sql
SELECT c.status AS case_status, j.status AS cleanup_status,
       t.id AS task_id, t.resolved_at IS NULL AS handoff_open
FROM public.deletion_jobs j
JOIN public.case_assignments a ON a.id = :'assignment_id'::uuid AND a.ended_at = j.requested_at
JOIN public.cases c ON c.id = a.case_id AND c.id = :'case_id'::uuid
JOIN public.case_events e ON e.case_id = c.id AND e.assignment_id = a.id
    AND e.type = 'assignment_released' AND e.created_at = j.requested_at
JOIN public.outbox_jobs d ON d.event_id = e.id AND d.kind = 'evaluate_case_dispatch'
JOIN public.operator_tasks t ON t.case_id = c.id AND t.region_id = c.region_id
    AND t.kind = 'assignment_handoff' AND t.dispatch_generation = d.dispatch_generation
WHERE j.account_id = :'volunteer_id'::uuid AND a.responder_id IS NULL
    AND NOT EXISTS (SELECT FROM public.case_assignments WHERE case_id = c.id AND ended_at IS NULL);
```
