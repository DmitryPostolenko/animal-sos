package deletion

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion/internal/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrNotDeletable = errors.New("target is unavailable for deletion")

type deletionCase struct {
	ID       pgtype.UUID
	Region   pgtype.UUID
	Authored bool
	Assigned bool
	Open     bool
	Messages bool
}

func (s *Service) StartAccountTx(ctx context.Context, tx pgx.Tx, account pgtype.UUID) (Receipt, error) {
	return s.startAccount(ctx, tx, account, JournalRecord{})
}

func (s *Service) startAccount(ctx context.Context, tx pgx.Tx, account pgtype.UUID, prior JournalRecord) (Receipt, error) {
	var result Receipt
	var status string
	if err := postgres.LockAccountForDeletion(ctx, tx, account).Scan(&status); err != nil {
		return result, err
	}
	result, err := readReceipt(ctx, tx, account, pgtype.UUID{})
	if err == nil || !errors.Is(err, pgx.ErrNoRows) {
		return result, err
	}
	if status != "active" && status != "suspended" {
		return result, ErrNotDeletable
	}
	rows, err := postgres.OwnedCases(ctx, tx, account)
	if err != nil {
		return result, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[deletionCase])
	if err != nil {
		return result, err
	}
	region, err := requestRegion(ctx, tx, account, items)
	if err != nil {
		return result, err
	}
	record, result, err := s.createJob(ctx, tx, "delete_account", account, pgtype.UUID{}, region, prior)
	if err != nil {
		return Receipt{}, err
	}
	at := pgtype.Timestamptz{Time: result.RequestedAt, Valid: true}
	queries := sqlc.New(tx)
	for _, item := range items {
		if item.Authored || item.Assigned {
			if err = s.releaseCoordination(ctx, tx, queries, account, item, at); err != nil {
				return Receipt{}, err
			}
		}
		if item.Messages {
			if _, err = postgres.AdvanceModerationRevision(ctx, tx, item.ID); err != nil {
				return Receipt{}, err
			}
		}
	}
	if _, err = postgres.MarkAccount(ctx, tx, account); err != nil {
		return Receipt{}, err
	}
	if _, err = postgres.ClearInbox(ctx, tx, account); err != nil {
		return Receipt{}, err
	}
	if _, err = postgres.RevokeGrants(ctx, tx, account); err != nil {
		return Receipt{}, err
	}
	if err = trackMedia(ctx, tx, result.ID, account, pgtype.UUID{}); err != nil {
		return Receipt{}, err
	}
	if err = s.persistRecord(ctx, tx, record, prior.ID.Valid); err != nil {
		return Receipt{}, err
	}
	return result, nil
}

func (s *Service) StartCaseTx(ctx context.Context, tx pgx.Tx, id, actor pgtype.UUID) error {
	return s.startCase(ctx, tx, id, actor, JournalRecord{})
}

func (s *Service) startCase(ctx context.Context, tx pgx.Tx, id, actor pgtype.UUID, prior JournalRecord) error {
	item := deletionCase{ID: id, Authored: true}
	if err := postgres.LockCaseForDeletion(ctx, tx, id).
		Scan(&item.Region, &item.Open); err != nil {
		return err
	}
	_, err := readReceipt(ctx, tx, pgtype.UUID{}, id)
	if err == nil || !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	record, result, err := s.createJob(ctx, tx, "delete_case", pgtype.UUID{}, id, item.Region, prior)
	if err != nil {
		return err
	}
	at := pgtype.Timestamptz{Time: result.RequestedAt, Valid: true}
	if err = s.releaseCoordination(ctx, tx, sqlc.New(tx), actor, item, at); err != nil {
		return err
	}
	if err = trackMedia(ctx, tx, result.ID, pgtype.UUID{}, id); err != nil {
		return err
	}
	return s.persistRecord(ctx, tx, record, prior.ID.Valid)
}

func readReceipt(ctx context.Context, tx pgx.Tx, accountID, caseID pgtype.UUID) (Receipt, error) {
	result := Receipt{Status: "requested", ExceptionCodes: []string{}}
	err := postgres.Receipt(ctx, tx, accountID, caseID).Scan(&result.ID, &result.RequestedAt, &result.CleanupDueAt)
	return result, err
}

