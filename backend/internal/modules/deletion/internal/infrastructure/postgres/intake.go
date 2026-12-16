package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/domain"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	delivery "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	workforce "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/erasuretracking"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Store struct {
	tx         pgx.Tx
	revoke     cases.Revoker
	jobs       cases.ErasureJobs
	inbox      delivery.CaseErasureInbox
	grants     workforce.ErasureGrants
	media      media.Erasure
	identity   identity.ErasureStatusWriter
	caseAccess cases.ErasureAccessWriter
	history    messaging.ErasureHistoryWriter
	tracking   erasuretracking.CleanupUpdate
}

func Bind(tx pgx.Tx, revoke cases.Revoker, jobs cases.ErasureJobs, inbox delivery.CaseErasureInbox, grants workforce.ErasureGrants, photos media.Erasure, accountStatus identity.ErasureStatusWriter, caseAccess cases.ErasureAccessWriter, history messaging.ErasureHistoryWriter, tracking erasuretracking.CleanupUpdate) Store {
	return Store{tx: tx, revoke: revoke, jobs: jobs, inbox: inbox, grants: grants, media: photos, identity: accountStatus, caseAccess: caseAccess, history: history, tracking: tracking}
}
func (s Store) LockAccount(ctx context.Context, id value.ID) (string, error) {
	var status string
	err := lockAccountForDeletion(ctx, s.tx, pgtype.UUID(id)).Scan(&status)
	return status, err
}

func (s Store) Receipt(ctx context.Context, account, incident value.ID) (contract.Receipt, error) {
	out := contract.Receipt{Status: "requested", ExceptionCodes: []string{}}
	err := receipt(ctx, s.tx, pgtype.UUID(account), pgtype.UUID(incident)).Scan((*pgtype.UUID)(&out.ID), &out.RequestedAt, &out.CleanupDueAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.Receipt{}, nil
	}
	return out, err
}

func (s Store) Cases(ctx context.Context, account value.ID) ([]application.Case, error) {
	rows, err := ownedCases(ctx, s.tx, pgtype.UUID(account))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (application.Case, error) {
		var c application.Case
		err := row.Scan((*pgtype.UUID)(&c.ID), (*pgtype.UUID)(&c.Region), &c.Authored, &c.Assigned, &c.Open, &c.Messages)
		return c, err
	})
}

func (s Store) Region(ctx context.Context, account value.ID) (value.ID, error) {
	var region pgtype.UUID
	err := accountRegion(ctx, s.tx, pgtype.UUID(account)).Scan(&region)
	return value.ID(region), err
}

func (s Store) LockCase(ctx context.Context, id value.ID) (application.Case, error) {
	item := application.Case{ID: id, Authored: true}
	err := lockCaseForDeletion(ctx, s.tx, pgtype.UUID(id)).Scan((*pgtype.UUID)(&item.Region), &item.Open)
	return item, err
}

func (s Store) Now(ctx context.Context) (time.Time, error) {
	var now time.Time
	err := requestTime(ctx, s.tx).Scan(&now)
	return now, err
}

func (s Store) Create(ctx context.Context, account, incident, region value.ID, out contract.Receipt) error {
	_, err := createJob(ctx, s.tx, CreateJobParams{ID: pgtype.UUID(out.ID), Account: pgtype.UUID(account), CaseID: pgtype.UUID(incident), Region: pgtype.UUID(region), RequestedAt: out.RequestedAt, CleanupDueAt: out.CleanupDueAt})
	return err
}

func (s Store) ActiveAssignment(ctx context.Context, id value.ID) (value.ID, error) {
	a, err := sqlc.New(s.tx).ReadActiveCaseAssignment(ctx, pgtype.UUID(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return value.ID{}, nil
	}
	return value.ID(a.ID), err
}

func (s Store) Revoke(ctx context.Context, incident, assignment, actor value.ID, at time.Time) error {
	return s.revoke.Revoke(ctx, incident, assignment, actor, cases.DeletionRequested, at)
}

func (s Store) HideCase(ctx context.Context, incident value.ID, at time.Time, open bool) error {
	if err := s.caseAccess.HideForErasure(ctx, incident, at); err != nil {
		return err
	}
	if open {
		if err := s.jobs.QueueErasureReviewTask(ctx, incident); err != nil {
			return err
		}
	}
	if err := s.media.RetireCaseMedia(ctx, incident); err != nil {
		return err
	}
	if err := s.inbox.ClearCaseNotifications(ctx, incident); err != nil {
		return err
	}
	return s.jobs.RetireCaseJobsForErasure(ctx, incident)
}

func (s Store) UpdateRevision(ctx context.Context, id value.ID) error {
	return s.history.AdvanceHistoryRevision(ctx, id)
}

func (s Store) DisableAccount(ctx context.Context, account value.ID) error {
	if err := s.identity.MarkDeletionPending(ctx, account); err != nil {
		return err
	}
	if err := s.inbox.ClearRecipientNotifications(ctx, account); err != nil {
		return err
	}
	return s.grants.RevokeAccountGrants(ctx, account)
}

func (s Store) TrackMedia(ctx context.Context, job, account, incident value.ID) error {
	_, err := trackObjects(ctx, s.tx, pgtype.UUID(job), pgtype.UUID(account), pgtype.UUID(incident), s.tracking)
	return err
}

func (s Store) Record(ctx context.Context, r domain.Record) error {
	_, err := recordJournal(ctx, s.tx, RecordJournalParams{ID: pgtype.UUID(r.ID), Kind: r.Kind, Target: pgtype.UUID(r.Target), Job: pgtype.UUID(r.Job), At: r.At})
	return err
}
