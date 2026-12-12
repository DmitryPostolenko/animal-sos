package postgres

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) CheckStepUp(ctx context.Context, stepUpUntil *time.Time) (bool, error) {
	row := s.tx.QueryRow(ctx, "SELECT $1::timestamptz > clock_timestamp()", stepUpUntil)
	var out bool
	err := row.Scan(&out)
	return out, dbtx.Result(err)
}

func (s Store) ExpireRequest(ctx context.Context, actorID value.ID, operation string, keyDigest []byte) error {
	_, err := s.tx.Exec(ctx, `
		DELETE FROM public.staff_directory_requests
		WHERE actor_id = $1 AND operation = $2 AND key_digest = $3 AND expires_at <= statement_timestamp()`, pgtype.UUID(actorID), operation, keyDigest)
	return err
}

func (s Store) ReadRequest(ctx context.Context, actorID value.ID, operation string, keyDigest []byte) (application.ReadRequestResult, error) {
	row := s.tx.QueryRow(ctx, `
		SELECT command_digest, result_id FROM public.staff_directory_requests
		WHERE actor_id = $1 AND operation = $2 AND key_digest = $3`, pgtype.UUID(actorID), operation, keyDigest)
	var out application.ReadRequestResult
	err := row.Scan(&out.Digest, (*pgtype.UUID)(&out.ID))
	return out, dbtx.Result(err)
}

func (s Store) RecordRequest(ctx context.Context, p application.RecordRequestParams) error {
	_, err := s.tx.Exec(ctx, `
		INSERT INTO public.staff_directory_requests (actor_id, operation, key_digest, command_digest, result_id)
		VALUES ($1, $2, $3, $4, $5)`, pgtype.UUID(p.ActorID), p.Operation, p.KeyDigest, p.CommandDigest, pgtype.UUID(p.ResultID))
	return err
}
