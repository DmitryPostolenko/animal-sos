package command

import (
	"context"
	"slices"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type blocks struct {
	coordination
	block           value.ID
	receipt         *BlockRecord
	known           bool
	revokedMessages int
}

func (s *blocks) LockPeers(context.Context, value.ID, value.ID) error {
	s.locks = append(s.locks, "peers")
	return nil
}

func (s *blocks) BlockReceipt(context.Context, Request) (*BlockRecord, error) { return s.receipt, nil }
func (s *blocks) CurrentBlock(context.Context, value.ID, value.ID) (value.ID, error) {
	return s.block, nil
}

func (s *blocks) RemoveBlock(context.Context, value.ID, value.ID) error {
	s.block = value.ID{}
	return nil
}

func (s *blocks) InsertBlock(context.Context, value.ID, value.ID) (value.ID, error) {
	s.block = grantID
	return grantID, nil
}

func (s *blocks) RecentInteraction(context.Context, value.ID, value.ID) (bool, error) {
	return s.known, nil
}

func (s *blocks) PairCases(context.Context, value.ID, value.ID) ([]value.ID, error) {
	return []value.ID{caseID}, nil
}

func (s *blocks) SupersedeMessages(context.Context, value.ID, value.ID) error {
	s.revokedMessages++
	return nil
}

func (s *blocks) SaveBlock(_ context.Context, _ Request, r BlockRecord) error {
	s.receipt = &r
	return nil
}

func (s *blocks) Affected(_ context.Context, _ value.ID, ids []value.ID) ([]BlockCase, error) {
	if !slices.Equal(ids, []value.ID{caseID}) {
		return nil, failure
	}
	return []BlockCase{{ID: caseID, Status: "open"}}, nil
}

func TestBlock(t *testing.T) {
	s := new(blocks)
	use := Block{Work: work[BlockStore](s), Digest: digest}
	run := func(op string, want error) BlockResult {
		t.Helper()
		result, err := use.Execute(t.Context(), credentials, op, "key", grantID)
		if err != want {
			t.Fatalf("got %v want %v", err, want)
		}
		return result
	}
	run(BlockOperation, contract.ErrNotFound)
	s.known = true
	s.current.AuthorID = actorID
	s.active = ContactGrant{ID: grantID, ResponderID: grantID}
	s.locks = nil
	result := run(BlockOperation, nil)
	if !result.Blocked || len(result.AffectedCases) != 1 || !slices.Equal(s.locks, []string{"peers", "case"}) {
		t.Fatal("grant release and lock order")
	}
	run(BlockOperation, nil)
	if len(s.released) != 1 || !s.released[0].Handoff || s.revokedMessages != 1 {
		t.Fatal("block replay repeated effects")
	}
	prior := s.receipt
	s.receipt = nil
	run(UnblockOperation, nil)
	run(UnblockOperation, nil)
	s.receipt = prior
	run(BlockOperation, contract.ErrBlockChanged)
}
