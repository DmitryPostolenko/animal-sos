package identity

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	challengeTTL = 10 * time.Minute
	resendDelay  = time.Minute
	maxAttempts  = 5
	accessTTL    = 15 * time.Minute
	refreshTTL   = 30 * 24 * time.Hour
	replayTTL    = time.Minute
)

type Config struct {
	Mailer                     CodeMailer
	OTPKey                     [32]byte
	ReplayKey                  [32]byte
	TermsVersion               string
	PrivacyVersion             string
	IPSendsPerHour             int32
	DeviceSendsPerHour         int32
	IPVerificationsPerHour     int32
	DeviceVerificationsPerHour int32
}

type Service struct {
	db     *pgxpool.Pool
	q      *sqlc.Queries
	cfg    Config
	replay cipher.AEAD
}

func New(db *pgxpool.Pool, cfg Config) (*Service, error) {
	block, err := aes.NewCipher(cfg.ReplayKey[:])
	if err != nil {
		return nil, err
	}
	replay, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &Service{db: db, q: sqlc.New(db), cfg: cfg, replay: replay}, nil
}

type requestError struct {
	status     int
	code       string
	retryAfter int
}

func (e *requestError) Error() string { return e.code }

var (
	errInvalidInput     = &requestError{status: http.StatusBadRequest, code: "VALIDATION_FAILED"}
	errChallengeInvalid = &requestError{status: http.StatusUnauthorized, code: "AUTH_CHALLENGE_INVALID"}
	errAuthRequired     = &requestError{status: http.StatusUnauthorized, code: "AUTH_REQUIRED"}
	errRefreshInvalid   = &requestError{status: http.StatusUnauthorized, code: "REFRESH_INVALID"}
	errDocumentsStale   = &requestError{status: http.StatusConflict, code: "DOCUMENT_VERSION_CONFLICT"}
	errRefreshKeyInUse  = &requestError{status: http.StatusConflict, code: "IDEMPOTENCY_KEY_REUSED"}
	errUnavailable      = &requestError{status: http.StatusServiceUnavailable, code: "PROVIDER_UNAVAILABLE"}
)

func (s *Service) transact(ctx context.Context, apply func(*sqlc.Queries) error) error {
	return unitofwork.Run(ctx, s.db, func(_ context.Context, tx pgx.Tx) error {
		result := apply(s.q.WithTx(tx))
		// Keep consumed attempts and revocations on a business denial.
		if _, denied := result.(*requestError); denied {
			return unitofwork.CommitDenial(result)
		}
		return result
	})
}

func (s *Service) keyedDigest(purpose string, parts ...[]byte) []byte {
	mac := hmac.New(sha256.New, s.cfg.OTPKey[:])
	mac.Write([]byte(purpose))
	mac.Write([]byte{0})
	for _, part := range parts {
		mac.Write(part)
	}
	return mac.Sum(nil)
}

func randomUUID() pgtype.UUID {
	id := pgtype.UUID{Valid: true}
	rand.Read(id.Bytes[:])
	id.Bytes[6] = (id.Bytes[6] & 0x0f) | 0x40
	id.Bytes[8] = (id.Bytes[8] & 0x3f) | 0x80
	return id
}

func randomToken() string {
	var entropy [32]byte
	rand.Read(entropy[:])
	return base64.RawURLEncoding.EncodeToString(entropy[:])
}

func tokenDigest(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

func timestamp(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t.UTC().Truncate(time.Microsecond), Valid: true}
}

func now() pgtype.Timestamptz {
	return timestamp(time.Now())
}

func isMissing(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// Prune removes expired challenges, replay ciphertext and unusable credentials.
func Prune(ctx context.Context, q *sqlc.Queries) error {
	return errors.Join(
		q.DeleteExpiredIdentityReplays(ctx),
		q.DeleteExpiredIdentityChallenges(ctx),
		q.DeleteExpiredIdentityRateEvents(ctx),
		// Keep a consumed parent through its credential lifetime and any
		// replay window that began just before its refresh expiry.
		q.DeleteExpiredIdentitySessions(ctx),
		q.DeleteEmptyIdentityFamilies(ctx),
	)
}
