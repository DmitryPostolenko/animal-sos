# ASOS-048 — Pilot readiness review follow-up

12 December 2026 · Working tree based on `4932b7a` · Synthetic data only

[Review](../project-review.md) · [Plan](../plans/completed/045-pilot-readiness.md) ·
[Acceptance matrix](m0-acceptance.md) · [Release gates](../release/m0-checklist.md)

## What changed

The numbers correspond to the review of the baseline. A successful local
check is evidence for the named layer and configuration only.

| Finding | Change | Local evidence and remaining boundary |
| --- | --- | --- |
| 1. Reporter corrections | The owner can confirm a new manual destination, toggle presence separately and share or remove a number for the current assignment. The form resets on identity, assignment or version changes. | Shared tests cover wire requests, owner checks, stale state and retries. A foreground controller test observed a new destination, presence and contact, then revocation at successive polls without reopening. Docker exercises one versioned move, outbox failure rollback and public projection. See the Android section for participant views. |
| 2. Map source | A field build requires an explicit HTTPS MapTiler style. The isolated origin requires the intercepted rehearsal style. The list and manual input remain available independently. | Tested asset generation with synthetic documents and an inert style URL. The field fixture, missing style, HTTP style and external style for the isolated origin were rejected. Actual tiles, attribution, quotas and outages need the selected provider and device. |
| 3. Photo recovery | Failed and processing items have distinct states. Removal and replacement are explicit. A capacity error pauses uploads without listing hidden items. | Shared tests and the instrumented panel use synthetic projections and transfers. The quota fixture simulates a full, hidden set. It does not query or reveal the moderation queue. |
| 4. Discovery | Public points with overlapping tap targets offer a choice. Animal, situation, status and area apply to rows and pins together. | Shared tests cover zoom, same-cell hits, pagination, independent filter and area changes, superseded responses and isolation of the broad disk preview. |
| 5. Handoff | Staff with assignment access can select a candidate on the case. The paginated GET binds the cursor to the actor and case version. It returns only responder ID and display name. | Docker and admin tests exercise scope, the empty state, a late match, loss of eligibility before assignment and server revalidation. The client cannot authorize an assignment. |
| 6. Time | Local date, clock time, offset and elapsed age distinguish observation, update and refresh. UTC wire values remain unchanged. | Shared tests cover midnight, repeated and skipped hours in Sofia and different observation and update ages. Physical screen-reader review remains open. |
| 7. Retention | Each pass considers up to 16 overdue closures in separate transactions. Locked rows are skipped. The worker reports the count due and oldest overdue age. | PostGIS checks exercise backlog, an overlapping reopen, recent and open cases and audit retention. Configure alert delivery on the deployment host after approving the retention policy. |
| 8. Write latency | Compose caps the API pool at four connections per process and respects lower maxima. The worker has an independent pool. | See the measurements below. The cap is configurable. Budget the combined pools on the actual host. |
| 9. Shared sign-in | The integration script checks the normal allowance before increasing it for unrelated scenarios. | One source made 29 initial requests and one resend. Request 31 returned 429 with a positive Retry-After. Aging only the synthetic address window restored sends and preserved the email limit. This measures requests, not successful logins by 29 people. |
| 10. Test boundaries | The reporter command has a narrow interface. Staff assignment tests share fixtures with the other workflows. | The reporter scenario starts at the app sign-in screen. The admin suite has 27 passing tests across two files. |

## Android

Build the shared host tests, lint, debug app and both instrumented test APKs
as described in the [testing standard](../standards/testing.md). Install the
matching APKs on a disposable emulator. Select one test at a time with
`adb -s <serial> shell am instrument -w -r -e class <class> <options> <package>/androidx.test.runner.AndroidJUnitRunner`.

| Test selector | Options and fixture |
| --- | --- |
| `animalsos.media.PilotReadinessTest` | Package `animalsos.shared.test`. Synthetic photo support and process-local time zone, font scale and locales. |
| `dev.animalsos.spike.PublicMapTest` | Package `dev.animalsos.spike.test`, `-e pilotPublicMapProbe true`. Two coincident cases and one separate case on a controlled style. |
| `dev.animalsos.spike.PilotCaseJourneyTest#reporterMovesTheSameCaseBeforeAndAfterClaim` | Same debug app test package, `-e pilotReporterEditProbe true`. Use a fresh local Docker database with the demo region, reports enabled, API on 18080 and Mailpit on 18025. |

