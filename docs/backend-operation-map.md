# Backend operation map

Read this alongside [ADR 0006](adr/0006-module-contracts.md). Routes are
relative to their API group. Each row names a use case in the owning module
and one or more tests using in-memory collaborators. Some rows describe
shared steps reached through another operation in the same module. Integration tests
add transport, SQL, locking and isolation coverage. A route appears under the
module that executes its use case, even when another module registers it.

## Cases

[HTTP registration](../backend/internal/modules/cases/transport/http/routes.go)
binds the [commands](../backend/internal/modules/cases/application/command)
and [queries](../backend/internal/modules/cases/application/query).
Staff and deletion call the [case contract](../backend/internal/modules/cases/contract)
in the caller's transaction.

| Operation | Use case | Independent test |
|---|---|---|
| GET /cases | query.Search.List | TestPublicSearch, TestRadiusSnapshot |
| Decide the fenced response deadline | command.EvaluateResponseDeadline | TestEvaluateResponseDeadline |
| Record an empty fenced dispatch | command.RecordEmptyDispatch | TestRecordEmptyDispatch |
| Record a fenced dispatch with candidates | command.RecordCandidateDispatch | TestRecordCandidateDispatch |
| GET /cases/possible-duplicates | query.Cases.Duplicates | TestPossibleDuplicates |
| GET /cases/:id | query.Cases.Detail | TestCaseAudience |
| GET /cases/:id/events | query.Cases.Events | TestTimelineAccess |
| GET /me/cases | query.Cases.List | TestScopedPages |
| GET /responder/cases | query.Cases.List | TestScopedPages |
| POST /cases | command.Publish.Execute | TestPublication, TestExecuteDiscardsFailedCommit |
| PATCH /cases/:id | command.Edit.Execute | TestEdit |
| POST /cases/:id/follow | command.FollowUp.Execute | TestFollowAndObserve |
| DELETE /cases/:id/follow | command.FollowUp.Execute | TestFollowAndObserve |
| POST /cases/:id/observations | command.FollowUp.Execute | TestFollowAndObserve |
| POST /cases/:id/claim | command.ChangeAssignment.Execute | TestAssignmentAndReplay, TestClaim |
| POST /cases/:id/release | command.ChangeAssignment.Execute | TestAssignmentAndReplay |
| POST /cases/:id/progress | command.Lifecycle.Execute | TestLifecycle, TestProgressOrdering |
| POST /cases/:id/complete | command.Lifecycle.Execute | TestLifecycle |
| POST /cases/:id/cancel | command.Lifecycle.Execute | TestLifecycle |
| POST /cases/:id/reopen-request | command.Lifecycle.Execute | TestLifecycle |
| POST /blocks | command.Block.Execute | TestBlock |
| DELETE /blocks/:user_id | command.Block.Execute | TestBlock |
| Appoint or replace a responder | command.Staff.Appoint | TestStaffAppointmentAndRevocation, TestReplacement |
| Transition a case as staff | command.Staff.Transition | TestStaffLifecycle |
| Recheck a responder's current assignments | command.Staff.RevokeIncompatible | TestStaffAppointmentAndRevocation |
| Apply case visibility and coordinate its case writes | command.Visibility.Apply | TestVisibility |
| Revoke a grant for suspension, erasure or moderation | command.Staff.Revoke | TestStaffAppointmentAndRevocation |
| Lock Rescue cases affected by an account suspension | command.Suspension.LockCases | TestRescueCoordinatesLockedCasesInCallerOrder |
| Release or hand off the Staff-authorized cases in the same transaction | command.Suspension.Coordinate | TestRescueCoordinatesLockedCasesInCallerOrder, TestRescueSuspensionKeepsEmptyClockReadAndStopsOnFailure |
| Apply authenticated work and handle commit failure | application.Execute | TestExecuteDiscardsFailedCommit |
| Lock the case and candidate pair | command.Staff.LockPair | TestStaffPairLock |
| Award a claim | command.Claim.Execute | TestClaim |
| Replace an active assignment | command.Appoint.Execute | TestReplacement |
| Release a locked grant | command.Release.Execute | TestAssignmentAndReplay |
| Record a milestone | command.RecordProgress | TestProgressOrdering |
| Project a former assignment | query.FormerAssignment | TestCaseAudience, TestScopedPages |
| Expire request receipts | command.Prune | TestCaseRetention |
| Select and signal stalled cases | command.SweepStalledCases | TestSweepStalledCases |

