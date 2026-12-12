package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (r Reports) Discover(ctx context.Context, user value.ID, cmd application.Command) (application.Target, error) {
	var caseID, peer pgtype.UUID
	id, actor := pgtype.UUID(cmd.ID), pgtype.UUID(user)
	var err error
	switch cmd.TargetType {
	case "case":
		caseID = id
		err = caseRegion(ctx, r.tx, id).Scan(&peer)
	case "media":
		err = mediaTarget(ctx, r.tx, id).Scan(&caseID, &peer)
	case "message":
		err = messageTarget(ctx, r.tx, id, actor).Scan(&caseID, &peer)
	case "user":

		peer = id
		err = hasAssignment(ctx, r.tx, actor, peer).Scan(&caseID)
	default:
		return application.Target{}, application.ErrInvalid
	}
	return application.Target{Case: value.ID(caseID), Peer: value.ID(peer)}, err
}

func (r Reports) LockPair(ctx context.Context, actor, peer value.ID) error {
	return sqlc.New(r.tx).LockInteractionPair(ctx, sqlc.LockInteractionPairParams{FirstUserID: pgtype.UUID(actor), SecondUserID: pgtype.UUID(peer)})
}

func (r Reports) LockCase(ctx context.Context, t application.Target, actor value.ID) (value.ID, error) {
	var region pgtype.UUID
	err := reporterCase(ctx, r.tx, pgtype.UUID(t.Case), pgtype.UUID(actor), pgtype.UUID(t.Peer)).Scan(&region)
	return value.ID(region), err
}

func (r Reports) CheckGrant(ctx context.Context, t application.Target, user value.ID, cmd application.Command) error {
	var verifiedID pgtype.UUID
	var err error
	q := sqlc.New(r.tx)
	caseID, actor, peer := pgtype.UUID(t.Case), pgtype.UUID(user), pgtype.UUID(t.Peer)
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
		err = reporterMedia(ctx, r.tx, pgtype.UUID(cmd.ID), caseID).Scan(&verifiedID)
		if err == nil {
			err = visibleMedia(ctx, r.tx, actor, caseID, pgtype.UUID(cmd.ID)).Scan(&verifiedID)
		}
	case "message":
		var grant sqlc.ReadCaseMessageGrantRow
		grant, err = q.ReadCaseMessageGrant(ctx, sqlc.ReadCaseMessageGrantParams{CaseID: caseID, ActorID: actor})
		if err != nil {
			break
		}
		if !grant.Reporter && grant.ResponderID != actor {
			return pgx.ErrNoRows
		}
		err = readMessage(ctx, r.tx, pgtype.UUID(cmd.ID), caseID, grant.Reporter, grant.AssignmentID).Scan(&verifiedID)
	case "user":
		err = checkMessageAccess(ctx, r.tx, caseID, actor, peer).Scan(&verifiedID)
	}
	return err
}