func requestRegion(ctx context.Context, tx pgx.Tx, account pgtype.UUID, items []deletionCase) (pgtype.UUID, error) {
	var region pgtype.UUID
	for _, item := range items {
		if !item.Authored && !item.Assigned {
			continue
		}
		if region.Valid && region != item.Region {
			return pgtype.UUID{}, nil
		}
		region = item.Region
	}
	if region.Valid {
		return region, nil
	}
	err := postgres.AccountRegion(ctx, tx, account).Scan(&region)
	return region, err
}

func (s *Service) createJob(ctx context.Context, tx pgx.Tx, kind string, account, id, region pgtype.UUID, prior JournalRecord) (JournalRecord, Receipt, error) {
	record := prior
	target := account
	if !target.Valid {
		target = id
	}
	if !record.ID.Valid {
		if s.journal == nil {
			return record, Receipt{}, errors.New("deletion journal is unavailable")
		}
		// The same target must reuse its durable intent after ambiguous SQL commit.
		digest := sha256.Sum256([]byte("animal-sos/deletion/v1/" + kind + "/" + target.String()))
		id := pgtype.UUID{Valid: true}
		copy(id.Bytes[:], digest[:16])
		id.Bytes[6] = (id.Bytes[6] & 0x0f) | 0x80
		id.Bytes[8] = (id.Bytes[8] & 0x3f) | 0x80
		saved, err := s.journal.readRecord(id.String() + ".record")
		switch {
		case err == nil:
			if saved.Target != target || saved.Kind != kind || saved.Job != id {
				return record, Receipt{}, errors.New("deletion journal intent differs")
			}
			record = saved
		case errors.Is(err, os.ErrNotExist):
			record = JournalRecord{Version: journalVersion, ID: id, Job: id, Target: target, Kind: kind}
			if err := postgres.RequestTime(ctx, tx).Scan(&record.At); err != nil {
				return record, Receipt{}, err
			}
		default:
			return record, Receipt{}, err
		}
	}
	record.At = record.At.UTC().Truncate(time.Microsecond)
	result := Receipt{ID: record.Job, Status: "requested", RequestedAt: record.At,
		CleanupDueAt: record.At.Add(cleanupWindow), ExceptionCodes: []string{}}
	_, err := postgres.CreateJob(ctx, tx, postgres.CreateJobParams{
		ID:           result.ID,
		Account:      account,
		CaseID:       id,
		Region:       region,
		RequestedAt:  result.RequestedAt,
		CleanupDueAt: result.CleanupDueAt,
	})
	return record, result, err
}

func (s *Service) releaseCoordination(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, actor pgtype.UUID, item deletionCase, at pgtype.Timestamptz) error {
	assignment, err := q.ReadActiveCaseAssignment(ctx, item.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if assignment.ID.Valid {
		if err = s.caseOps(tx).Revoke(ctx, value.ID(item.ID), value.ID(assignment.ID), value.ID(actor), cases.DeletionRequested, at.Time); err != nil {
			return err
		}
	}
	if !item.Authored {
		return nil
	}
	if _, err = postgres.RevokeCaseAccess(ctx, tx, item.ID, at); err != nil {
		return err
	}
	if item.Open {
		if _, err = postgres.CloseTasks(ctx, tx, item.ID); err != nil {
			return err
		}
	}
	if _, err = postgres.HideMedia(ctx, tx, item.ID); err != nil {
		return err
	}
	if _, err = postgres.ClearCaseNotifications(ctx, tx, item.ID); err != nil {
		return err
	}
	_, err = postgres.CancelDeliveries(ctx, tx, item.ID)
	return err
}

func trackMedia(ctx context.Context, tx pgx.Tx, job, account, id pgtype.UUID) error {
	_, err := postgres.TrackObjects(ctx, tx, job, account, id)
	return err
}

func (s *Service) persistRecord(ctx context.Context, tx pgx.Tx, record JournalRecord, replay bool) error {
	if s.journal == nil {
		return errors.New("deletion journal is unavailable")
	}
	if _, err := postgres.RecordJournal(ctx, tx, postgres.RecordJournalParams{
		ID:     record.ID,
		Kind:   record.Kind,
		Target: record.Target,
		Job:    record.Job,
		At:     record.At,
	}); err != nil {
		return err
	}
	if replay {
		return nil
	}
	return s.journal.Write(record)
}
