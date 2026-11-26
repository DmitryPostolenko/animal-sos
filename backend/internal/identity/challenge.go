package identity

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"math"
	"math/big"
	"net/http"
	"slices"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
)

type EmailChallenge struct {
	ID          string    `json:"challenge_id"`
	ExpiresAt   time.Time `json:"expires_at"`
	ResendAfter time.Time `json:"resend_after"`
}

type verifyInput struct {
	ID             pgtype.UUID
	Code           string
	TermsVersion   string
	PrivacyVersion string
	DeviceID       pgtype.UUID
}

type rateScope struct {
	key         []byte
	limit       int32
	checkResend bool
}

func (s *Service) startChallenge(ctx context.Context, email, locale, ip string, device pgtype.UUID) (EmailChallenge, error) {
	return s.startEmailChallenge(ctx, email, locale, ip, device, "mobile")
}

func (s *Service) startEmailChallenge(ctx context.Context, email, locale, ip string, device pgtype.UUID, purpose string) (EmailChallenge, error) {
	if s.cfg.Mailer.address == "" {
		return EmailChallenge{}, errUnavailable
	}
	codeNumber, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return EmailChallenge{}, err
	}
	code := fmt.Sprintf("%06d", codeNumber.Int64())
	id := randomUUID()
	emailScope := "send-email"
	if purpose == "staff" {
		emailScope = "staff-send-email"
	}
	emailKey := s.keyedDigest(emailScope, []byte(email))
	scopes := []rateScope{
		{key: emailKey, limit: 5, checkResend: true},
		{key: s.keyedDigest("send-ip", []byte(ip)), limit: s.cfg.IPSendsPerHour},
	}
	if device.Valid {
		scopes = append(scopes, rateScope{key: s.keyedDigest("send-device", device.Bytes[:]), limit: s.cfg.DeviceSendsPerHour})
	}
	var result EmailChallenge
	err = s.transact(ctx, func(q *sqlc.Queries) error {
		createdAt, err := reserveRateEvents(ctx, q, scopes)
		if err != nil {
			return err
		}
		if err := q.InvalidateIdentityChallenges(ctx, sqlc.InvalidateIdentityChallengesParams{
			EmailKey: emailKey, InvalidatedAt: createdAt,
		}); err != nil {
			return err
		}
		result = EmailChallenge{ID: id.String(), ExpiresAt: createdAt.Time.Add(challengeTTL), ResendAfter: createdAt.Time.Add(resendDelay)}
		return q.CreateIdentityChallenge(ctx, sqlc.CreateIdentityChallengeParams{
			ID: id, Email: email, Locale: locale, EmailKey: emailKey, Purpose: purpose,
			CodeDigest: s.keyedDigest("otp", id.Bytes[:], []byte(code)), CreatedAt: createdAt,
			ExpiresAt: timestamp(result.ExpiresAt), ResendAfter: timestamp(result.ResendAfter),
		})
	})
	if err != nil {
		return EmailChallenge{}, err
	}
	// Count the send even if SMTP loses its reply after accepting the message.
	if err := s.cfg.Mailer.send(ctx, email, code, "sign-in"); err != nil {
		return EmailChallenge{}, err
	}
	return result, nil
}

func (s *Service) verify(ctx context.Context, input verifyInput, ip string) (sessionPair, error) {
	scopes := []rateScope{{key: s.keyedDigest("verify-ip", []byte(ip)), limit: s.cfg.IPVerificationsPerHour}}
	if input.DeviceID.Valid {
		scopes = append(scopes, rateScope{
			key: s.keyedDigest("verify-device", input.DeviceID.Bytes[:]), limit: s.cfg.DeviceVerificationsPerHour,
		})
	}
	var result sessionPair
	err := s.transact(ctx, func(q *sqlc.Queries) error {
		if _, err := reserveRateEvents(ctx, q, scopes); err != nil {
			return err
		}
		stored, err := s.lockEmailProof(ctx, q, input.ID, input.Code, "mobile")
		if err != nil {
			return err
		}
		at := now()
		if input.TermsVersion != s.cfg.TermsVersion || input.PrivacyVersion != s.cfg.PrivacyVersion {
			return errDocumentsStale
		}
		if err := q.ConsumeIdentityChallenge(ctx, sqlc.ConsumeIdentityChallengeParams{ID: input.ID, ConsumedAt: at}); err != nil {
			return err
		}
		account, err := q.FindOrCreateIdentityAccount(ctx, sqlc.FindOrCreateIdentityAccountParams{
			Email: stored.Email, Locale: stored.Locale,
		})
		if err != nil {
			return err
		}
		if account.Status != "active" {
			return errChallengeInvalid
		}
		if err := q.RecordIdentityDocuments(ctx, sqlc.RecordIdentityDocumentsParams{
			AccountID: account.ID, TermsVersion: input.TermsVersion, PrivacyVersion: input.PrivacyVersion, AcceptedAt: at,
		}); err != nil {
			return err
		}
		familyID, err := q.CreateIdentityFamily(ctx, sqlc.CreateIdentityFamilyParams{AccountID: account.ID, DeviceID: input.DeviceID})
		if err != nil {
			return err
		}
		result, _, err = issueSession(ctx, q, familyID, now())
		return err
	})
	return result, err
}

