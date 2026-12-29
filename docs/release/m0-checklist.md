# M0 closed pilot checklist

**Pilot approval is open.** Reviewed on 2026-11-26 against source revision
`c63e6ab`. See [local acceptance evidence](../test-evidence/m0-acceptance.md)
and [specification §19.1](../specification.md#s19).

Every row needs evidence on the intended pilot build or environment where
specified. Role names designate who closes the gate. The pilot owner names the
people covering those roles before sign-off. Both support flags stay off for M0.

For the Android-first rollout and registration changes, see the
[pilot decisions](pilot-decisions.md). The gates below describe full M0.

See [ASOS-048](../test-evidence/asos-048-pilot-readiness.md) for follow-up
engineering evidence. Preserve the original baseline below until the
distribution artifact and hosted environment have been reviewed.

## Release gates

| Gate | Owner | Current evidence and required closeout |
| --- | --- | --- |
| Android and iOS complete the flow on physical devices | Mobile QA and release engineer | **Open.** Local development builds and device simulations cover parts of the flow. Supply physical devices and signed staging builds. Run reporter and responder journeys from sign-in and publication through assignment, private chat/photo access and outcome. Exercise TalkBack, VoiceOver, large text, camera/photo picker, GPS and push permissions, offline recovery from both a fresh guest state and a stored session, and stale push links. Record build IDs and device/OS pairs, including the agreed minimum OS coverage. |
| Critical access-control, race and data-loss defects are resolved | Backend owner and release QA | **Open for sign-off.** Local PostGIS evidence covers one winner among 20 claimants, idempotent retries, version conflicts, public-only lookup and revocation after release, block and deletion. The dependency scan passed locally. Verify the same sensitive flows against the staged configuration and signed apps. |
| Response, no-candidates and no-response paths are verified | Pilot operator and QA | **Open.** Local tests cover assignment, visibility holds, missed regional matching, voluntary release, no eligible responders, both response windows and private reminders with a participant reply. Exercise both staffed and unattended paths in staged devices and admin, including the fallback contacts and the absence of any promise of in-person response. |
| Real responder network and operator are ready | Pilot owner | **Open.** Name the responsible operator and backup, and confirm a roster of consenting responders with their coverage, capabilities, availability and onboarding status. Verify actual staff roles and MFA after test-environment setup. |
| Coverage, operating hours and contact directory are accurate | Pilot owner and regional operator | **Open.** Local PostGIS tests cover boundaries, disabled coverage and scoped contacts. Approve the boundary polygon, region name, time zone and operating hours. Have a human verify each public listing, permitted details and verification date. |
| Private photos, reporting, blocking and the moderation queue work | Moderation lead and QA | **Open.** Local tests cover private access, unsafe media, metadata removal, reporting and cross-region denial with an audit entry. Run authorized device uploads and operator moderation in staging with the private R2 bucket and verify no unauthorized URL, original media or restored access. |
| Account deletion and its published policy are approved | Privacy owner and backend QA | **Open.** Local deletion revokes sessions and devices, releases coordination and queues cleanup. The [isolated site rehearsal](../plans/completed/155-recovery-and-deletion.md) exercised consent, receipt, mail failure and denial of staff routes. Confirm the dedicated HTTPS host and monitored escalation channel. Approve policy text for identity verification, deadlines, retention exceptions and contact details. Verify deletion and escalation with staged mobile, web, email and private storage. |
| An independent backup can be restored | Infrastructure owner | **Open for hosted recovery.** The [encrypted local restore](../runbooks/backup-restore.md) verified grants, journal replay, private objects and restricted API and worker sessions with delivery off. Restore a backup from independent hosted storage, verify escrow and R2 reconciliation, test at representative size and record RPO/RTO and the current journal cutoff. |
| The signed release artifact is configured for the pilot | Release engineer and QA | **Open.** The [Android local checks](../test-evidence/android-pilot-local-readiness.md) cover HTTPS routing, AAB signing, emulator installation and offline updates. Provide the [pilot release inputs](../runbooks/android-pilot.md#inputs-for-the-first-distribution), then inspect and exercise the exact signed artifact. The iOS release and remaining provider and device evidence have separate gates. |
| Provider failures preserve the core case | Infrastructure owner and mobile QA | **Open.** Local tests cover Mailpit outage, manual map fallback, push denial/retry logic and the private local object store. Configure real MapTiler tiles, SMTP, FCM/APNs and R2 in authorized staging and exercise loss and recovery on both devices. Confirm the draft, core case and inbox remain available according to the contract. |

## Inputs from the pilot owner

1. Approve the pilot area and send the boundary as an agreed polygon or GeoJSON,
   the time zone and operating hours. Confirm which public contact details may
   be shown, who verified them and when they should be reverified.
2. Name the operator, backup and moderation owner. Confirm responder onboarding,
   capabilities, coverage and approved verification criteria. Share any
   personal roster through a private operational channel.
3. Identify the data controller and confirm the monitored support, privacy
   and moderation channels. Review the [four policy drafts](policy-drafts/README.md)
   and approve the final languages, public URLs, versions and retention terms.
4. Identify a staging host and DNS names for the API and admin. Authorize a gated
   staging drill and name the owner of independent encrypted backup storage and
   key escrow. Approve the test accounts and recipients for provider checks.
5. Arrange separate staging resources for MapTiler, SMTP, Firebase/APNs and
   private R2. Provide nonsecret project and bucket identifiers and secure
   secret references or configured file paths. Confirm the sending domain,
   provider and quota budget and account owners. Keep secret values out of
   chat and Git.
6. Arrange physical Android and iOS devices and authorized staging signing.
   Confirm the OS test matrix, including the current API 28 / iOS 16 target
   or an explicitly approved revision.

## Sign-off

The release engineer records the signed build IDs, source revision, staging
environment and all evidence links. The acceptance decision belongs to the
pilot owner after all gates close. Production deployment, invitations and
publication remain separate approvals.
