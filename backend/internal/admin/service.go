package admin

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	verification "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/contract"
	"regexp"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	pendingCookie = "__Host-asos-staff-pending"
	sessionCookie = "__Host-asos-staff-session"
	pendingTTL    = 5 * time.Minute
	sessionTTL    = 8 * time.Hour
	stepUpTTL     = 5 * time.Minute
)

var (
	tokenPattern = regexp.MustCompile("^[A-Za-z0-9_-]{43}$")
	otpPattern   = regexp.MustCompile("^[0-9]{6}$")
	uuidPattern  = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")
)

type EmailProofs struct {
	Start identity.StartStaff
	Bind  func(pgx.Tx) identity.StaffProofs
}

type Dependencies struct {
	Messages func(pgx.Tx) messaging.StaffHistory
	Cases    func(pgx.Tx) cases.StaffOperations
	Rules    cases.Rules
	Coverage func(pgx.Tx) geo.Coverage
	Verify   func(pgx.Tx) verification.Verification
}

type Service struct {
	messages     func(pgx.Tx) messaging.StaffHistory
	coverage     func(pgx.Tx) geo.Coverage
	verify       func(pgx.Tx) verification.Verification
	caseOps      func(pgx.Tx) cases.StaffOperations
	caseRules    cases.Rules
	db           *pgxpool.Pool
	email        EmailProofs
	origin       string
	key          [32]byte
	factorCipher cipher.AEAD
}

func New(db *pgxpool.Pool, email EmailProofs, origin string, key [32]byte, deps Dependencies) (*Service, error) {
	s := &Service{messages: deps.Messages, caseOps: deps.Cases, caseRules: deps.Rules, coverage: deps.Coverage, verify: deps.Verify, db: db, email: email, origin: origin, key: key}
	block, err := aes.NewCipher(s.staffDigest("staff-factor-encryption", nil))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	s.factorCipher = aead
	return s, nil
}

// Prune removes only expired temporary staff credentials and replay records.
func Prune(ctx context.Context, db *pgxpool.Pool) error {
	_, err := postgres.PrunePending(ctx, db)
	if err != nil {
		return err
	}
	_, err = postgres.PruneSessions(ctx, db)
	if err != nil {
		return err
	}
	_, err = postgres.PruneRoleRequests(ctx, db)
	if err != nil {
		return err
	}
	_, err = postgres.PruneDirectoryRequests(ctx, db)
	if err != nil {
		return err
	}
	_, err = postgres.PruneMediaGrants(ctx, db)
	return err
}

type staffProblem struct {
	status     int
	code       string
	retryAfter int
}

func (p *staffProblem) Error() string { return p.code }

var (
	errInvalidInput       = &staffProblem{status: 400, code: "VALIDATION_FAILED"}
	errAuthRequired       = &staffProblem{status: 401, code: "AUTH_REQUIRED"}
	errChallengeInvalid   = &staffProblem{status: 401, code: "AUTH_CHALLENGE_INVALID"}
	errMfaInvalid         = &staffProblem{status: 401, code: "STAFF_MFA_INVALID"}
	errAccessDenied       = &staffProblem{status: 403, code: "ACCESS_DENIED"}
	errCSRFInvalid        = &staffProblem{status: 403, code: "CSRF_INVALID"}
	errStepUpRequired     = &staffProblem{status: 403, code: "STAFF_STEP_UP_REQUIRED"}
	errEnrollmentConflict = &staffProblem{status: 409, code: "STAFF_ENROLLMENT_CONFLICT"}
)

func (s *Service) tx(ctx context.Context, apply func(pgx.Tx) error) error {
	return unitofwork.Run(ctx, s.db, func(_ context.Context, tx pgx.Tx) error {
		result := apply(tx)
		// Keep consumed attempts and revocations on a business denial.
		if _, denied := result.(*staffProblem); denied {
			return unitofwork.CommitDenial(result)
		}
		return result
	})
}

func emailError(err error) error {
	status, code, retry := httpapi.AuthFailure(err)
	if status != 0 {
		return &staffProblem{status: status, code: code, retryAfter: retry}
	}
	return err
}

func (s *Service) staffDigest(purpose string, value []byte) []byte {
	mac := hmac.New(sha256.New, s.key[:])
	mac.Write([]byte(purpose))
	mac.Write([]byte{0})
	mac.Write(value)
	return mac.Sum(nil)
}

func (s *Service) csrf(token string) string {
	return base64.RawURLEncoding.EncodeToString(s.staffDigest("staff-csrf", []byte(token)))
}

func (s *Service) checkCSRF(credentials staffCredentials, token string) error {
	values := credentials.csrf
	if !credentials.sameOrigin || len(values) != 1 || !hmac.Equal([]byte(values[0]), []byte(s.csrf(token))) {
		return errCSRFInvalid
	}
	return nil
}

func readUUID(value string) pgtype.UUID {
	var id pgtype.UUID
	if uuidPattern.MatchString(value) {
		_ = id.Scan(value)
	}
	return id
}

func newStaffToken() string {
	var value [32]byte
	rand.Read(value[:])
	return base64.RawURLEncoding.EncodeToString(value[:])
}

func staffTokenHash(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

type staffCredentials struct {
	session, pending string
	sameOrigin       bool
	csrf             []string
}
