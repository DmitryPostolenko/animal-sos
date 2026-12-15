package staff

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Keep the appeal that reopened an item visible until its next final decision.
const latestAppeal = `a.report_id=r.id AND (r.current_decision_id IS NULL OR a.decision_id=r.current_decision_id)
    ORDER BY a.created_at DESC,a.id DESC LIMIT 1`

func (s Store) ReportPage(ctx context.Context, p contract.StaffReportPageParams) ([]contract.ReportSummary, error) {
	rows, err := s.tx.Query(ctx, `SELECT r.id,coalesce(c.region_id,r.region_id),r.target_type,r.target_id,r.category,r.status,
        r.created_at,appeal.status FROM public.reports r LEFT JOIN public.cases c ON c.id=r.case_id
        LEFT JOIN LATERAL(SELECT a.status FROM public.report_appeals a WHERE `+latestAppeal+`) appeal ON true
        WHERE ($1 OR coalesce(c.region_id,r.region_id)=ANY($2::uuid[]))
        AND ($3::uuid IS NULL OR coalesce(c.region_id,r.region_id)=$3)
        AND ($4::text='' OR r.status=$4) AND ($5::text='' OR r.target_type=$5)
        AND ($6::text='' OR appeal.status=$6) AND ($7::uuid IS NULL OR r.id>$7) ORDER BY r.id LIMIT $8`, p.GlobalScope, dbtx.UUIDs(p.Regions), pgtype.UUID(p.RegionID), p.Status, p.Kind, p.State, pgtype.UUID(p.After), p.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]contract.ReportSummary{}, rows, func(row pgx.CollectableRow) (contract.ReportSummary, error) {
		var out contract.ReportSummary
		err := row.Scan((*pgtype.UUID)(&out.ID), (*pgtype.UUID)(&out.Region), &out.Type, (*pgtype.UUID)(&out.Target), &out.Category, &out.Status, &out.Created, &out.Appeal)
		return out, err
	})
}

func (s Store) ReportCase(ctx context.Context, id value.ID, globalScope bool, regions []value.ID) (contract.StaffReportCaseResult, error) {
	row := s.tx.QueryRow(ctx, `SELECT r.id,coalesce(c.region_id,r.region_id),r.reporter_id,r.current_decision_id,r.status,r.case_id
        FROM public.reports r LEFT JOIN public.cases c ON c.id=r.case_id
        WHERE r.id=$1 AND ($2 OR coalesce(c.region_id,r.region_id)=ANY($3::uuid[])) FOR UPDATE OF r`, pgtype.UUID(id), globalScope, dbtx.UUIDs(regions))
	var out contract.StaffReportCaseResult
	err := row.Scan((*pgtype.UUID)(&out.ID), (*pgtype.UUID)(&out.Region), (*pgtype.UUID)(&out.Owner), (*pgtype.UUID)(&out.Decision), &out.Status, (*pgtype.UUID)(&out.CaseID))
	return out, dbtx.Result(err)
}

func (s Store) LockReportCase(ctx context.Context, caseID value.ID, globalScope bool, regions []value.ID) (value.ID, error) {
	row := s.tx.QueryRow(ctx, `SELECT region_id FROM public.cases WHERE id=$1
            AND ($2 OR region_id=ANY($3::uuid[])) FOR SHARE`, pgtype.UUID(caseID), globalScope, dbtx.UUIDs(regions))
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s Store) ReportDetail(ctx context.Context, id value.ID) (contract.StaffReportDetailResult, error) {
	row := s.tx.QueryRow(ctx, `SELECT target_type,target_id,category,created_at,explanation FROM public.reports WHERE id=$1`, pgtype.UUID(id))
	var out contract.StaffReportDetailResult
	err := row.Scan(&out.Type, (*pgtype.UUID)(&out.Target), &out.Category, &out.Created, &out.Explanation)
	return out, dbtx.Result(err)
}

func (s Store) LatestAppeal(ctx context.Context, id value.ID) (contract.StaffLatestAppealResult, error) {
	row := s.tx.QueryRow(ctx, `SELECT a.id,a.status,a.explanation,a.created_at FROM public.reports r
            JOIN public.report_appeals a ON a.report_id=r.id WHERE r.id=$1 AND `+latestAppeal, pgtype.UUID(id))
	var out contract.StaffLatestAppealResult
	err := row.Scan((*pgtype.UUID)(&out.ID), &out.Status, &out.Explanation, &out.Created)
	return out, dbtx.Result(err)
}

func (s Store) DecideReport(ctx context.Context, p contract.DecideReportParams) (contract.ReportDecision, error) {
	return application.DecideReport(ctx, reportDecisionStore{s}, p)
}

// Only the report decision application coordinates these writes.
type reportDecisionStore struct{ Store }

