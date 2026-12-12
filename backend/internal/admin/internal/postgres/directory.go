package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func CheckStepUp(ctx context.Context, tx pgx.Tx, stepUpUntil pgtype.Timestamptz) pgx.Row {
	return tx.QueryRow(ctx, "SELECT $1::timestamptz > clock_timestamp()", stepUpUntil)
}

func ExpireRequest(ctx context.Context, tx pgx.Tx, actorID pgtype.UUID, operation string, keyDigest []byte) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `
		DELETE FROM public.staff_directory_requests
		WHERE actor_id = $1 AND operation = $2 AND key_digest = $3 AND expires_at <= statement_timestamp()`, actorID, operation, keyDigest)
}

func ReadRequest(ctx context.Context, tx pgx.Tx, actorID pgtype.UUID, operation string, keyDigest []byte) pgx.Row {
	return tx.QueryRow(ctx, `
		SELECT command_digest, result_id FROM public.staff_directory_requests
		WHERE actor_id = $1 AND operation = $2 AND key_digest = $3`, actorID, operation, keyDigest)
}

type RecordRequestParams struct {
	ActorID       pgtype.UUID
	Operation     string
	KeyDigest     []byte
	CommandDigest []byte
	ResultID      pgtype.UUID
}

func RecordRequest(ctx context.Context, tx pgx.Tx, p RecordRequestParams) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `
		INSERT INTO public.staff_directory_requests (actor_id, operation, key_digest, command_digest, result_id)
		VALUES ($1, $2, $3, $4, $5)`, p.ActorID, p.Operation, p.KeyDigest, p.CommandDigest, p.ResultID)
}
