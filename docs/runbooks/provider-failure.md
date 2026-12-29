# Service and provider incidents

Use the Compose project and environment file for the affected deployment.
Record the service, time window, request IDs, route templates, status classes
and queue counts. Keep message content, provider credentials, signed URLs,
precise locations and account details out of incident records.

## API, database and worker

Check container health and internal readiness using the API and worker
healthcheck commands. The API's `/healthz` indicates that the process can
answer. Its `/readyz` requires both the database and worker. Check the
components independently before restarting anything. The public gateway
excludes both health endpoints, so use internal access for those checks.

The authorized Staff Operations summary shows due notification delivery jobs
and the age of the oldest one in the selected region or staff scope. A valid
internal probe response, even a `503`, is evidence that the API process
answered. Report database/worker readiness and delivery backlog separately.
An advisory warning starts at **20 due jobs or 60 seconds overdue**. This
counts work ready for processing or retry, including expired leases eligible
for pickup. Future jobs, work under an active lease and terminal jobs are
not due. The warning does not guarantee provider delivery or change any
readiness response. The internal lag p95 objective below is a separate measure.
Validate the warning thresholds and operator response under the approved pilot
profile before making a readiness policy change.

| Symptom | Action | Recovery check |
| --- | --- | --- |
| API does not answer | Confirm the proxy route, API process, recent release and resource limits. Roll back the API image and matching configuration when the release is the cause. Retain the current database and volumes. | Check internal readiness and public config, list and contact endpoints. Use a synthetic account for a private flow in staging. |
| Database unavailable | Check process health, volume availability, disk space and connection saturation. Preserve the primary volume and identify the outage before restarting. If data was lost, use the isolated recovery procedure. | Verify migrations and PostGIS readiness. Compare the expected live state and queue counts before reattaching traffic. |
| Worker unavailable or lag increasing | Check DB pool and outbox lag, retrying and failed counts, oldest unassigned dispatch and worker process health. Restore connectivity and run one worker first. Let expired leases be recovered by normal processing. | Verify a persisted work item is delivered and that the queue drains. Use the staff failure queue to requeue only a current, authorized item after reviewing access, expiry and attempt history. |

Expect a client retry after an ambiguous response to reuse the same request
IDs. Avoid manually duplicating a report, assignment or notification. Escalate
sustained read p95 at 700 ms or above, create or claim p95 at 1 s or above,
or internal lag p95 at 10 s or above. Capture the sample size, status mix, queue
backlog and CPU, RAM and network counters when comparing to the pilot profile.
Check disk headroom and alert if the latest independent backup is older than
24 hours. Treat these as pilot thresholds and verify them in the actual hosted
environment. See [deployment](deployment.md) and [isolated recovery](backup-restore.md).

## Stalled case follow-up

Open the stalled task and check the case version, current assignment and
participant channels. A reminder asks about continued involvement. Contact
asks about a need for assistance and requires a fresh second factor. Choose
one template per participant. The reason is for internal audit only.
Do not enter participant data in it.

Posted means stored in the private inbox. Refresh the case to see any
replies. Check requests for help before resolving the task. The prompt needs
a compatible app and connectivity. Push availability has no bearing on it.
When no channel or no reply is available, retain the task and ask the duty
operator to assess a handoff. Do not use the volunteer verification contact.
After an uncertain write, retry that same request. If the task or access
has changed, reopen the case and use only currently available actions.

## Provider failures and cost controls

Track usage for the affected environment. Configure owner alerts at 50%, 80%
and 100% of the approved map budget and record internal API traffic and
provider usage independently. Confirm scope, limit and owner before changing
a quota. The base deployment leaves geocoding and both support flags off.

