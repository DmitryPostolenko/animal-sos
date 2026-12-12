package moderation

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/moderation/internal/postgres"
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
		err = postgres.CaseRegion(ctx, tx, cmd.ID).Scan(&peer)
	case "media":
		err = postgres.MediaTarget(ctx, tx, cmd.ID).Scan(&caseID, &peer)
	case "message":
		err = postgres.MessageTarget(ctx, tx, cmd.ID, actor).Scan(&caseID, &peer)
	case "user":
		if cmd.ID == actor {
			return caseID, region, pgx.ErrNoRows
		}
		peer = cmd.ID
		err = postgres.HasAssignment(ctx, tx, actor, peer).Scan(&caseID)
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
	err = postgres.ReporterCase(ctx, tx, caseID, actor, peer).Scan(&region)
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
		err = postgres.ReporterMedia(ctx, tx, cmd.ID, caseID).Scan(&verifiedID)
		if err == nil {
			err = postgres.VisibleMedia(ctx, tx, actor, caseID, cmd.ID).Scan(&verifiedID)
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
		err = postgres.ReadMessage(ctx, tx, cmd.ID, caseID, grant.Reporter, grant.AssignmentID).Scan(&verifiedID)
	case "user":
		err = postgres.CheckMessageAccess(ctx, tx, caseID, actor, peer).Scan(&verifiedID)
	}
	return caseID, region, err
}
