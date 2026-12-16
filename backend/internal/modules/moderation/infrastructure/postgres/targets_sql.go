package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func caseRegion(ctx context.Context, tx pgx.Tx, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT author_id FROM public.cases WHERE id=$1", id)
}

func mediaTarget(ctx context.Context, tx pgx.Tx, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT case_id,owner_id FROM public.case_media WHERE id=$1", id)
}

func messageTarget(ctx context.Context, tx pgx.Tx, id pgtype.UUID, actor pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT c.id,CASE WHEN c.author_id=$2 THEN a.responder_id ELSE c.author_id END
            FROM public.case_messages m JOIN public.cases c ON c.id=m.case_id
            JOIN public.case_assignments a ON a.id=m.assignment_id WHERE m.id=$1`, id, actor)
}

func hasAssignment(ctx context.Context, tx pgx.Tx, actor pgtype.UUID, peer pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT c.id FROM public.case_assignments a JOIN public.cases c ON c.id=a.case_id
            JOIN public.responder_case_matches m ON m.case_id=c.id AND m.responder_id=a.responder_id
            WHERE a.ended_at IS NULL AND c.visibility<>'hidden' AND c.status IN ('accepted','in_progress')
            AND ((c.author_id=$1 AND a.responder_id=$2) OR (c.author_id=$2 AND a.responder_id=$1))
            ORDER BY a.started_at DESC,a.id DESC LIMIT 1`, actor, peer)
}

func reporterCase(ctx context.Context, tx pgx.Tx, caseID pgtype.UUID, actor pgtype.UUID, peer pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT c.region_id FROM public.cases c JOIN public.service_regions r ON r.id=c.region_id
        JOIN public.identity_accounts owner ON owner.id=c.author_id
        WHERE c.id=$1 AND owner.status='active' AND c.visibility<>'hidden'
        AND NOT EXISTS(SELECT 1 FROM public.user_blocks WHERE (blocker_id=$2 AND blocked_user_id=$3)
            OR (blocker_id=$3 AND blocked_user_id=$2)) FOR SHARE OF c,r`, caseID, actor, peer)
}

func reporterMedia(ctx context.Context, tx pgx.Tx, id pgtype.UUID, caseID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT id FROM public.case_media WHERE id=$1 AND case_id=$2 FOR SHARE", id, caseID)
}

func visibleMedia(ctx context.Context, tx pgx.Tx, actor pgtype.UUID, caseID pgtype.UUID, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT id FROM public.mobile_case_media($1,$2) WHERE id=$3", actor, caseID, id)
}

func readMessage(ctx context.Context, tx pgx.Tx, id pgtype.UUID, caseID pgtype.UUID, reporter bool, assignmentID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT m.id FROM public.case_messages m JOIN public.case_message_history h ON h.id=m.id
            WHERE m.id=$1 AND m.case_id=$2 AND m.moderation_state='visible'
            AND (($3 AND h.reporter_visible) OR (NOT $3 AND h.assignment_id=$4))
            FOR SHARE OF m`, id, caseID, reporter, assignmentID)
}

func checkMessageAccess(ctx context.Context, tx pgx.Tx, caseID pgtype.UUID, actor pgtype.UUID, peer pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT a.id FROM public.cases c JOIN public.case_assignments a ON a.case_id=c.id
            JOIN public.responder_case_matches m ON m.case_id=c.id AND m.responder_id=a.responder_id
            JOIN public.identity_accounts other ON other.id=$3 AND other.status='active'
            WHERE c.id=$1 AND a.ended_at IS NULL AND c.status IN ('accepted','in_progress')
            AND ((c.author_id=$2 AND a.responder_id=$3) OR (c.author_id=$3 AND a.responder_id=$2))`, caseID, actor, peer)
}