Optional [geocoding configuration](#optional-address-lookup) requires written
provider permission covering the proxy and intended use, and a separate
deployment decision.

| Dependency | Degraded operation | Recovery check |
| --- | --- | --- |
| SMTP | New email proofs may receive `PROVIDER_UNAVAILABLE`. Respect the resend window and rate limits. Keep public case and contact reads available and avoid invalidating working sessions merely because delivery is down. | Check implicit TLS, sender and provider credential through the approved environment. Verify delivery with an authorized test recipient and record only the outcome. |
| Push | If necessary, recreate the worker with the base configuration and without the push overlay. Keep `ANIMAL_SOS_WORKER_DELIVERY_ENABLED=true` to preserve inbox and dispatch processing. Inspect push failure and retry aggregates. | Verify that the app can read the inbox, then verify configured delivery on authorized signed devices. Requeue only still-eligible, unexpired jobs. |
| Map tiles or geocoding | Keep list, region contacts and manual confirmation available. Preserve drafts and confirmed points. Leave geocoding disabled while diagnosing quota use, restrictions and billing alerts. | Verify manual reporting independently of tiles. Verify real tile access and attribution on authorized configured devices before reopening the provider gate. |
| Object storage | Keep reporting enabled for cases without photos. For a prolonged outage, pause the media worker and recreate the API without the media overlay, retaining the database and storage. In that mode media operations and views are unavailable. | Verify ownership, quarantine and immutable derivatives on the approved test bucket. Review pending uploads and cleanup before resuming media processing. |
| Store or catalog | Keep support disabled and allow SOS and coordination to continue. | Record sandbox recovery and ledger checks separately before any change to checkout. |

`ANIMAL_SOS_REPORTS_ENABLED=false` enables emergency read-only mode. New
reports, claims, chat messages, observations, lifecycle changes and photo
uploads pause. Existing cases and public reads remain available. Authorized
assignee release and follow preferences continue to work. Use the appropriate
provider overlay to limit auxiliary service cost while keeping reporting enabled. For a flag or overlay change, reconcile
the existing project with the intended Compose files and verify `/api/v1/config`
and the affected normal and degraded flows. Deployment changes require the
existing environment authorization.

## Abusive or sensitive content

Use the scoped staff queue for a report that contains private media or
sensitive content. Review the target and current grants in the tool, record a
controlled reason and verify that moderation hides only the intended target.
Keep raw material in the authorized system. If a provider or signing
credential was exposed, use [credential rotation](key-rotation.md). If a
privacy request is involved, follow [user deletion](user-deletion.md).

## Optional address lookup

The base stack is disabled. Under [MapTiler Cloud terms](https://www.maptiler.com/terms/cloud/),
server-proxied end-user requests require written provider approval (§6.1).
The terms also restrict uses in which failures can lead to death, personal
injury, or environmental or property damage (§7.6.4). Before enabling, obtain written
confirmation that optional, non-authoritative address suggestions in Animal
SOS are permitted for the intended use as well as written proxy approval.
The switch records an operator assertion, not provider permission itself. Do
not infer permission from a public mobile key or a standard subscription.
Confirm applicable attribution, user privacy disclosures, data handling and
budget/quotas before real traffic. Use a separate server key mounted as
`maptiler-geocoding-key`; inline values are not accepted. Keep it out of
source, telemetry and the mobile app.

The optional `infra/compose.prod.geocoding.yaml` overlay requires explicit
`ANIMAL_SOS_GEOCODING_ENABLED=true` and
`ANIMAL_SOS_MAPTILER_GEOCODING_AUTHORIZED=true` to activate with that key.
Only normal reporting mode uses the provider, and the public flag requires
at least one enabled region. The flag expresses configuration, not health.
A requested search sends address text, region bounds and language; a requested
reverse lookup sends the selected exact point and language. Neither sends an
account or case identifier, and the adapter does not log or cache queries or
results. Provider failure is sanitized; manually confirmed points and SOS
remain independent. Direct runtime integration and signed-device acceptance
were not verified by the synthetic checks.

If the provider must be disabled, set the geocoding switch to false in the
next authorized API rollout; leave manual location and case creation available.
