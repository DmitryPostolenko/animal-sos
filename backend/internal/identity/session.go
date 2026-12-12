package identity

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity/internal/domain"
	"github.com/jackc/pgx/v5/pgtype"
)

type sessionPair = application.SessionPair

func issueSession(
	ctx context.Context, q *sqlc.Queries, familyID pgtype.UUID, at pgtype.Timestamptz,
) (sessionPair, pgtype.UUID, error) {
	pair := sessionPair{
		AccessToken: randomToken(), AccessExpiresAt: at.Time.Add(accessTTL),
		RefreshToken: randomToken(), RefreshExpiresAt: at.Time.Add(refreshTTL),
	}
	id, err := q.CreateIdentitySession(ctx, sqlc.CreateIdentitySessionParams{
		FamilyID: familyID, AccessDigest: tokenDigest(pair.AccessToken), RefreshDigest: tokenDigest(pair.RefreshToken),
		AccessExpiresAt: timestamp(pair.AccessExpiresAt), RefreshExpiresAt: timestamp(pair.RefreshExpiresAt),
	})
	return pair, id, err
}

func (s *Service) refresh(ctx context.Context, token, attemptKey string) (sessionPair, error) {
	refreshDigest := tokenDigest(token)
	attemptDigest := s.keyedDigest("refresh-attempt", []byte(attemptKey))
	var result sessionPair
	err := s.transact(ctx, func(q *sqlc.Queries) error {
		accountID, err := q.FindIdentityRefreshOwner(ctx, refreshDigest)
		if isMissing(err) {
			return errRefreshInvalid
		}
		if err != nil {
			return err
		}
		// Take the account lock before the family lock. Logout-all, account status
		// changes and sign-in use the same account row to serialize their effects.
		account, err := q.LockIdentityAccount(ctx, accountID)
		if isMissing(err) {
			return errRefreshInvalid
		}
		if err != nil {
			return err
		}
		if account.Status != "active" {
			return errRefreshInvalid
		}
		parent, err := q.LockIdentityRefresh(ctx, refreshDigest)
		if isMissing(err) {
			return errRefreshInvalid
		}
		if err != nil {
			return err
		}
		at := now()
		grant := domain.Refresh{Revoked: parent.RevokedAt.Valid, Consumed: parent.ConsumedAt.Valid, ExpiresAt: parent.RefreshExpiresAt.Time, AttemptDigest: parent.AttemptDigest}
		store := refreshStore{service: s, queries: q, parent: parent, attempt: attemptDigest, at: at}
		result, err = application.Refresh(ctx, store, grant.Decide(at.Time, attemptDigest))
		if errors.Is(err, application.ErrInvalidRefresh) {
			return errRefreshInvalid
		}
		return err
	})
	return result, err
}

func (s *Service) rotateSession(
	ctx context.Context, q *sqlc.Queries, parent sqlc.LockIdentityRefreshRow, attemptDigest []byte, at pgtype.Timestamptz,
) (sessionPair, error) {
	inUse, err := q.IdentityRefreshKeyInUse(ctx, sqlc.IdentityRefreshKeyInUseParams{
		FamilyID: parent.FamilyID, AttemptDigest: attemptDigest, Now: at,
	})
	if err != nil {
		return sessionPair{}, err
	}
	if inUse {
		return sessionPair{}, errRefreshKeyInUse
	}
	if err := q.ConsumeIdentityRefresh(ctx, sqlc.ConsumeIdentityRefreshParams{
		ID: parent.ID, ConsumedAt: at, AttemptDigest: attemptDigest,
	}); err != nil {
		return sessionPair{}, err
	}
	child, childID, err := issueSession(ctx, q, parent.FamilyID, at)
	if err != nil {
		return sessionPair{}, err
	}
	body, err := json.Marshal(child)
	if err != nil {
		return sessionPair{}, err
	}
	ciphertext := s.replay.Seal(nil, nil, body, replayBinding(parent.FamilyID, parent.ID, childID, attemptDigest))
	err = q.CreateIdentityRefreshReplay(ctx, sqlc.CreateIdentityRefreshReplayParams{
		ParentID: parent.ID, ChildID: childID, FamilyID: parent.FamilyID, AttemptDigest: attemptDigest,
		Ciphertext: ciphertext, ExpiresAt: timestamp(at.Time.Add(replayTTL)),
	})
	return child, err
}