## Identity

[Mobile session and profile endpoints](../backend/internal/modules/identity/transport/http/routes.go)
call [commands](../backend/internal/modules/identity/application/command)
and [queries](../backend/internal/modules/identity/application/query).
[Identity contracts](../backend/internal/modules/identity/contract) let other
capabilities recheck access before committing a protected change. Staff and
deletion bind proof verification to the same transaction as their own writes.

| Operation | Use case | Independent test |
|---|---|---|
| POST /auth/email/challenge | command.Send.Mobile | TestSendChallenge, TestRateReservation |
| POST /auth/email/verify | command.Verify.Execute | TestLogin, TestDenialCommitPolicy |
| POST /auth/refresh | command.Refresh.Execute | TestRefreshRotation, TestDenialCommitPolicy |
| POST /auth/logout | command.Account.Logout | TestAccountChanges |
| POST /auth/logout-all | command.Account.Logout | TestAccountChanges |
| GET /me | query.Profile.Read | TestProfile |
| PATCH /me | command.Account.Update | TestAccountChanges |
| POST /me/policy-acceptance | command.Account.Accept | TestAccountChanges |
| Authenticate before geocoding | query.Authenticate.Execute | TestAccess |
| Recheck the account under lock | query.Access.Account | TestAccess |
| Verify the active family | query.Access.Session | TestAccess |
| Read the bound device | query.Access.Installation | TestAccess |
| Issue staff proof | command.Send.Staff | TestSendChallenge |
| Verify staff proof | command.Staff.Verify | TestStaffProofs |
| Reserve a factor attempt | command.Staff.ReserveFactor | TestStaffProofs |
| POST /account-deletion/email/challenge | command.Send.Deletion | TestSendChallenge |
| POST /me/deletion-request/challenge | command.Send.Deletion | TestSendChallenge |
| Verify erasure proof | command.Deletion.Verify | TestErasureProof |
| Prune expired identity records | command.Prune | TestRetention |
| Apply proof and session writes | application.Execute | TestLogin, TestDenialCommitPolicy |
| Check a token against the locked account | query.Access.Check | TestAccess |

## Responders

[Profile operations](../backend/internal/modules/responders/application)
use the authenticated account and the latest state on replay. The staff
directory supplies a locked profile to the [verification contract](../backend/internal/modules/responders/contract).
The decision, case handoff, notice, receipt and audit share one transaction.

| Operation | Use case | Independent test |
|---|---|---|
| POST /responders/application | command.Profiles.Apply | TestProfileChanges |
| POST /me/pilot-onboarding | command.Profiles.Onboard | TestEnrollmentAndReplay |
| GET /me/responder-profile | query.Profile.Read | TestProfile |
| PATCH /me/responder-profile | command.Profiles.Patch | TestProfileChanges |
| Decide on a locked application | command.Verification.Decide | TestVerification, TestApprovalRechecksOnlyTheAuthorizedArea |
| Retrieve a staff review receipt | command.Verification.Lookup | TestVerification |
| Load a profile under the account lock | application.Execute | TestProfile |
| Validate review scope and coverage | command.ValidateReview | TestApprovalRechecksOnlyTheAuthorizedArea |

## Geo

[Coverage and directory queries](../backend/internal/modules/geo/application/query)
and [geocoding and directory commands](../backend/internal/modules/geo/application/command)
use the [geo contract](../backend/internal/modules/geo/contract). The same
projection applies to publication and staff visibility changes.

| Operation | Use case | Independent test |
|---|---|---|
| GET /regions | query.Directory.Regions | TestDirectoryCursors |
| GET /regional-contacts | query.Directory.Contacts | TestDirectoryCursors |
| POST /geo/validate | query.Coverage.Region | TestPublicArea |
| POST /geo/search | command.Geocoding.Search | TestGeocodingOrder, TestGeocodingFreshCoverage, TestGeocodingValidation, TestGeocodingSharedQuota |
| POST /geo/reverse | command.Geocoding.Reverse | TestGeocodingReverse, TestGeocodingValidation, TestGeocodingSharedQuota |
| Project a public point | query.Coverage.PublicPoint | TestPublicArea |
| Check regional proximity | query.Coverage.Within | TestPublicArea |
| Validate a responder area | query.Coverage.ValidArea | TestPublicArea |
| Apply a service region change in the staff transaction | command.RegionChanges.Save | TestSaveRegion |
| Apply a regional contact change in the staff transaction | command.ContactChanges.Save | TestSaveContact |

