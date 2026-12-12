package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) LockPeers(ctx context.Context, actor, peer value.ID) error {
	if err := s.q.LockBlockActor(ctx, pgtype.UUID(actor)); err != nil {
		return err
	}
	return s.q.LockInteractionPair(ctx, sqlc.LockInteractionPairParams{FirstUserID: pgtype.UUID(actor), SecondUserID: pgtype.UUID(peer)})
}

func (s Store) BlockReceipt(ctx context.Context, k command.Request) (*command.BlockRecord, error) {
	row, err := s.q.FindBlockRequest(ctx, sqlc.FindBlockRequestParams{ActorID: pgtype.UUID(k.Actor), Operation: k.Operation, KeyDigest: k.Key})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &command.BlockRecord{ID: value.ID(row.BlockID), Digest: row.CommandDigest, Affected: ids(row.AffectedCaseIds)}, nil
}

func (s Store) SaveBlock(ctx context.Context, k command.Request, r command.BlockRecord) error {
	return s.q.RecordBlockRequest(ctx, sqlc.RecordBlockRequestParams{ActorID: pgtype.UUID(k.Actor), Operation: k.Operation, KeyDigest: k.Key, CommandDigest: r.Digest, BlockID: pgtype.UUID(r.ID), AffectedCaseIds: dbIDs(r.Affected)})
}

func (s Store) CurrentBlock(ctx context.Context, actor, peer value.ID) (value.ID, error) {
	id, err := s.q.ReadDirectionalBlock(ctx, sqlc.ReadDirectionalBlockParams{BlockerID: pgtype.UUID(actor), BlockedUserID: pgtype.UUID(peer)})
	if errors.Is(err, pgx.ErrNoRows) {
		return value.ID{}, nil
	}
	return value.ID(id), err
}

func (s Store) PairCases(ctx context.Context, actor, peer value.ID) ([]value.ID, error) {
	rows, err := s.q.FindPairActiveCases(ctx, sqlc.FindPairActiveCasesParams{ActorID: pgtype.UUID(actor), PeerID: pgtype.UUID(peer)})
	return ids(rows), err
}

func (s Store) RemoveBlock(ctx context.Context, actor, peer value.ID) error {
	return s.q.DeleteDirectionalBlock(ctx, sqlc.DeleteDirectionalBlockParams{BlockerID: pgtype.UUID(actor), BlockedUserID: pgtype.UUID(peer)})
}

func (s Store) InsertBlock(ctx context.Context, actor, peer value.ID) (value.ID, error) {
	id, err := s.q.InsertDirectionalBlock(ctx, sqlc.InsertDirectionalBlockParams{BlockerID: pgtype.UUID(actor), BlockedUserID: pgtype.UUID(peer)})
	return value.ID(id), err
}

func (s Store) RecentInteraction(ctx context.Context, actor, peer value.ID) (bool, error) {
	return s.q.HasRecentInteraction(ctx, sqlc.HasRecentInteractionParams{ActorID: pgtype.UUID(actor), PeerID: pgtype.UUID(peer)})
}

func (s Store) SupersedeMessages(ctx context.Context, actor, peer value.ID) error {
	return s.q.SupersedeBlockedMessages(ctx, sqlc.SupersedeBlockedMessagesParams{ActorID: pgtype.UUID(actor), PeerID: pgtype.UUID(peer)})
}

func (s Store) Affected(ctx context.Context, actor value.ID, affected []value.ID) ([]command.BlockCase, error) {
	rows, err := s.q.ReadBlockAffectedCases(ctx, sqlc.ReadBlockAffectedCasesParams{ActorID: pgtype.UUID(actor), CaseIds: dbIDs(affected)})
	if err != nil {
		return nil, err
	}
	result := make([]command.BlockCase, len(rows))
	for i, r := range rows {
		result[i] = command.BlockCase{ID: value.ID(r.ID), Status: r.Status}
	}
	return result, nil
}
