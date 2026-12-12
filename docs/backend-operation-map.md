# Backend operation map

Read this alongside [ADR 0006](adr/0006-module-contracts.md). Routes are
relative to their API group. Each row names a use case in the owning module
and an executable example using in-memory collaborators. Integration tests
add transport, SQL, locking and isolation coverage. The inventory grows as
each capability moves out of the legacy packages.

## Cases

[HTTP registration](../backend/internal/modules/cases/internal/transport/http/routes.go)
binds the [commands](../backend/internal/modules/cases/internal/application/command)
and [queries](../backend/internal/modules/cases/internal/application/query).
Staff and deletion call the [case contract](../backend/internal/modules/cases/contract)
in the caller's transaction.

| Operation | Use case | Independent test |
|---|---|---|
| GET /cases | query.Search.List | TestPublicSearch, TestRadiusSnapshot |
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
| Revoke a grant for suspension, erasure or moderation | command.Staff.Revoke | TestStaffAppointmentAndRevocation |

## Identity

[Mobile session and profile endpoints](../backend/internal/modules/identity/internal/transport/http/routes.go)
call [commands](../backend/internal/modules/identity/internal/application/command)
and [queries](../backend/internal/modules/identity/internal/application/query).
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
| Issue web or mobile erasure proof | command.Send.Deletion | TestSendChallenge |
| Verify erasure proof | command.Deletion.Verify | TestErasureProof |
| Prune expired identity records | command.Prune | TestRetention |

## Responders

[Profile operations](../backend/internal/modules/responders/internal/application)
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

## Geo

[Coverage, directory and location queries](../backend/internal/modules/geo/internal/application/query)
use the [geo contract](../backend/internal/modules/geo/contract). The same
projection applies to publication and staff visibility changes.

| Operation | Use case | Independent test |
|---|---|---|
| GET /regions | query.Directory.Regions | TestDirectoryCursors |
| GET /regional-contacts | query.Directory.Contacts | TestDirectoryCursors |
| POST /geo/validate | query.Coverage.Region | TestPublicArea |
| POST /geo/search | query.Locations.Search | TestLocationQuota, TestGeocodingRequiresValidAndCoveredSuggestions |
| POST /geo/reverse | query.Locations.Reverse | TestLocationQuota, TestGeocodingRequiresValidAndCoveredSuggestions |
| Project a public point | query.Coverage.PublicPoint | TestPublicArea |
| Check regional proximity | query.Coverage.Within | TestPublicArea |
| Validate a responder area | query.Coverage.ValidArea | TestPublicArea |

## Public configuration

[Settings](../backend/internal/modules/publicconfig/internal/application/query)
combine runtime feature switches with enabled coverage.

| Operation | Use case | Independent test |
|---|---|---|
| GET /config | query.Service.Load | TestReportsAndMediaRequireCoverage |

## Messaging

[Send](../backend/internal/modules/messaging/internal/application/command)
checks the active assignment before looking up either replay identifier.
[History](../backend/internal/modules/messaging/internal/application/query)
binds a participant cursor to the current audience and moderation revision.
A staff read participates in the authorization and audit transaction.

| Operation | Use case | Independent test |
|---|---|---|
| GET /cases/:id/messages | query.History.Participant | TestHistory |
| POST /cases/:id/messages | command.Send.Execute | TestSend |
| Staff case history | query.Staff.Read | TestHistory |

## Media

[Media operations](../backend/internal/modules/media/internal/application)
separate upload reservation, immutable attachment, temporary access, deletion
and background work. The last two rows cover the local HTTPS storage service
outside the API group.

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

## Notifications

[Device and inbox operations](../backend/internal/modules/notifications/internal/application)
bind access to the current installation or recipient. The outbox acknowledges
an event in the same transaction as the inbox write and response state.
A push attempt claims a single target and releases the database before a
provider call. Moderation notices stay in the private inbox.

| Operation | Use case | Independent test |
|---|---|---|
| POST /devices | command.Devices.Bind | TestDevices |
| DELETE /devices/:id | command.Devices.Unbind | TestDevices |
| GET /notifications | query.Inbox.List | TestInbox |
| GET /notifications/:id | query.Inbox.Detail | TestInbox |
| POST /notifications/:id/read | command.Inbox.MarkRead | TestMarkRead |
| Claim a bounded batch | job.Outbox.Claim | TestOutbox |
| Deliver and retry independently | job.Outbox.Process | TestOutbox |
| Apply an event and acknowledge its lease | job.Outbox.Deliver | TestOutbox, TestResponseSignals |
| Signal stalled cases | job.Outbox.Stalled | TestResponseSignals |
| Project moderation notices | job.Outbox.Moderation | TestOutbox |
| Send a current push target | job.Push.Next | TestPush |

## Scheduled retention

[The process scheduler](../backend/internal/app/worker.go) binds independent
cleanup operations for identity, staff, moderation, geocoding limits, case
receipts and blocks, responder receipts and expired device bindings.
[The retention timer](../backend/internal/platform/retention) runs them in
order. TestIndependentCleanup exercises failure isolation without a database.