## Public configuration

[Settings](../backend/internal/modules/publicconfig/application/query)
combine runtime feature switches with enabled coverage.

| Operation | Use case | Independent test |
|---|---|---|
| GET /config | query.Service.Load | TestReportsAndMediaRequireCoverage |

## Messaging

[Send](../backend/internal/modules/messaging/application/command)
checks the active assignment before looking up either replay identifier.
[History](../backend/internal/modules/messaging/application/query)
binds a participant cursor to the current audience and moderation revision.
A staff read participates in the authorization and audit transaction.
A [staff message decision](../backend/internal/modules/messaging/wiring/postgres/staff_moderation.go)
changes the current message after scoped authorization and replay checks.
A hide or removal also retires that event's case-message job and removes
the inbox notice through their owners in the same transaction. Restore
only updates the message.

| Operation | Use case | Independent test |
|---|---|---|
| GET /cases/:id/messages | query.History.Participant | TestHistory |
| POST /cases/:id/messages | command.Send.Execute | TestSend |
| Staff case history | query.Staff.Read | TestHistory |
| Resolve the current participant grant | application.Current | TestHistory, TestSend |

## Media

[Media operations](../backend/internal/modules/media/application)
separate upload reservation, immutable attachment, temporary access, deletion
and background work. The signed request rows cover the local HTTPS storage service
outside the API group. The [staff decision writer](../backend/internal/modules/media/wiring/postgres/staff_moderation.go)
applies the authorized decision inside the Staff transaction. It reports the
trigger-adjusted media state. Staff retains scope, step-up, locks, policy,
receipt and audit. Existing triggers revoke prior media grants.

| Operation | Use case | Independent test |
|---|---|---|
| POST /cases/:id/uploads | command.Reserve.Execute | TestReserve |
| POST /uploads/:id/complete | command.Complete.Execute | TestComplete |
| POST /media/:id/access | command.Open.Execute | TestOpen |
| GET /media/:id/stream | query.Stream.Read | TestStreamRecheck |
| DELETE /media/:id | command.Remove.Execute | TestRemove |
| Process a photo | job.Process.Next | TestProcess |
| Delete a due object | job.Cleanup.Next | TestCleanup |
| Prune expired media data | job.Prune | TestPrune |
| Local signed PUT | local.Gateway.Upload | TestGateway |
| Local signed GET | local.Gateway.Download | TestGateway |
| Recheck the media session | application.Authorized | TestOpen |
| Enforce operation quotas | application.Limits.Rate | TestReserve, TestOpen |
| Generate private derivatives | application.Photo.Derive | TestProcess |

## Notifications

[Device and inbox operations](../backend/internal/modules/notifications/application)
bind access to the current installation or recipient. Delivery requests
outbox leases from [Cases](../backend/internal/modules/cases/wiring/postgres/outbox_worker.go)
using the same due-order, batch and lease policy. After rollback, Delivery
passes the current lease, unchanged attempt budget and computed delay to
that pooled Cases adapter. Retry under an expired or replaced lease is
a no-op. Delivery delegates
the fenced event read and acknowledgement to [Cases](../backend/internal/modules/cases/wiring/postgres/outbox_delivery.go)
in the same transaction as the inbox write and response state. Cases
locks the case and region in the first statement before locking the exact
leased job, as the [PostGIS lock-order fixture](../backend/internal/integration/notification_fence_test.go)
verifies. Cases persists the observation with its nullable due time. For a
waiting observation, the same Cases binding then schedules the
deduplicated deadline job. Cases rechecks the exact lease at completion; losing it
rolls back the notice, observation and schedule.
The [PostGIS notification suite](../backend/internal/integration/notifications_test.go)
characterizes expiry after a real inbox insert.
A push attempt claims a single target and releases the database before a
provider call. Moderation notices stay in the private inbox.
The [responder review notice](../backend/internal/modules/notifications/application/command/responder_decision.go)
joins the Staff review transaction after the Participants decision and Rescue
assignment checks. It uses the review ID, applicant ID and persisted review time.

