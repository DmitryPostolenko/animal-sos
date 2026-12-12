# ASOS-033 — Pilot workload and recovery evidence

Local checks on 2026-11-26 used synthetic fixtures from the ASOS-033 working
tree on base `711450c`. Docker Engine 29.9.3 and Compose 5.7.1 ran on a macOS
arm64 host. The Linux arm64 Docker VM had 10 vCPUs and 8,214,786,048 bytes of
memory. The pinned PostgreSQL 18 / PostGIS 3.6 image ran as linux/amd64.
The benchmark and failure drills run separately on private Docker networks
with no published ports or external provider credentials.

## Pilot workload

The initial run with the intensive read mix exposed PostgreSQL statement
cancellations, including 31 failed claim requests. The private case projection
built roughly 500,000 intermediate rows for a single case. Per-query
`EXPLAIN ANALYZE` on the synthetic database also found the expanded responder
match in dispatch delivery, participant delivery and inbox projection.
Case, chat and dispatch queries now bind the known IDs. Migration 0022
keeps inbox and participant eligibility checks correlated to their current row.
These changes preserve the original authorization predicates.

### Intensive read stress

Run `scripts/pilot-load.sh stress` to select the intensive profile. A cold run
after the case and notification query changes completed all its HTTP requests.
It scheduled 40 reads and 10 writes per second for 30 seconds, including five
creates and five claims per second. It reached 10 or more completed writes in
28 one-second buckets. The initial backlog caused a maximum of 18 completions
in one bucket. PostgreSQL reached 198.09% sampled CPU under its two-CPU limit.

| Signal | Samples | p95 | Target | Result |
| --- | ---: | ---: | ---: | --- |
| Read | 1,200 | 671.016 ms | <700 ms | Pass |
| Create | 150 | 1,171.803 ms | <1 s | Exceeded |
| Claim | 150 | 1,081.285 ms | <1 s | Exceeded |
| Outbox completion observed | 300 | 1,627.027 ms | <10 s | Pass |
| Last inbox insert | 300 | 1,467.704 ms | <10 s | Pass |

This run produced 7,500 inbox rows. The write latency at this read rate
exceeded the target and remains a capacity limit of the measured environment.

Sampled resource peaks and network deltas across 18 Docker snapshots:

| Service | Max CPU | Max RAM | RX | TX |
| --- | ---: | ---: | ---: | ---: |
| API | 10.22% | 15.98 MiB | 12.596 MB | 7.724 MB |
| Worker | 3.15% | 11.50 MiB | 0.316 MB | 0.474 MB |
| PostGIS | 198.09% | 434.70 MiB | 3.571 MB | 12.342 MB |
| Mailpit | 1.84% | 13.00 MiB | 0.000 MB | 0.000 MB |

### Pilot polling profile

`make test-pilot-load` passed from a fresh database. It started with 10,000
cases, including 1,000 open and 20 assigned chat cases, and 500 responder
profiles. The 50 clients used disposable, preprovisioned sessions. Over a
30-second schedule (29.955 seconds of HTTP activity), they started and
completed five creates and five claims in each one-second bucket. Twenty
clients polled active chats every five seconds, twenty read public details
every 15 seconds, and ten read the recent list every 30 seconds. Chat returned
20 initial pages with one message each and 100 incremental empty pages.

| Signal | Samples | p95 | Target |
| --- | ---: | ---: | ---: |
| Read | 170 | 15.453 ms | <700 ms |
| Create | 150 | 28.935 ms | <1 s |
| Claim | 150 | 39.812 ms | <1 s |
| Outbox completion observed | 300 | 1,248.249 ms | <10 s |
| Last inbox insert | 300 | 1,051.114 ms | <10 s |

All five signals passed. The probe observed all 300 outbox completions at
250 ms polling intervals and checked all 7,500 resulting inbox entries, with
49 scoped dispatch recipients per publication and one per assignment.

A separate post-load race sent 20 eligible claims to one case. One succeeded,
19 returned `CASE_ALREADY_ASSIGNED`, and PostgreSQL recorded one active
assignment and one assignment event. A guest saw the public projection
before the race. While assigned, the winner could read the exact point and
private landmark, and a different responder still saw the approximate point.
After release, the former assignee saw only the eligible responder projection.

Resources are sampled maxima across 18 Docker snapshots and network deltas
during the load interval. CPU is expressed as a percentage of one core. The
API and worker each had one CPU and 256 MiB, and PostGIS had two CPUs and
768 MiB. The test did not use the public TLS proxy.