The development seed inserts a disabled region. Enable only the demo row as
shown in [the publication fixture](asos-015-mobile-publication.md#L48). Check
that the local public configuration actually reports enabled submissions
before running the journey. Recreating the test database without this step
correctly left the consent control unavailable even with the API flag on.

On a clean Android 9 (API 28, ARM64) emulator the four panel and time
tests passed. The third synthetic photo moved from pending to failed, could
be removed and was replaced. At the hidden capacity limit the panel offered
a manual retry and performed no transfer. English and Bulgarian time labels
were visible at large font size in Europe/Sofia. The controlled style loaded,
a touch on the combined marker returned both cases and selecting the single
marker returned the third.

Both API 28 and API 36 passed the debug journey with ordinary email-code
limits. The fresh API 36 run used seven email challenges, three accounts
and one responder profile. The reporter
published one case, corrected the destination and changed presence. A
volunteer claimed it and saw the corrected location. The reporter changed
the destination again and shared a number. The volunteer saw both updates.
After the reporter removed the number the volunteer no longer saw it. A
third account saw the public view without the destination or owner controls.
The journey switched accounts on one emulator. Continuous observation on
one open participant screen was tested separately with the shared controller.

The database check on each emulator run found one accepted case at version seven, two
location events, one assignment, three other updates and a single location
notice for the assigned move. Presence was set. Both the private phone and
the active assignment's sharing flag were clear. The notice is a queued
event, with no external push delivery claimed.

Earlier attempts stalled on an owner read and after a sign-in cooldown.
The Android API client now retires idle connections after 20 seconds, before
the Go server's 30-second idle limit. Automatic replay stays off. The test
waits for a new Mailpit message per login and uses normal rate limiting.
The subsequent full run passed. The original timeouts alone cannot identify
a particular failed connection.

An earlier API 36 emulator experienced system process stalls. One activity
timed out while closing and Android killed the app during map test startup.
Those attempts are excluded from the passing results. A clean API 36
ARM64 emulator passed all four panel and time tests and the native style
and marker check with the final APKs.

## Operating limits

The load scripts use disposable PostGIS with two CPUs and a one-CPU API.
The intensive profile issues 40 reads and ten writes per second for 30 seconds.
The p95 thresholds are 700 ms for reads, 1,000 ms for writes and 10,000 ms
for observed outbox completion and last inbox insertion.

An exploratory run with the original connection settings and statement
statistics enabled measured p95 of 1,002 ms for reads, 1,114 ms for creates
and 1,387 ms for claims. Forcing generic plans did not solve the write
latency problem. One trial produced HTTP errors. Another with JIT disabled
still measured 1,251 ms for creates and 2,210 ms for claims. Keeping normal
planning and limiting API concurrency to four connections measured 312,
528 and 420 ms respectively. These comparisons are specific to this machine.

### Final configuration

Both `scripts/pilot-load.sh stress` and `scripts/pilot-load.sh foreground`
passed on the final Compose defaults. Each ran separately with 50 clients,
10,000 cases, 1,000 open cases and 500 responder profiles. Neither run used
the exploratory planner override or the profiling extension.

| Profile | Read p95 | Create p95 | Claim p95 | Outbox observed p95 | Last inbox insert p95 |
| --- | ---: | ---: | ---: | ---: | ---: |
| Intensive | 520.900 ms | 627.574 ms | 704.994 ms | 1,679.489 ms | 1,561.585 ms |
| Foreground | 89.869 ms | 97.099 ms | 83.980 ms | 1,284.666 ms | 1,136.277 ms |

There were 1,200 intensive reads and 170 foreground reads, including 120 chat
polls at p95 of 92.142 ms. Each profile checked 150 creates, 150 claims,
300 outbox completions and 7,500 inbox entries. Each contention probe produced
one winner, 19 conflicts, one active award and no private grant after release.
The load generator scheduled ten writes per second. Completion times varied
across one-second intervals. This does not establish sustained capacity on a
different host or justify increasing the pilot group size.

## Reproduction and limits

- The Docker host had no free automatic address pool. Temporary Compose
  overlays assigned isolated subnets. On an early run the one-second lock observation in the claim test
  expired during a busy emulator session. It passed unchanged with the
  emulator off. A later build lost its connection to Docker. The next run
  reused the same local images and a disposable Go build cache. The overlays did not alter application logic or test deadlines.
- Local checks used Docker for Go, PostGIS, Mailpit, admin and contract tests.
  The integration suites completed 18 Go invocations with 44 passing top-level
  tests and no skips. The suites include concurrent claims, operator response,
  private media, worker recovery and replay of deletion records.
  OpenAPI validation covered 119 operations, 69 fixtures and 46 inline examples.
  Both Compose configurations, ShellCheck and workflow lint passed locally.
  No GitHub Actions were dispatched.
- Offline Gradle checks passed 154 Android host tests with no skips, dependency
  lock verification, Android lint, debug assembly and iOS simulator compilation
  of shared code. The unsigned release APK contained the isolated API origin,
  rehearsal style, three matching revisions and all 12 synthetic documents.
  The two UI locales have 537 matching keys and format arguments.
  The four draft editions each retain the same 13 unresolved fields.
- [Deployment](../runbooks/deployment.md#capacity-and-retention) and
  [private ingress](../runbooks/private-pilot.md) describe pool sizing,
  alert thresholds and staggered arrival. Verify the actual proxy address,
  mail delivery, chat load, fan-out, locks, delivery lag and retention alarms
  on staging before invitations. No live provider, hosted operation, policy
  approval, paid resource, signing or distribution was used for this work.
