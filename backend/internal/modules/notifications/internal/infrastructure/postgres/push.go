package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application/job"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Queue) ClaimPush(ctx context.Context, maxAttempts, seconds int32) (*job.PushLease, error) {
	r, err := s.q.ClaimNextPushJob(ctx, sqlc.ClaimNextPushJobParams{MaxAttempts: maxAttempts, LeaseSeconds: seconds})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &job.PushLease{ID: value.ID(r.ID), Token: value.ID(r.LeaseToken), Status: r.Status, Attempts: r.Attempts, Expires: r.ExpiresAt.Time}, nil
}

func (s Queue) Target(ctx context.Context, item job.PushLease) (*job.Target, error) {
	r, err := s.q.ReadLivePushTarget(ctx, sqlc.ReadLivePushTargetParams{ID: pgtype.UUID(item.ID), LeaseToken: pgtype.UUID(item.Token)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &job.Target{Account: value.ID(r.AccountID), Device: value.ID(r.DeviceID), Notice: value.ID(r.NotificationID), Case: value.ID(r.CaseID), Cipher: r.TokenCipher, Type: r.Type, Locale: r.Locale}, nil
}

func (s Queue) CompletePush(ctx context.Context, item job.PushLease, outcome, code string, delay time.Duration) error {
	return s.q.FinishPushJob(ctx, sqlc.FinishPushJobParams{ID: pgtype.UUID(item.ID), LeaseToken: pgtype.UUID(item.Token), Outcome: outcome, ErrorCode: code, DelayMs: delay.Milliseconds()})
}

func (s Queue) ExpireBindings(ctx context.Context) error { return s.q.ExpirePushBindings(ctx, nil) }