| Operation | Use case | Independent test |
|---|---|---|
| POST /devices | command.Devices.Bind | TestDevices |
| DELETE /devices/:id | command.Devices.Unbind | TestDevices |
| GET /notifications | query.Inbox.List | TestInbox |
| GET /notifications/:id | query.Inbox.Detail | TestInbox |
| POST /notifications/:id/read | command.Inbox.MarkRead | TestMarkRead |
| POST /notifications/:id/reply | command.Inbox.Reply | TestOutreachReply |
| Claim a bounded batch | job.Outbox.Claim | TestOutboxClaimsThroughCaseOwner |
| Deliver and retry independently | job.Outbox.Process | TestOutbox, TestOutboxRetriesThroughCaseOwner |
| Apply an event and acknowledge its lease | job.Outbox.Deliver | TestOutboxAcknowledgesCaseLease, TestResponseSignals, TestResponseDeadlineDelegatesOnlyCurrentUnsignaledJobs, TestOutboxDelegatesDispatchOutcome |
| Run the stalled case sweep in the existing Work transaction | job.Outbox.Stalled | TestResponseSignals, TestSerialOutboxBatch |
| Project moderation notices | job.Outbox.Moderation | TestOutbox |
| Record a responder review inbox notice | command.RecordResponderDecision | TestRecordResponderDecision |
| Send a current push target | job.Push.Next | TestPush |
| Resolve the current account | application.Authorized | TestDevices |
| Resolve the target before delivery | application.Deliver | TestDeliverStopsBeforeCallingProvider |

## Staff

[Staff operations](../backend/internal/modules/staff/application)
check the session, permissions, region, step-up and replay in the same unit
of work as a protected change. The [Staff root](../backend/internal/modules/staff/module.go)
receives typed ports. [PostgreSQL wiring](../backend/internal/modules/staff/wiring/postgres)
keeps those operations, Erasure's grant retirement, bootstrap and expiry
on the existing adapters. The HTTP layer maps the same wire responses;
the Staff application retains its authenticated cursor bindings. The [manual task resolution writer](../backend/internal/modules/cases/wiring/postgres/operator_task.go)
uses the same transaction after Staff locks the scoped task and checks
replay. It does not touch the parent case. Job retry instead uses the
current database source: [Cases](../backend/internal/modules/cases/wiring/postgres/outbox_requeue.go)
owns the case-outbox reset, and Delivery still owns push retry. The
[Identity status writer](../backend/internal/modules/identity/wiring/postgres/staff_status.go)
uses that transaction after Staff's protected-target checks, replay and
any required Rescue coordination. The staff route prefix is included below.
Case reads use separate projections for detail, history and candidates.
Content access checks the grant again after storage returns the bytes.
For a new report decision, Staff calls the
[Moderation command](../backend/internal/modules/moderation/application/decide_report.go)
after scope, step-up and replay checks. Moderation owns the pending
transition and notice; Staff retains the receipt and audit in the same transaction.
For an appeal, the [Moderation command](../backend/internal/modules/moderation/application/decide_appeal.go)
decides the current pending appeal and, when required, reopens the report.
Staff retains the same scope, step-up, replay, receipt and audit obligations.
The [manual reply command](../backend/internal/modules/moderation/application/queue_report_reply.go)
queues a status-appropriate notice for the complaint reporter. Staff checks
CSRF, current scope and replay, and records the receipt and private audit
reason in the same transaction. Manual replies do not require fresh step-up.
For case visibility, Staff authorizes, holds the current case/scope locks,
checks replay and, for a fresh request, the version before calling the
[Cases command](../backend/internal/modules/cases/application/command/visibility.go).
Staff records the receipt, audits and current private projection in the same
transaction. Cases keeps the exact point used for Geo projection inside its
command.

