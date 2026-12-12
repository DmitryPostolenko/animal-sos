package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func PruneRequests(ctx context.Context, pool *pgxpool.Pool) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, "DELETE FROM public.report_requests WHERE expires_at<=statement_timestamp()")
}

func LockDecision(ctx context.Context, tx pgx.Tx, id pgtype.UUID, actor pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT current_decision_id FROM public.reports
            WHERE id=$1 AND reporter_id=$2 FOR UPDATE`, id, actor)
}

func ReadRequest(ctx context.Context, tx pgx.Tx, actor pgtype.UUID, operation string, kd []byte) pgx.Row {
	return tx.QueryRow(ctx, `SELECT result_id,command_digest FROM public.report_requests WHERE actor_id=$1
        AND operation=$2 AND key_digest=$3 AND expires_at>clock_timestamp()`, actor, operation, kd)
}

func ReadReceipt(ctx context.Context, tx pgx.Tx, result pgtype.UUID, actor pgtype.UUID, operation string) pgx.Row {
	query := `SELECT id,status FROM public.reports WHERE id=$1 AND reporter_id=$2`
	if operation == "appeal" {
		query = `SELECT a.id,a.status FROM public.report_appeals a JOIN public.reports r ON r.id=a.report_id WHERE a.id=$1 AND r.reporter_id=$2`
	}
	return tx.QueryRow(ctx, query, result, actor)
}

func HasRecentReport(ctx context.Context, tx pgx.Tx, actor pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.reports WHERE reporter_id=$1
            AND created_at>clock_timestamp()-interval '1 minute' LIMIT 1 OFFSET 29)`, actor)
}

type CreateReportParams struct {
	Actor       pgtype.UUID
	Region      pgtype.UUID
	CaseID      pgtype.UUID
	TargetType  string
	ID          pgtype.UUID
	Reason      string
	Explanation *string
}

func CreateReport(ctx context.Context, tx pgx.Tx, p CreateReportParams) pgx.Row {
	return tx.QueryRow(ctx, `INSERT INTO public.reports(reporter_id,region_id,case_id,target_type,target_id,category,explanation)
            VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id,status`, p.Actor, p.Region, p.CaseID, p.TargetType, p.ID, p.Reason, p.Explanation)
}

func OpenAppeal(ctx context.Context, tx pgx.Tx, id pgtype.UUID, decision pgtype.UUID, explanation *string) pgx.Row {
	return tx.QueryRow(ctx, `INSERT INTO public.report_appeals(report_id,decision_id,explanation)
            VALUES($1,$2,$3) ON CONFLICT (decision_id) DO NOTHING RETURNING id,status`, id, decision, explanation)
}

type RecordRequestParams struct {
	Actor         pgtype.UUID
	Operation     string
	KeyDigest     []byte
	CommandDigest []byte
	ID            pgtype.UUID
}

func RecordRequest(ctx context.Context, tx pgx.Tx, p RecordRequestParams) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `INSERT INTO public.report_requests(actor_id,operation,key_digest,command_digest,result_id)
        VALUES($1,$2,$3,$4,$5) ON CONFLICT(actor_id,operation,key_digest) DO UPDATE
        SET command_digest=EXCLUDED.command_digest,result_id=EXCLUDED.result_id,expires_at=EXCLUDED.expires_at`, p.Actor, p.Operation, p.KeyDigest, p.CommandDigest, p.ID)
}