func (s reportDecisionStore) InsertDecision(ctx context.Context, id value.ID, action string, actor value.ID, reason string) (value.ID, error) {
	row := s.tx.QueryRow(ctx, `INSERT INTO public.report_decisions(report_id,action,actor_id,reason)
            VALUES($1,$2,$3,$4) RETURNING id`, pgtype.UUID(id), action, pgtype.UUID(actor), reason)
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s reportDecisionStore) SetDecision(ctx context.Context, id value.ID, action string, decisionID value.ID) error {
	_, err := s.tx.Exec(ctx, `UPDATE public.reports SET status=CASE WHEN $2::text='uphold' THEN 'resolved' ELSE 'dismissed' END,
            current_decision_id=$3 WHERE id=$1`, pgtype.UUID(id), action, pgtype.UUID(decisionID))
	return err
}

func (s reportDecisionStore) QueueDecisionNotice(ctx context.Context, owner value.ID, id value.ID) error {
	_, err := s.tx.Exec(ctx, `INSERT INTO public.moderation_notices(recipient_id,report_id,message_key)
            VALUES($1,$2,'reports.review_complete')`, pgtype.UUID(owner), pgtype.UUID(id))
	return err
}

func (s Store) ReadDecision(ctx context.Context, id value.ID, reportID value.ID) (contract.ReportDecision, error) {
	row := s.tx.QueryRow(ctx, `SELECT id,report_id,CASE WHEN action='uphold' THEN 'resolved' ELSE 'dismissed' END,
        action,actor_id,decided_at FROM public.report_decisions WHERE id=$1 AND report_id=$2`, pgtype.UUID(id), pgtype.UUID(reportID))
	var out contract.ReportDecision
	err := row.Scan((*pgtype.UUID)(&out.ID), (*pgtype.UUID)(&out.Report), &out.Status, &out.Action, (*pgtype.UUID)(&out.Actor), &out.Decided)
	return out, dbtx.Result(err)
}

func (s Store) ReadAppealDecision(ctx context.Context, appeal value.ID, report value.ID) (contract.AppealDecision, error) {
	row := s.tx.QueryRow(ctx, "SELECT id,status FROM public.report_appeals WHERE id=$1 AND report_id=$2", pgtype.UUID(appeal), pgtype.UUID(report))
	var out contract.AppealDecision
	err := row.Scan((*pgtype.UUID)(&out.ID), &out.Status)
	return out, dbtx.Result(err)
}

func (s Store) DecideAppeal(ctx context.Context, p contract.DecideAppealParams) (contract.AppealDecision, error) {
	return application.DecideAppeal(ctx, appealDecisionStore{s.tx}, p)
}

type appealDecisionStore struct{ tx pgx.Tx }

func (s appealDecisionStore) ResolvePendingAppeal(ctx context.Context, p contract.DecideAppealParams) (contract.AppealDecision, error) {
	row := s.tx.QueryRow(ctx, `UPDATE public.report_appeals SET action=$3,actor_id=$4,reason=$5,decided_at=clock_timestamp(),
        status=CASE WHEN $3='affirm' THEN 'dismissed' ELSE 'resolved' END
        WHERE report_id=$1 AND decision_id=$2 AND status='pending_review' RETURNING id,status`, pgtype.UUID(p.Report), pgtype.UUID(p.Decision), p.Action, pgtype.UUID(p.Actor), p.Reason)
	var out contract.AppealDecision
	err := row.Scan((*pgtype.UUID)(&out.ID), &out.Status)
	return out, dbtx.Result(err)
}

func (s appealDecisionStore) ReopenReport(ctx context.Context, id value.ID) error {
	_, err := s.tx.Exec(ctx, "UPDATE public.reports SET status='pending_review',current_decision_id=NULL WHERE id=$1", pgtype.UUID(id))
	return err
}

func (s Store) FindReportReply(ctx context.Context, notice value.ID, reporter value.ID, report value.ID) (contract.ReportReply, error) {
	row := s.tx.QueryRow(ctx, `SELECT id,'queued',created_at FROM public.moderation_notices
            WHERE id=$1 AND recipient_id=$2 AND report_id=$3`, pgtype.UUID(notice), pgtype.UUID(reporter), pgtype.UUID(report))
	var out contract.ReportReply
	err := row.Scan((*pgtype.UUID)(&out.ID), &out.State, &out.Created)
	return out, dbtx.Result(err)
}

func (s Store) QueueReportReply(ctx context.Context, p contract.QueueReportReplyParams) (contract.ReportReply, error) {
	return application.QueueReportReply(ctx, reportReplyStore{s.tx}, p)
}

type reportReplyStore struct{ tx pgx.Tx }

func (s reportReplyStore) InsertReportReply(ctx context.Context, reporter value.ID, report value.ID, messageKey string) (contract.ReportReply, error) {
	row := s.tx.QueryRow(ctx, `INSERT INTO public.moderation_notices(recipient_id,report_id,message_key) VALUES($1,$2,$3)
        RETURNING id,'queued',created_at`, pgtype.UUID(reporter), pgtype.UUID(report), messageKey)
	var out contract.ReportReply
	err := row.Scan((*pgtype.UUID)(&out.ID), &out.State, &out.Created)
	return out, dbtx.Result(err)
}