| Operation | Use case | Independent test |
|---|---|---|
| POST /admin/auth/email/challenge | application.Sessions.Challenge | TestStaffSessions |
| POST /admin/auth/email/verify | application.Sessions.AdvanceEmailChallenge | TestStaffSessions |
| POST /admin/auth/mfa/enroll | application.Sessions.BeginEnrollment | TestStaffSessions |
| POST /admin/auth/mfa/verify | application.Sessions.VerifySecondFactor | TestStaffSessions, TestRecoveryLength |
| POST /admin/auth/step-up | application.Sessions.RefreshStepUp | TestStaffSessions |
| POST /admin/auth/logout | application.Sessions.EndSession | TestStaffSessions |
| GET /admin/me | application.Sessions.CurrentPrincipal | TestStaffSessions |
| GET /admin/audit | application.Grants.AuditLog | TestRoleChangesAndAudit, TestStaffAuditFilters |
| POST /admin/staff/:user_id/roles | application.Grants.ApplyRoleChange | TestRoleChangesAndAudit |
| DELETE /admin/staff/:user_id/roles/:role_id | application.Grants.ApplyRoleChange | TestRoleChangesAndAudit |
| GET /admin/regions | application.Directory.ListRegions | TestStaffDirectory |
| POST /admin/regions | application.Directory.SaveRegion | TestStaffDirectory |
| PATCH /admin/regions/:id | application.Directory.SaveRegion | TestStaffDirectory |
| GET /admin/contacts | application.Directory.ListContacts | TestStaffDirectory |
| POST /admin/contacts | application.Directory.SaveContact | TestStaffDirectory, TestStaffContactInputs |
| PATCH /admin/contacts/:id | application.Directory.SaveContact | TestStaffDirectory, TestStaffContactInputs |
| DELETE /admin/contacts/:id | application.Directory.SaveContact | TestStaffDirectory, TestStaffContactInputs |
| GET /admin/responders | application.Profiles.ListResponders | TestStaffVerification |
| GET /admin/responders/:id | application.Profiles.ReadResponderDetail | TestStaffVerification |
| POST /admin/responders/:id/contact | application.Profiles.ReadVerificationContact | TestStaffVerification |
| POST /admin/responders/:id/review | application.Profiles.RecordResponderReview | TestStaffVerification |
| GET /admin/cases | application.Casework.ListCases | TestStaffCases |
| GET /admin/cases/:id | application.InspectCase | TestStaffCases |
| GET /admin/cases/:id/events | application.InspectCase | TestStaffCases |
| GET /admin/cases/:id/assignment-candidates | application.InspectCase | TestStaffCases |
| POST /admin/cases/:id/messages/access | application.Casework.CaseMessages | TestStaffCases |
| GET /admin/cases/:id/outreach | application.InspectCase | TestStaffOutreach |
| POST /admin/cases/:id/remind | application.Casework.PostPrompt | TestStaffOutreach |
| POST /admin/cases/:id/contact | application.Casework.PostPrompt | TestStaffOutreach |
| POST /admin/cases/:id/assign | application.Casework.ApplyCaseAction | TestStaffCases |
| POST /admin/cases/:id/release | application.Casework.ApplyCaseAction | TestStaffCases |
| POST /admin/cases/:id/progress | application.Casework.ApplyCaseAction | TestStaffCases |
| POST /admin/cases/:id/complete | application.Casework.ApplyCaseAction | TestStaffCases |
| POST /admin/cases/:id/cancel | application.Casework.ApplyCaseAction | TestStaffCases |
| POST /admin/cases/:id/reopen | application.Casework.ApplyCaseAction | TestStaffCases |
| POST /admin/cases/:id/compare | application.Casework.ApplyCaseAction | TestStaffCases |
| POST /admin/cases/:id/merge | application.Casework.ApplyCaseAction | TestStaffCases |
| GET /admin/operator-tasks | application.Operations.ListTasks | TestStaffQueues |
| POST /admin/operator-tasks/:id/resolve | application.Operations.UpdateQueue | TestStaffQueues, TestTaskResolveUsesRescueWriter |
| GET /admin/jobs | application.Operations.ListJobs | TestStaffQueues |
| POST /admin/jobs/:id/requeue | application.Operations.UpdateQueue | TestStaffQueues, TestRequeueSelectsTheCurrentJobOwner, TestCaseOutboxRetryRequiresExactlyOneUpdatedRow |
| GET /admin/operations | application.Operations.OperationsSummary | TestStaffQueues |
| GET /admin/reports | application.Reviews.ListReports | TestStaffReports |
| GET /admin/reports/:id | application.Reviews.ReportDetail | TestStaffReports |
| POST /admin/reports/:id/message/access | application.Reviews.ReportMessage | TestStaffReportMessage |
| POST /admin/reports/:id/decision | application.Reviews.ApplyReportAction | TestStaffReports |
| POST /admin/reports/:id/appeal/decision | application.Reviews.ApplyReportAction | TestStaffReports |
| POST /admin/reports/:id/reply | application.Reviews.ApplyReportAction | TestStaffReports |
| POST /admin/cases/:id/moderation | application.Moderation.ApplyVisibility | TestContentModeration |
| POST /admin/messages/:id/moderation | application.Moderation.ReviewMessage | TestContentModeration, TestMessageSanctionUsesOwnerWrites |
| GET /admin/media | application.Moderation.ListMedia | TestContentModeration |
| POST /admin/media/:id/decision | application.Moderation.ReviewMedia | TestContentModeration, TestMediaDecisionUsesOwnerWriter |
| GET /admin/users/:id | application.Moderation.ModerationAccountDetail | TestAccountModeration |
| GET /admin/users/:id/blocks | application.Moderation.ModerationBlocks | TestAccountModeration |
| POST /admin/users/:id/contact | application.Moderation.ModerationContact | TestAccountModeration |
| POST /admin/users/:id/status | application.Moderation.UpdateAccountStatus | TestAccountModeration, TestAccountStatusUsesIdentityWriter |
| POST /admin/users/:id/warn | application.Moderation.IssueWarning | TestAccountModeration |
| POST /admin/media/:id/access | application.Media.GrantMediaAccess | TestStaffMedia |
| GET /admin/media/:id/stream | application.Media.Stream | TestStaffMedia |
| GET /admin/deletion-jobs | application.Deletion.ListDeletions | TestStaffErasure |
| POST /admin/users/:id/deletion-request | application.Deletion.SubmitDeletion | TestStaffErasure |
| POST /admin/cases/:id/deletion-request | application.Deletion.SubmitDeletion | TestStaffErasure |
| Bootstrap the initial administrator | application.Bootstrap.Grant | TestOwnerBootstrap |
| Read current private operator replies | application.ReadOutreach | TestStaffOutreach |
| Project a single case | application.StaffCaseDetail | TestStaffCases |
| Read a scoped event timeline | application.Casework.ReadStaffHistory | TestStaffCases |
| Read assignment candidates | application.Casework.ReadAssignmentCandidates | TestStaffCases |
| Expire staff credentials and receipts | application.Prune | TestStaffRetention |

