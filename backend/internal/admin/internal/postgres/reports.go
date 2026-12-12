package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// Keep the appeal that reopened an item visible until its next final decision.
const latestAppeal = `a.report_id=r.id AND (r.current_decision_id IS NULL OR a.decision_id=r.current_decision_id)
    ORDER BY a.created_at DESC,a.id DESC LIMIT 1`

type ReportPageParams struct {
	GlobalScope bool
	Regions     []pgtype.UUID
	RegionID    pgtype.UUID
	Status      string
	Kind        string
	State       string
	After       pgtype.UUID
	Limit       int
}

func ReportPage(ctx context.Context, tx pgx.Tx, p ReportPageParams) (pgx.Rows, error) {
	return tx.Query(ctx, `SELECT r.id,coalesce(c.region_id,r.region_id),r.target_type,r.target_id,r.category,r.status,
        r.created_at,appeal.status FROM public.reports r LEFT JOIN public.cases c ON c.id=r.case_id
        LEFT JOIN LATERAL(SELECT a.status FROM public.report_appeals a WHERE `+latestAppeal+`) appeal ON true
        WHERE ($1 OR coalesce(c.region_id,r.region_id)=ANY($2::uuid[]))
        AND ($3::uuid IS NULL OR coalesce(c.region_id,r.region_id)=$3)
        AND ($4::text='' OR r.status=$4) AND ($5::text='' OR r.target_type=$5)
        AND ($6::text='' OR appeal.status=$6) AND ($7::uuid IS NULL OR r.id>$7) ORDER BY r.id LIMIT $8`, p.GlobalScope, p.Regions, p.RegionID, p.Status, p.Kind, p.State, p.After, p.Limit)
}

func ReportCase(ctx context.Context, tx pgx.Tx, id pgtype.UUID, globalScope bool, regions []pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT r.id,coalesce(c.region_id,r.region_id),r.reporter_id,r.current_decision_id,r.status,r.case_id
        FROM public.reports r LEFT JOIN public.cases c ON c.id=r.case_id
        WHERE r.id=$1 AND ($2 OR coalesce(c.region_id,r.region_id)=ANY($3::uuid[])) FOR UPDATE OF r`, id, globalScope, regions)
}

func LockReportCase(ctx context.Context, tx pgx.Tx, caseID pgtype.UUID, globalScope bool, regions []pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT region_id FROM public.cases WHERE id=$1
            AND ($2 OR region_id=ANY($3::uuid[])) FOR SHARE`, caseID, globalScope, regions)
}

func ReportDetail(ctx context.Context, tx pgx.Tx, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT target_type,target_id,category,created_at,explanation FROM public.reports WHERE id=$1`, id)
}

func LatestAppeal(ctx context.Context, tx pgx.Tx, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT a.id,a.status,a.explanation,a.created_at FROM public.reports r
            JOIN public.report_appeals a ON a.report_id=r.id WHERE r.id=$1 AND `+latestAppeal, id)
}

func InsertDecision(ctx context.Context, tx pgx.Tx, id pgtype.UUID, action string, actor pgtype.UUID, reason string) pgx.Row {
	return tx.QueryRow(ctx, `INSERT INTO public.report_decisions(report_id,action,actor_id,reason)
            VALUES($1,$2,$3,$4) RETURNING id`, id, action, actor, reason)
}

func DecideReport(ctx context.Context, tx pgx.Tx, id pgtype.UUID, action string, decisionID pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.reports SET status=CASE WHEN $2::text='uphold' THEN 'resolved' ELSE 'dismissed' END,
            current_decision_id=$3 WHERE id=$1`, id, action, decisionID)
}

func SendDecision(ctx context.Context, tx pgx.Tx, owner pgtype.UUID, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `INSERT INTO public.moderation_notices(recipient_id,report_id,message_key)
            VALUES($1,$2,'reports.review_complete')`, owner, id)
}

func ReadDecision(ctx context.Context, tx pgx.Tx, id pgtype.UUID, rId pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT id,report_id,CASE WHEN action='uphold' THEN 'resolved' ELSE 'dismissed' END,
        action,actor_id,decided_at FROM public.report_decisions WHERE id=$1 AND report_id=$2`, id, rId)
}

func LockAppeal(ctx context.Context, tx pgx.Tx, replay pgtype.UUID, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT id,status FROM public.report_appeals WHERE id=$1 AND report_id=$2", replay, id)
}

type DecideAppealParams struct {
	ID       pgtype.UUID
	Decision pgtype.UUID
	Action   string
	Actor    pgtype.UUID
	Reason   string
}

func DecideAppeal(ctx context.Context, tx pgx.Tx, p DecideAppealParams) pgx.Row {
	return tx.QueryRow(ctx, `UPDATE public.report_appeals SET action=$3,actor_id=$4,reason=$5,decided_at=clock_timestamp(),
        status=CASE WHEN $3='affirm' THEN 'dismissed' ELSE 'resolved' END
        WHERE report_id=$1 AND decision_id=$2 AND status='pending_review' RETURNING id,status`, p.ID, p.Decision, p.Action, p.Actor, p.Reason)
}

func ApplyAppeal(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, "UPDATE public.reports SET status='pending_review',current_decision_id=NULL WHERE id=$1", id)
}

func FindReportReply(ctx context.Context, tx pgx.Tx, replay pgtype.UUID, owner pgtype.UUID, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT id,'queued',created_at FROM public.moderation_notices
            WHERE id=$1 AND recipient_id=$2 AND report_id=$3`, replay, owner, id)
}

func InsertReportReply(ctx context.Context, tx pgx.Tx, owner pgtype.UUID, id pgtype.UUID, key string) pgx.Row {
	return tx.QueryRow(ctx, `INSERT INTO public.moderation_notices(recipient_id,report_id,message_key) VALUES($1,$2,$3)
        RETURNING id,'queued',created_at`, owner, id, key)
}
