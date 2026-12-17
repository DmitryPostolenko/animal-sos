package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ProfileLock uses the caller's transaction and returns no profile data.
type ProfileLock = func(context.Context, pgx.Tx, value.ID) error

type assignmentStore struct {
	Store
	profileLock ProfileLock
}

func (s assignmentStore) LockProfile(ctx context.Context, actor value.ID) error {
	return s.profileLock(ctx, s.tx, actor)
}

// AssignmentWork keeps the Participants lock in the claim's existing work unit.
func AssignmentWork(pool *pgxpool.Pool, deps Dependencies, lock ProfileLock) application.Work[command.AssignmentStore] {
	return Work(pool, deps, true, func(s Store) command.AssignmentStore {
		return assignmentStore{Store: s, profileLock: lock}
	})
}

func (s Store) LockPair(ctx context.Context, id, actor value.ID) error {
	author, err := s.q.ReadCaseInteractionAuthor(ctx, pgtype.UUID(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.ErrNotFound
	}
	if err != nil {
		return err
	}
	return s.q.LockInteractionPair(ctx, sqlc.LockInteractionPairParams{FirstUserID: author, SecondUserID: pgtype.UUID(actor)})
}

func (s Store) LockCase(ctx context.Context, id value.ID, claim bool) (command.Locked, error) {
	lock := lockAssignmentCase
	if claim {
		lock = lockCaseForClaim
	}
	r, err := lock(ctx, s.q, pgtype.UUID(id))
	if err != nil {
		return command.Locked{}, err
	}
	return command.Locked{AuthorID: value.ID(r.AuthorID), Status: r.Status, Version: r.Version, Listed: r.RegionEnabled && r.Visibility == "listed"}, nil
}

func lockAssignmentCase(ctx context.Context, q *sqlc.Queries, id pgtype.UUID) (sqlc.LockCaseForAssignmentRow, error) {
	row, err := q.LockCaseForAssignment(ctx, sqlc.LockCaseForAssignmentParams{ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, contract.ErrNotFound
	}
	return row, err
}

// Only an open case can be awarded. After a winner commits, other responders can
// check eligibility and the active assignment concurrently under shared locks.
func lockCaseForClaim(ctx context.Context, q *sqlc.Queries, id pgtype.UUID) (sqlc.LockCaseForAssignmentRow, error) {
	row, err := q.LockCaseForAssignment(ctx, sqlc.LockCaseForAssignmentParams{ID: id, OpenOnly: true})
	if !errors.Is(err, pgx.ErrNoRows) {
		return row, err
	}
	nonOpen, err := q.LockNonOpenCaseForClaim(ctx, id)
	if !errors.Is(err, pgx.ErrNoRows) {
		return sqlc.LockCaseForAssignmentRow(nonOpen), err
	}
	// A release or reopen may have made the case writable between the two reads.
	return lockAssignmentCase(ctx, q, id)
}

func (s Store) Assignments(id value.ID, at time.Time) command.Awards {
	return NewAssignments(s.tx, pgtype.UUID(id), timestamp(at))
}

func (s Store) AssignmentReceipt(ctx context.Context, k command.Request) (*command.AssignmentRecord, error) {
	r, err := s.q.FindAssignmentRequest(ctx, sqlc.FindAssignmentRequestParams{AccountID: pgtype.UUID(k.Actor), Operation: k.Operation, KeyDigest: k.Key, At: timestamp(k.At)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &command.AssignmentRecord{Receipt: command.Receipt{CaseID: value.ID(r.CaseID), Digest: r.CommandDigest}, AssignmentID: value.ID(r.AssignmentID)}, nil
}

func (s Store) SaveAssignment(ctx context.Context, k command.Request, r command.AssignmentRecord, expires time.Time) error {
	return s.q.RecordAssignmentRequest(ctx, sqlc.RecordAssignmentRequestParams{
		AccountID: pgtype.UUID(k.Actor), Operation: k.Operation, KeyDigest: k.Key, CommandDigest: r.Digest,
		CaseID: pgtype.UUID(r.CaseID), AssignmentID: pgtype.UUID(r.AssignmentID), ExpiresAt: timestamp(expires),
	})
}