## Moderation

[Report submission](../backend/internal/modules/moderation/application)
checks current access before returning a receipt. The staff application uses
[moderation decisions](../backend/internal/modules/moderation/contract/decisions.go)
and separate account, content and report ports for staff actions.

| Operation | Use case | Independent test |
|---|---|---|
| POST /reports | application.Reports.Submit | TestReportSubmission, TestReportAuthorizationPrecedesReceipts |
| POST /reports/:id/appeal | application.Reports.Submit | TestReportSubmission, TestReportAuthorizationPrecedesReceipts |
| Authorize before checking the operation receipt | application.Apply | TestReportAuthorizationPrecedesReceipts |
| Apply a pending report decision and queue its notice | application.DecideReport | TestDecideReport |
| Decide the pending appeal and reopen the report when required | application.DecideAppeal | TestDecideAppeal |
| Queue a safe manual reply for the complaint reporter | application.QueueReportReply | TestQueueReportReply |

## Deletion

The [deletion routes](../backend/internal/modules/deletion/transport/http/routes.go)
delegate both email challenges directly to the identity operation listed
above. [Confirmation and maintenance](../backend/internal/modules/deletion/application)
keep proof consumption and intake atomic. The [Cases access port](../backend/internal/modules/cases/contract/erasure_access.go)
hides the case at the request time and preserves an earlier deletion marker.
For a case open under its lock, the [Cases jobs port](../backend/internal/modules/cases/contract/erasure_jobs.go)
queues the operator review using the current region and dispatch generation.
The [Media port](../backend/internal/modules/media/contract/erasure.go)
marks existing case attachments deleted in the intake transaction. The [Delivery port](../backend/internal/modules/notifications/contract/case_erasure_inbox.go)
clears the case inbox and PostgreSQL cascades only its associated push jobs.
Cases then retires outstanding case-outbox deliveries. In account intake,\n[Messaging](../backend/internal/modules/messaging/contract/erasure_history.go)\ninvalidates history cursors for cases with messages by the departing\naccount after any release/hide and before the account mark. Account intake also
clears the departing recipient's whole inbox through Delivery, after the
[Identity mark](../backend/internal/modules/identity/contract/erasure_status.go)
clears the old suspension region, without clearing another recipient's entries. The bound
[Workforce command](../backend/internal/modules/staff/contract/erasure_grants.go)
then revokes that account's active grants at database time. The account
mark and per-grant journal triggers keep their current effects. Staff,
account intake and journal replay use their original intake transaction.
An account cleanup attempt erases at most one authored case before
yielding its lease. The worker checks the deletion marker and waits for
object cleanup before completing the job.

