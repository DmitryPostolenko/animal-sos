package postgres

import (
	"context"
	"errors"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Reports struct{ tx pgx.Tx }

func Within(pool *pgxpool.Pool, access func(pgx.Tx) identity.Access) func(context.Context, identity.Credentials, func(context.Context, value.ID, application.Repository) error) error {
	return func(ctx context.Context, c identity.Credentials, apply func(context.Context, value.ID, application.Repository) error) error {
		err := unitofwork.Run(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := dbtx.SetLockTimeout(ctx, tx); err != nil {
				return err
			}
			actor, err := access(tx).Account(ctx, c)
			if err != nil {
				return err
			}
			return apply(ctx, actor, Reports{tx})
		})
		var pgErr *pgconn.PgError
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return application.ErrNotFound
		case errors.As(err, &pgErr) && pgErr.Code == "55P03":
			return application.ErrBusy
		}
		return err
	}
}

func (r Reports) LockDecision(ctx context.Context, id, actor value.ID) (value.ID, error) {
	var decision pgtype.UUID
	err := lockDecision(ctx, r.tx, pgtype.UUID(id), pgtype.UUID(actor)).Scan(&decision)
	return value.ID(decision), err
}

func (r Reports) Previous(ctx context.Context, in application.Request) (value.ID, []byte, error) {
	var id pgtype.UUID
	var digest []byte
	err := readRequest(ctx, r.tx, pgtype.UUID(in.Actor), in.Operation, in.KeyDigest).Scan(&id, &digest)
	if errors.Is(err, pgx.ErrNoRows) {
		return value.ID{}, nil, nil
	}
	return value.ID(id), digest, err
}

func scanReceipt(row pgx.Row) (application.Receipt, error) {
	var id pgtype.UUID
	var status string
	err := row.Scan(&id, &status)
	return application.Receipt{ID: value.ID(id), Status: status}, err
}

func (r Reports) Receipt(ctx context.Context, id value.ID, in application.Request) (application.Receipt, error) {
	return scanReceipt(readReceipt(ctx, r.tx, pgtype.UUID(id), pgtype.UUID(in.Actor), in.Operation))
}

func (r Reports) Limited(ctx context.Context, actor value.ID) (bool, error) {
	var limited bool
	err := hasRecentReport(ctx, r.tx, pgtype.UUID(actor)).Scan(&limited)
	return limited, err
}

func (r Reports) Submit(ctx context.Context, in application.Request, region, caseID value.ID) (application.Receipt, error) {
	cmd := in.Command
	return scanReceipt(createReport(ctx, r.tx, createReportParams{Actor: pgtype.UUID(in.Actor), Region: pgtype.UUID(region), CaseID: pgtype.UUID(caseID), TargetType: cmd.TargetType, ID: pgtype.UUID(cmd.ID), Reason: cmd.Reason, Explanation: cmd.Explanation}))
}

func (r Reports) Appeal(ctx context.Context, cmd application.Command, decision value.ID) (application.Receipt, error) {
	out, err := scanReceipt(openAppeal(ctx, r.tx, pgtype.UUID(cmd.ID), pgtype.UUID(decision), cmd.Explanation))
	if errors.Is(err, pgx.ErrNoRows) {
		return application.Receipt{}, application.ErrConflict
	}
	return out, err
}

func (r Reports) Record(ctx context.Context, in application.Request, id value.ID) error {
	_, err := recordRequest(ctx, r.tx, recordRequestParams{Actor: pgtype.UUID(in.Actor), Operation: in.Operation, KeyDigest: in.KeyDigest, CommandDigest: in.CommandDigest, ID: pgtype.UUID(id)})
	return err
}