| Service | Max CPU | Max RAM | RX | TX |
| --- | ---: | ---: | ---: | ---: |
| API | 4.16% | 12.81 MiB | 1.266 MB | 2.184 MB |
| Worker | 2.86% | 26.66 MiB | 0.315 MB | 0.481 MB |
| PostGIS | 112.03% | 333.70 MiB | 2.894 MB | 1.372 MB |
| Mailpit | 2.32% | 19.40 MiB | 0.000 MB | 0.000 MB |

## Dependency failures

`make test-pilot-failures` passed all eight phases.

| Phase | Observed behavior |
| --- | --- |
| Baseline | Published without a map lookup or photo; API and worker ready, public list, case and region/contact routes available. |
| Mailpit stopped | A valid challenge returned 503 `PROVIDER_UNAVAILABLE`. Liveness, readiness and public reads stayed available. |
| Mailpit restored | A fresh request returned 202, its local email arrived and its code verified successfully. |
| Worker stopped | API liveness and public reads held; readiness reported worker unavailable. Claim and chat writes succeeded. The probe used the production lease-claim function, then expired only the test message lease while the daemon was stopped. |
| Worker restored | Readiness returned. On attempt two, the worker recovered the abandoned lease and produced one inbox entry. |
| PostGIS stopped | Liveness held, readiness reported database unavailable and the public case list returned 503 `PROVIDER_UNAVAILABLE`. |
| PostGIS restored | API, worker and public reads recovered against the original volume. Requeuing the already committed job finished on attempt three with the same single inbox entry. |
| Budget and emergency flags | In normal mode, manual publication passed with map search, media and support off. Emergency mode exposed all five flags off. A fresh publication returned 403 `SERVICE_READ_ONLY` with no persistent writes. Media and support routes were unavailable, geocoding returned 503, and manual validation, public reads and follow/unfollow succeeded. |

The lease phase controls the timing of expiry on one synthetic row. It verifies
the real worker's recovery after an abandoned lease. SMTP uses only Mailpit.
No live FCM, R2, MapTiler or billing providers were exercised.

## Mobile polling

Existing shared-code tests on the Android host passed 30 scenarios across
`CaseBrowserControllerTest`, `CaseChatControllerTest` and
`CaseAssignmentControllerTest`. Tests covered list and detail visibility,
return to foreground, chat backoff, and loss of private state after access
revocation. The current foreground cadence is 30 seconds for the list,
15 seconds for active details and 5 seconds for chat. Detail and list retry
backoff is bounded by 120 seconds. Chat backoff is bounded by 60 seconds unless
the server requests a longer delay. The intensive synthetic profile is
independent of those client cadences.

```sh
scripts/with-mobile-env.sh mobile/gradlew -p mobile :composeApp:testAndroidHostTest --offline \
  --tests animalsos.cases.CaseBrowserControllerTest \
  --tests animalsos.cases.CaseChatControllerTest \
  --tests animalsos.responder.CaseAssignmentControllerTest
```

## Credential rotation

A disposable PostGIS instance ran the production role, versioned migration and
grant SQL. The original scoped runtime credential could read application
data. After changing the password, the replacement read the same table and
PostgreSQL rejected the old credential. Rerunning the migration and grant SQL
with the original initialization input did not restore the old credential.
Application key reencryption and live provider rotation need their own
authorized procedures. See [credential rotation](../runbooks/key-rotation.md).

## Backend verification

`make test-integration` passed with PostGIS, Mailpit and the local media
adapter. It covered migration replay and rollback, participant authorization,
assignment races, inbox retries, push job fencing, private media and deletion.
An independent upgrade check applied 0022 to a 0021 database and preserved
existing SELECT grants on both replaced views. After the final chat query
change, the focused chat, blocking and notification suites and all eight
failure phases passed again. Go tests and lint, sqlc drift, OpenAPI,
ShellCheck and the secret scan passed.

## Release limits

Measurements apply to this local stack, fixture distribution and run duration.
Hosted pilot capacity, provider behavior, cost and real device accessibility and
permissions remain open. The local drill uses Mailpit and disabled external
integrations. See [service incidents and thresholds](../runbooks/provider-failure.md)
and [mobile device evidence](m0-device-scenarios.md).

## Subsequent measurements

See [ASOS-048](asos-048-pilot-readiness.md) for a separate run with an API pool cap.
The earlier measurements above retain their original configuration and limits.