| Operation | Use case | Independent test |
|---|---|---|
| POST /account-deletion/request | application.Confirmation.Confirm | TestProofBeforeDeletion |
| POST /me/deletion-request | application.Confirmation.Confirm | TestProofBeforeDeletion |
| Start account erasure | application.Intake.StartAccount | TestDeletionIntake |
| Start case erasure | application.Intake.StartCase | TestDeletionIntake |
| Process the next cleanup job | application.Worker.ProcessCleanup | TestCleanupWorker, TestCleanupResumesWithoutEarlyCompletion, TestCleanupAuthorization |
| Prune audit and expired cases | application.Worker.PruneRetention | TestCleanupWorker |
| Flush committed journal records | application.Maintenance.FlushJournal | TestPrivacyRecovery, TestFlushJournal |
| Replay journal entries | application.Maintenance.ReplayJournal | TestPrivacyRecovery |
| Seal a recovery checkpoint | application.Maintenance.SealCheckpoint | TestPrivacyRecovery |
| Verify and replay a checkpoint | application.Maintenance.ReplayCheckpoint | TestPrivacyRecovery |
| Advance the cleanup lease | application.Advance | TestCleanupResumesWithoutEarlyCompletion, TestCleanupAuthorization |

## Scheduled retention

[The process scheduler](../backend/internal/app/worker.go) binds the seven
tasks below. [Sweep.Once](../backend/internal/platform/retention/sweep.go)
runs each task even when another fails. TestIndependentCleanup checks the
scheduler against failing and successful ports. Single-statement expiry
uses the owning adapter directly. Identity, cases and staff own the order
of their multi-step operations.

| Worker binding | Expired data |
|---|---|
| identity.Prune | Proof attempts, session families and credentials |
| staff.Prune | Staff sessions, replay keys and media grants |
| moderation.Prune | Report receipts |
| geo.Retention | Geocoding limits |
| cases.Retention | Case, lifecycle and block receipts |
| responders.Retention | Profile request receipts |
| notifications.Retention | Device bindings |

## Process endpoints and metrics

[Health probes](../backend/internal/platform/health.go) use readiness callbacks.
TestHealthRoutes checks GET /healthz and GET /readyz with the database and
worker independently unavailable. TestSafeRequestMetrics covers log fields.
[TestWorkloadCounters](../backend/internal/app/workload/postgres/metrics_test.go)
checks all nine aggregate fields and rejects a partial scan.
[The local object gateway](../backend/internal/modules/media/transport/http/gateway.go)
has a separate GET /healthz, GET /download/ and PUT /upload/ on the local
storage origin. TestLocalMediaRoutes checks the probe and routing of invalid
tickets. TestGateway exercises the signed operations above.

## Contract-only operations

These OpenAPI operations have no registered product route. They are outside
the implemented inventory. Enabling them requires implementation, a mapped
test and removal of the corresponding entry here.

- GET /admin/config
- PATCH /admin/config
- GET /support/config
- POST /support/transactions
