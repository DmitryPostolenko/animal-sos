package moderation

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Discover only technical IDs, then lock in the same pair-before-case order as
// assignments and blocking. The subsequent grant read sees changes that won the lock.
func reportTarget(ctx context.Context, tx pgx.Tx, actor pgtype.UUID, cmd command) (pgtype.UUID, pgtype.UUID, error) {
	var caseID, peer, region, verifiedID pgtype.UUID
	var err error
	switch cmd.TargetType {
	case "case":
		caseID = cmd.ID
		err = tx.QueryRow(ctx, "SELECT author_id FROM public.cases WHERE id=$1", cmd.ID).Scan(&peer)
	case "media":
		err = tx.QueryRow(ctx, "SELECT case_id,owner_id FROM public.case_media WHERE id=$1", cmd.ID).Scan(&caseID, &peer)
	case "message":
		err = tx.QueryRow(ctx, `SELECT c.id,CASE WHEN c.author_id=$2 THEN a.responder_id ELSE c.author_id END
            FROM public.case_messages m JOIN public.cases c ON c.id=m.case_id
            JOIN public.case_assignments a ON a.id=m.assignment_id WHERE m.id=$1`, cmd.ID, actor).Scan(&caseID, &peer)
	case "user":
		if cmd.ID == actor {
			return caseID, region, pgx.ErrNoRows
		}
		peer = cmd.ID
		err = tx.QueryRow(ctx, `SELECT c.id FROM public.case_assignments a JOIN public.cases c ON c.id=a.case_id
            JOIN public.responder_case_matches m ON m.case_id=c.id AND m.responder_id=a.responder_id
            WHERE a.ended_at IS NULL AND c.visibility<>'hidden' AND c.status IN ('accepted','in_progress')
            AND ((c.author_id=$1 AND a.responder_id=$2) OR (c.author_id=$2 AND a.responder_id=$1))
            ORDER BY a.started_at DESC,a.id DESC LIMIT 1`, actor, peer).Scan(&caseID)
	default:
		return caseID, region, invalid
	}
	if err != nil {
		return caseID, region, err
	}
	q := sqlc.New(tx)
	if peer != actor {
		if err = q.LockInteractionPair(ctx, sqlc.LockInteractionPairParams{FirstUserID: actor, SecondUserID: peer}); err != nil {
			return caseID, region, err
		}
	}
	// Region is derived from the locked context, never from the client's input.
	err = tx.QueryRow(ctx, `SELECT c.region_id FROM public.cases c JOIN public.service_regions r ON r.id=c.region_id
        JOIN public.identity_accounts owner ON owner.id=c.author_id
        WHERE c.id=$1 AND owner.status='active' AND c.visibility<>'hidden'
        AND NOT EXISTS(SELECT 1 FROM public.user_blocks WHERE (blocker_id=$2 AND blocked_user_id=$3)
            OR (blocker_id=$3 AND blocked_user_id=$2)) FOR SHARE OF c,r`, caseID, actor, peer).Scan(&region)
	if err != nil {
		return caseID, region, err
	}
	switch cmd.TargetType {
	case "case":
		_, err = q.ReadCaseGrant(ctx, sqlc.ReadCaseGrantParams{CaseID: caseID, ActorID: actor})
		if errors.Is(err, pgx.ErrNoRows) {
			var rows []sqlc.ReadClosedAssigneeCasesRow
			rows, err = q.ReadClosedAssigneeCases(ctx, sqlc.ReadClosedAssigneeCasesParams{CaseID: caseID, ActorID: actor, PageSize: 1})
			if err == nil && len(rows) == 0 {
				err = pgx.ErrNoRows
			}
		}
	case "media":
		err = tx.QueryRow(ctx, "SELECT id FROM public.case_media WHERE id=$1 AND case_id=$2 FOR SHARE", cmd.ID, caseID).Scan(&verifiedID)
		if err == nil {
			err = tx.QueryRow(ctx, "SELECT id FROM public.mobile_case_media($1,$2) WHERE id=$3", actor, caseID, cmd.ID).Scan(&verifiedID)
		}
	case "message":
		var grant sqlc.ReadCaseMessageGrantRow
		grant, err = q.ReadCaseMessageGrant(ctx, sqlc.ReadCaseMessageGrantParams{CaseID: caseID, ActorID: actor})
		if err != nil {
			break
		}
		if !grant.Reporter && grant.ResponderID != actor {
			return caseID, region, pgx.ErrNoRows
		}
		err = tx.QueryRow(ctx, `SELECT m.id FROM public.case_messages m JOIN public.case_message_history h ON h.id=m.id
            WHERE m.id=$1 AND m.case_id=$2 AND m.moderation_state='visible'
            AND (($3 AND h.reporter_visible) OR (NOT $3 AND h.assignment_id=$4))
            FOR SHARE OF m`, cmd.ID, caseID, grant.Reporter, grant.AssignmentID).Scan(&verifiedID)
	case "user":
		err = tx.QueryRow(ctx, `SELECT a.id FROM public.cases c JOIN public.case_assignments a ON a.case_id=c.id
            JOIN public.responder_case_matches m ON m.case_id=c.id AND m.responder_id=a.responder_id
            JOIN public.identity_accounts other ON other.id=$3 AND other.status='active'
            WHERE c.id=$1 AND a.ended_at IS NULL AND c.status IN ('accepted','in_progress')
            AND ((c.author_id=$2 AND a.responder_id=$3) OR (c.author_id=$3 AND a.responder_id=$2))`, caseID, actor, peer).Scan(&verifiedID)
	}
	return caseID, region, err
}