func (s *Service) lockEmailProof(ctx context.Context, q *sqlc.Queries, id pgtype.UUID, code, purpose string) (sqlc.LockIdentityChallengeRow, error) {
	stored, err := q.LockIdentityChallenge(ctx, sqlc.LockIdentityChallengeParams{ID: id, Purpose: purpose})
	if isMissing(err) {
		return stored, errChallengeInvalid
	}
	if err != nil {
		return stored, err
	}
	if stored.InvalidatedAt.Valid || stored.ConsumedAt.Valid || stored.Attempts >= maxAttempts ||
		!time.Now().Before(stored.ExpiresAt.Time) {
		return stored, errChallengeInvalid
	}
	if !hmac.Equal(stored.CodeDigest, s.keyedDigest("otp", id.Bytes[:], []byte(code))) {
		if err := q.CountIdentityChallengeAttempt(ctx, id); err != nil {
			return stored, err
		}
		return stored, errChallengeInvalid
	}
	return stored, nil
}

// Lock every participating scope in a consistent order, then test and record the
// reservation in the transaction. A forwarded address or device claim alone is
// insufficient to bypass the per-address send limit.
func reserveRateEvents(ctx context.Context, q *sqlc.Queries, scopes []rateScope) (pgtype.Timestamptz, error) {
	lockIDs := make([]int64, 0, len(scopes))
	for _, scope := range scopes {
		lockIDs = append(lockIDs, int64(binary.BigEndian.Uint64(scope.key)))
	}
	slices.Sort(lockIDs)
	for _, id := range slices.Compact(lockIDs) {
		if err := q.LockIdentityRateScope(ctx, id); err != nil {
			return pgtype.Timestamptz{}, err
		}
	}
	at := now()
	var retryAt time.Time
	for _, scope := range scopes {
		earliest, err := rateAvailableAt(ctx, q, scope.key, at, scope.limit-1)
		if err != nil {
			return pgtype.Timestamptz{}, err
		}
		if earliest.After(retryAt) {
			retryAt = earliest
		}
		if scope.checkResend {
			resend, err := q.LatestIdentityChallengeResend(ctx, scope.key)
			if err != nil && !isMissing(err) {
				return pgtype.Timestamptz{}, err
			}
			if resend.Valid && resend.Time.After(retryAt) {
				retryAt = resend.Time
			}
		}
	}
	if retryAt.After(at.Time) {
		seconds := int(math.Ceil(retryAt.Sub(at.Time).Seconds()))
		return pgtype.Timestamptz{}, &requestError{status: http.StatusTooManyRequests, code: "RATE_LIMITED", retryAfter: seconds}
	}
	for _, scope := range scopes {
		if err := q.AddIdentityRateEvent(ctx, sqlc.AddIdentityRateEventParams{ScopeKey: scope.key, CreatedAt: at}); err != nil {
			return pgtype.Timestamptz{}, err
		}
	}
	return at, nil
}

func rateAvailableAt(
	ctx context.Context, q *sqlc.Queries, key []byte, at pgtype.Timestamptz, offset int32,
) (time.Time, error) {
	event, err := q.IdentityRateWindowStart(ctx, sqlc.IdentityRateWindowStartParams{
		ScopeKey: key, WindowStart: timestamp(at.Time.Add(-time.Hour)), EventOffset: offset,
	})
	if isMissing(err) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return event.Time.Add(time.Hour), nil
}
