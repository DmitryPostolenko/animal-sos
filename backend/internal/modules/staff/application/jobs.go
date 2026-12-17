package application

import (
	"context"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	notices "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var errJobNotRetryable = &Failure{Code: "JOB_NOT_RETRYABLE"}

// All operations screens use the same projection. Only jobs with an implemented
// consumer appear here. A notification without a case has no regional grant.
func readJobPage(ctx context.Context, tx OperationsStore, scope directoryScope, f directoryFilters, after value.ID, limit int) ([]notices.JobSummary, error) {
	return tx.Jobs().JobPage(ctx, notices.StaffJobPageParams{
		GlobalScope: scope.global,
		Regions:     scope.regions,
		RegionID:    f.RegionID,
		Kind:        f.Kind,
		State:       f.State,
		After:       after,
		Limit:       limit,
	})
}

// Reset the finite retry budget on the same durable row. Device revision,
// event, dispatch generation, deduplication key and original expiry are
// immutable here. The worker checks all grants again when it consumes the job.
func requeueJob(ctx context.Context, tx OperationsStore, scope directoryScope, request Request, event auditEntry) (notices.JobSummary, error) {
	var result notices.JobSummary
	// Authorize both the original action and replay. Lock the parent case
	// before the job in the same order as lifecycle and worker transactions.
	job, err := tx.Jobs().JobSource(ctx, event.TargetID, scope.global, scope.regions)
	source, caseID := job.Source, job.CaseID
	if err != nil {
		return result, err
	}
	if caseID.Valid {
		lockJobCaseValue, err := tx.Jobs().LockJobCase(ctx, caseID, scope.global, scope.regions)
		event.RegionID = lockJobCaseValue
		if err != nil {
			return result, err
		}
	}
	replay, err := request.replay(ctx, tx, event.ActorID)
	if err != nil {
		return result, err
	}
	if !replay.Valid {
		var tag int64
		if source == "outbox" {
			tag, err = tx.CaseOutbox().RequeueCaseJob(ctx, cases.OutboxRequeue{JobID: event.TargetID, CaseID: caseID})
		} else {
			tag, err = tx.Jobs().RequeuePush(ctx, event.TargetID)
		}
		if err != nil {
			return result, err
		}
		if tag != 1 {
			return result, errJobNotRetryable
		}
	}
	result, err = tx.Jobs().JobDetail(ctx, event.TargetID, source, scope.global, scope.regions)
	if err != nil || replay.Valid {
		return result, err
	}
	return result, request.record(ctx, tx, result.ID, event)
}

func (s Operations) ListJobs(ctx context.Context, c Credentials, query string) (DirectoryPage[notices.JobSummary], error) {
	filters, limit, cursor, err := ParseDirectoryQuery(query, "job")
	if err != nil {
		return DirectoryPage[notices.JobSummary]{}, err
	}
	return loadDirectory(ctx, s.Access, s.Work, c, filters, "job", cursor, readJobPage, limit, func(v notices.JobSummary) value.ID { return v.ID })
}