func (s *Service) replaySession(
	ctx context.Context, q *sqlc.Queries, parent sqlc.LockIdentityRefreshRow, attemptDigest []byte, at pgtype.Timestamptz,
) (sessionPair, error) {
	record, err := q.FindIdentityRefreshReplay(ctx, sqlc.FindIdentityRefreshReplayParams{ParentID: parent.ID, Now: at})
	if isMissing(err) {
		return sessionPair{}, errRefreshInvalid
	}
	if err != nil {
		return sessionPair{}, err
	}
	body, err := s.replay.Open(nil, nil, record.Ciphertext, replayBinding(parent.FamilyID, parent.ID, record.ChildID, attemptDigest))
	if err != nil {
		return sessionPair{}, err
	}
	var pair sessionPair
	err = json.Unmarshal(body, &pair)
	return pair, err
}

func replayBinding(family, parent, child pgtype.UUID, attempt []byte) []byte {
	binding := make([]byte, 0, 3*16+32)
	binding = append(binding, family.Bytes[:]...)
	binding = append(binding, parent.Bytes[:]...)
	binding = append(binding, child.Bytes[:]...)
	return append(binding, attempt...)
}

func revokeFamily(ctx context.Context, q *sqlc.Queries, familyID pgtype.UUID, at pgtype.Timestamptz) error {
	if err := q.RevokeIdentityFamily(ctx, sqlc.RevokeIdentityFamilyParams{ID: familyID, RevokedAt: at}); err != nil {
		return err
	}
	return q.DeleteIdentityReplayForFamily(ctx, familyID)
}

func (s *Service) logout(ctx context.Context, accessToken string, all bool) error {
	return s.transact(ctx, func(q *sqlc.Queries) error {
		accountID, familyID, err := activeAccess(ctx, q, accessToken)
		if err != nil {
			return err
		}
		at := now()
		if !all {
			return revokeFamily(ctx, q, familyID, at)
		}
		if err := q.RevokeIdentityFamiliesForAccount(ctx, sqlc.RevokeIdentityFamiliesForAccountParams{
			AccountID: accountID, RevokedAt: at,
		}); err != nil {
			return err
		}
		return q.DeleteIdentityReplaysForAccount(ctx, accountID)
	})
}

// activeAccess locks the account and checks the credential again for a private
// mutation. Call it in the transaction that performs the mutation.
func activeAccess(ctx context.Context, q *sqlc.Queries, token string) (pgtype.UUID, pgtype.UUID, error) {
	digest := tokenDigest(token)
	accountID, err := q.FindIdentityAccessOwner(ctx, digest)
	if isMissing(err) {
		return pgtype.UUID{}, pgtype.UUID{}, errAuthRequired
	}
	if err != nil {
		return pgtype.UUID{}, pgtype.UUID{}, err
	}
	account, err := q.LockIdentityAccount(ctx, accountID)
	if isMissing(err) {
		return pgtype.UUID{}, pgtype.UUID{}, errAuthRequired
	}
	if err != nil {
		return pgtype.UUID{}, pgtype.UUID{}, err
	}
	if account.Status != "active" {
		return pgtype.UUID{}, pgtype.UUID{}, errAuthRequired
	}
	familyID, err := q.CheckIdentityAccess(ctx, sqlc.CheckIdentityAccessParams{AccessDigest: digest, Now: now()})
	if isMissing(err) {
		return pgtype.UUID{}, pgtype.UUID{}, errAuthRequired
	}
	return accountID, familyID, err
}

type refreshStore struct {
	service *Service
	queries *sqlc.Queries
	parent  sqlc.LockIdentityRefreshRow
	attempt []byte
	at      pgtype.Timestamptz
}

func (r refreshStore) Rotate(ctx context.Context) (sessionPair, error) {
	return r.service.rotateSession(ctx, r.queries, r.parent, r.attempt, r.at)
}

func (r refreshStore) Replay(ctx context.Context) (sessionPair, error) {
	return r.service.replaySession(ctx, r.queries, r.parent, r.attempt, r.at)
}

func (r refreshStore) Revoke(ctx context.Context) error {
	return revokeFamily(ctx, r.queries, r.parent.FamilyID, r.at)
}
