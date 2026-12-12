package command

import (
	"context"
	"crypto/hmac"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/domain"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type BlockCase struct {
	ID     value.ID `json:"id"`
	Status string   `json:"status"`
}

type BlockResult struct {
	Blocked       bool        `json:"blocked"`
	AffectedCases []BlockCase `json:"affected_cases"`
}

const (
	BlockOperation   = "block"
	UnblockOperation = "unblock"
)

type BlockRecord struct {
	ID       value.ID
	Digest   []byte
	Affected []value.ID
}

type BlockStore interface {
	ActorStore
	CaseLocks
	RevokeStore
	LockPeers(context.Context, value.ID, value.ID) error
	BlockReceipt(context.Context, Request) (*BlockRecord, error)
	CurrentBlock(context.Context, value.ID, value.ID) (value.ID, error)
	RemoveBlock(context.Context, value.ID, value.ID) error
	InsertBlock(context.Context, value.ID, value.ID) (value.ID, error)
	RecentInteraction(context.Context, value.ID, value.ID) (bool, error)
	PairCases(context.Context, value.ID, value.ID) ([]value.ID, error)
	Active(context.Context, value.ID) (ContactGrant, error)
	SupersedeMessages(context.Context, value.ID, value.ID) error
	SaveBlock(context.Context, Request, BlockRecord) error
	Affected(context.Context, value.ID, []value.ID) ([]BlockCase, error)
}

type Block struct {
	Work   application.Work[BlockStore]
	Digest application.Digest
}

func (s Block) Execute(ctx context.Context, credentials identity.Credentials, operation, key string, peer value.ID) (BlockResult, error) {
	return application.Execute(ctx, s.Work, credentials, true, func(ctx context.Context, r BlockStore, actor value.ID) (BlockResult, error) {
		var result BlockResult
		if operation != UnblockOperation && (operation != BlockOperation || actor == peer) {
			return result, contract.ErrInvalid
		}
		if err := r.LockPeers(ctx, actor, peer); err != nil {
			return result, err
		}
		k := Request{ReceiptKey: ReceiptKey{Actor: actor, Key: s.Digest("pair-block-key-v1", []byte(key))}, Operation: operation}
		digest := s.Digest("pair-block-command-v1", peer.Bytes[:])
		replay, err := r.BlockReceipt(ctx, k)
		if err != nil {
			return result, err
		}
		if replay != nil {
			if !hmac.Equal(replay.Digest, digest) {
				return result, contract.ErrKeyReused
			}
			if operation == UnblockOperation {
				return result, nil
			}
			id, err := r.CurrentBlock(ctx, actor, peer)
			if err != nil {
				return result, err
			}
			if !id.Valid || id != replay.ID {
				return result, contract.ErrBlockChanged
			}
			return readBlock(ctx, r, actor, replay.Affected)
		}
		record := BlockRecord{Digest: digest}
		if operation == UnblockOperation {
			err = r.RemoveBlock(ctx, actor, peer)
		} else {
			record.ID, record.Affected, err = establish(ctx, r, actor, peer)
		}
		if err != nil {
			return result, err
		}
		if err = r.SaveBlock(ctx, k, record); err != nil {
			return result, err
		}
		if operation == UnblockOperation {
			return result, nil
		}
		return readBlock(ctx, r, actor, record.Affected)
	})
}

func readBlock(ctx context.Context, r BlockStore, actor value.ID, ids []value.ID) (BlockResult, error) {
	result := BlockResult{Blocked: true, AffectedCases: []BlockCase{}}
	if len(ids) == 0 {
		return result, nil
	}
	rows, err := r.Affected(ctx, actor, ids)
	if err != nil {
		return BlockResult{}, err
	}
	result.AffectedCases = append(result.AffectedCases, rows...)
	return result, nil
}

func establish(ctx context.Context, r BlockStore, actor, peer value.ID) (value.ID, []value.ID, error) {
	var absent value.ID
	existing, err := r.CurrentBlock(ctx, actor, peer)
	if err != nil || existing.Valid {
		return existing, nil, err
	}
	known, err := r.RecentInteraction(ctx, actor, peer)
	if err != nil {
		return absent, nil, err
	}
	if !known {
		return absent, nil, contract.ErrNotFound
	}
	ids, err := r.PairCases(ctx, actor, peer)
	if err != nil {
		return absent, nil, err
	}
	var matches []GrantRef
	for _, id := range ids {
		row, err := r.LockCase(ctx, id, false)
		if err != nil {
			return absent, nil, err
		}
		active, err := r.Active(ctx, id)
		if err != nil {
			return absent, nil, err
		}
		if !active.ID.Valid {
			continue
		}
		if row.AuthorID == actor && active.ResponderID == peer || row.AuthorID == peer && active.ResponderID == actor {
			matches = append(matches, GrantRef{CaseID: id, AssignmentID: active.ID})
		}
	}
	block, err := r.InsertBlock(ctx, actor, peer)
	if err != nil {
		return absent, nil, err
	}
	at, err := r.Clock(ctx)
	if err != nil {
		return absent, nil, err
	}
	affected := make([]value.ID, 0, len(matches))
	for _, ref := range matches {
		if err := revoke(ctx, r, ref.CaseID, ref.AssignmentID, actor, domain.Blocked, at); err != nil {
			return absent, nil, err
		}
		affected = append(affected, ref.CaseID)
	}
	return block, affected, r.SupersedeMessages(ctx, actor, peer)
}
