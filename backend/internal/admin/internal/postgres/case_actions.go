package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func CheckCaseScope(ctx context.Context, tx pgx.Tx, id pgtype.UUID, globalScope bool, regions []pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM public.cases WHERE id=$1 AND ($2::boolean OR region_id=ANY($3::uuid[]))
	)`, id, globalScope, regions)
}

func LockCandidateAccount(ctx context.Context, tx pgx.Tx, id pgtype.UUID, globalScope bool, regions []pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT a.id"+scopedResponderProfile+" FOR SHARE OF a NOWAIT", id, globalScope, regions)
}

func LockCandidateProfile(ctx context.Context, tx pgx.Tx, id pgtype.UUID, globalScope bool, regions []pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT p.user_id"+scopedResponderProfile+" FOR UPDATE OF p", id, globalScope, regions)
}
