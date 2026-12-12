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
