package cases

import (
	"context"
	"crypto/hmac"
	"errors"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Handler) RegisterBlocks(api *gin.RouterGroup) {
	api.POST("/blocks", s.blockUser)
	api.DELETE("/blocks/:user_id", s.unblockUser)
}

const (
	blockOperation   = "block"
	unblockOperation = "unblock"
)

var blockStateChanged = &caseProblem{status: http.StatusConflict, code: "BLOCK_STATE_CHANGED"}

type blockCaseStatus struct {
	ID     pgtype.UUID `json:"id"`
	Status string      `json:"status"`
}

type blockResult struct {
	Blocked       bool              `json:"blocked"`
	AffectedCases []blockCaseStatus `json:"affected_cases"`
}

func (s *Handler) blockUser(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	raw, key, valid := readCaseCommand(c)
	var peerID string
	if !valid || c.Request.URL.RawQuery != "" || !decodeCreateObject(raw, map[string]createField{
		"blocked_user_id": {target: &peerID},
	}) {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.handleBlock(c, blockOperation, key, caseUUID(peerID))
}

func (s *Handler) unblockUser(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	key, valid := readCaseKey(c)
	if !valid || c.Request.URL.RawQuery != "" || c.Request.ContentLength != 0 {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.handleBlock(c, unblockOperation, key, caseUUID(c.Param("user_id")))
}

func (s *Handler) handleBlock(c *gin.Context, operation, key string, peer pgtype.UUID) {
	if !peer.Valid {
		writeCaseProblem(c, invalidInput)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	result, err := s.changeBlock(c.Request.WithContext(ctx), operation, key, peer)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	if operation == unblockOperation {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *Handler) changeBlock(request *http.Request, operation, key string, peer pgtype.UUID) (blockResult, error) {
	ctx := request.Context()
	var result blockResult
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '1500ms'"); err != nil {
		return result, err
	}
	q := sqlc.New(tx)
	actor, err := s.auth.ActiveAccountInTx(request, q)
	if err != nil {
		return result, err
	}
	if actor == peer && operation == blockOperation {
		return result, invalidInput
	}
	// Keys are actor-scoped even across peers. Pair locks serialize new
	// assignment grants with both directions of a relationship mutation.
	if err := q.LockBlockActor(ctx, actor); err != nil {
		return result, err
	}
	if err := q.LockInteractionPair(ctx, sqlc.LockInteractionPairParams{FirstUserID: actor, SecondUserID: peer}); err != nil {
		return result, err
	}

	keyDigest := s.digest("pair-block-key-v1", []byte(key))
	command := s.digest("pair-block-command-v1", peer.Bytes[:])
	receipt, err := q.FindBlockRequest(ctx, sqlc.FindBlockRequestParams{
		ActorID: actor, Operation: operation, KeyDigest: keyDigest,
	})
	if err == nil {
		if !hmac.Equal(receipt.CommandDigest, command) {
			return result, keyReused
		}
		result, err = replayBlock(ctx, q, actor, peer, operation, receipt)
		if err != nil {
			return result, err
		}
		return result, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return result, err
	}

	params := sqlc.RecordBlockRequestParams{
		ActorID: actor, Operation: operation, KeyDigest: keyDigest, CommandDigest: command,
		AffectedCaseIds: []pgtype.UUID{},
	}
	if operation == unblockOperation {
		err = q.DeleteDirectionalBlock(ctx, sqlc.DeleteDirectionalBlockParams{BlockerID: actor, BlockedUserID: peer})
	} else {
		params.BlockID, params.AffectedCaseIds, err = establishBlock(ctx, tx, actor, peer)
	}
	if err != nil {
		return result, err
	}
	if err := q.RecordBlockRequest(ctx, params); err != nil {
		return result, err
	}
	if operation == blockOperation {
		result, err = readBlockResult(ctx, q, actor, params.AffectedCaseIds)
		if err != nil {
			return result, err
		}
	}
	return result, tx.Commit(ctx)
}

func replayBlock(
	ctx context.Context, q *sqlc.Queries, actor, peer pgtype.UUID, operation string, receipt sqlc.FindBlockRequestRow,
) (blockResult, error) {
	if operation == unblockOperation {
		return blockResult{}, nil
	}
	id, err := q.ReadDirectionalBlock(ctx, sqlc.ReadDirectionalBlockParams{BlockerID: actor, BlockedUserID: peer})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && id != receipt.BlockID) {
		return blockResult{}, blockStateChanged
	}
	if err != nil {
		return blockResult{}, err
	}
	return readBlockResult(ctx, q, actor, receipt.AffectedCaseIds)
}

func readBlockResult(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID, ids []pgtype.UUID) (blockResult, error) {
	result := blockResult{Blocked: true, AffectedCases: []blockCaseStatus{}}
	if len(ids) == 0 {
		return result, nil
	}
	rows, err := q.ReadBlockAffectedCases(ctx, sqlc.ReadBlockAffectedCasesParams{ActorID: actor, CaseIds: ids})
	if err != nil {
		return result, err
	}
	for _, row := range rows {
		result.AffectedCases = append(result.AffectedCases, blockCaseStatus(row))
	}
	return result, nil
}

type blockedAssignment struct {
	caseID       pgtype.UUID
	assignmentID pgtype.UUID
}

func establishBlock(ctx context.Context, tx pgx.Tx, actor, peer pgtype.UUID) (pgtype.UUID, []pgtype.UUID, error) {
	var absent pgtype.UUID
	q := sqlc.New(tx)
	existing, err := q.ReadDirectionalBlock(ctx, sqlc.ReadDirectionalBlockParams{BlockerID: actor, BlockedUserID: peer})
	if err == nil {
		return existing, []pgtype.UUID{}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return absent, nil, err
	}
	known, err := q.HasRecentInteraction(ctx, sqlc.HasRecentInteractionParams{ActorID: actor, PeerID: peer})
	if err != nil {
		return absent, nil, err
	}
	if !known {
		return absent, nil, notFound
	}
	assignments, err := lockBlockedAssignments(ctx, q, actor, peer)
	if err != nil {
		return absent, nil, err
	}
	id, err := q.InsertDirectionalBlock(ctx, sqlc.InsertDirectionalBlockParams{BlockerID: actor, BlockedUserID: peer})
	if err != nil {
		return absent, nil, err
	}
	at, err := q.CasePublicationClock(ctx)
	if err != nil {
		return absent, nil, err
	}
	affected := make([]pgtype.UUID, 0, len(assignments))
	for _, a := range assignments {
		if err := RevokeAssignment(ctx, tx, a.caseID, a.assignmentID, actor, domain.Blocked, at); err != nil {
			return absent, nil, err
		}
		affected = append(affected, a.caseID)
	}
	err = q.SupersedeBlockedMessages(ctx, sqlc.SupersedeBlockedMessagesParams{ActorID: actor, PeerID: peer})
	return id, affected, err
}

func lockBlockedAssignments(ctx context.Context, q *sqlc.Queries, actor, peer pgtype.UUID) ([]blockedAssignment, error) {
	ids, err := q.FindPairActiveCases(ctx, sqlc.FindPairActiveCasesParams{ActorID: actor, PeerID: peer})
	if err != nil {
		return nil, err
	}
	matches := make([]blockedAssignment, 0, len(ids))
	for _, id := range ids {
		row, err := lockAssignmentCase(ctx, q, id)
		if err != nil {
			return nil, err
		}
		active, err := q.ReadActiveCaseAssignment(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if (row.AuthorID == actor && active.ResponderID == peer) ||
			(row.AuthorID == peer && active.ResponderID == actor) {
			matches = append(matches, blockedAssignment{caseID: id, assignmentID: active.ID})
		}
	}
	return matches, nil
}
