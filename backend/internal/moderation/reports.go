package moderation

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/moderation/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/moderation/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/moderation/internal/postgres"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	db   *pgxpool.Pool
	auth func(pgx.Tx) identity.Access
	key  [32]byte
}

type receipt struct {
	ID     pgtype.UUID `json:"id"`
	Status string      `json:"status"`
}

type command struct {
	TargetType  string
	ID          pgtype.UUID
	Reason      string
	Explanation *string
}

func New(db *pgxpool.Pool, auth func(pgx.Tx) identity.Access, key [32]byte) *Service {
	return &Service{db: db, auth: auth, key: key}
}

func Prune(ctx context.Context, db *pgxpool.Pool) error {
	_, err := postgres.PruneRequests(ctx, db)
	return err
}

var (
	keyPattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
	invalid     = errors.New("VALIDATION_FAILED")
	conflict    = domain.ErrConflict
	reused      = domain.ErrReused
	rateLimited = domain.ErrLimited
)

func parseID(raw string) pgtype.UUID {
	var id pgtype.UUID
	if len(raw) != 36 || id.Scan(raw) != nil || !strings.EqualFold(id.String(), raw) {
		return pgtype.UUID{}
	}
	return id
}

func (s *Service) digest(domain string, data []byte) []byte {
	mac := hmac.New(sha256.New, s.key[:])
	mac.Write([]byte(domain))
	mac.Write([]byte{0})
	mac.Write(data)
	return mac.Sum(nil)
}

func (s *Service) apply(ctx context.Context, tx pgx.Tx, actor pgtype.UUID, operation, key string, cmd command) (receipt, error) {
	data, err := json.Marshal(cmd)
	if err != nil {
		return receipt{}, err
	}
	r := &reportStore{tx: tx, actor: actor, operation: operation, command: cmd,
		keyDigest: s.digest("report-key-v1", []byte(key)), commandDigest: s.digest("report-command-v1", data)}
	err = application.Apply(ctx, r, operation, r.commandDigest)
	return r.receipt, err
}

type reportStore struct {
	tx                                        pgx.Tx
	actor, caseID, region, decision, previous pgtype.UUID
	operation                                 string
	command                                   command
	keyDigest, commandDigest                  []byte
	receipt                                   receipt
}

func (r *reportStore) Authorize(ctx context.Context) error {
	if r.operation == "submit" {
		var err error
		r.caseID, r.region, err = reportTarget(ctx, r.tx, r.actor, r.command)
		return err
	}
	return postgres.LockDecision(ctx, r.tx, r.command.ID, r.actor).Scan(&r.decision)
}

func (r *reportStore) Previous(ctx context.Context) ([]byte, bool, error) {
	var digest []byte
	err := postgres.ReadRequest(ctx, r.tx, r.actor, r.operation, r.keyDigest).Scan(&r.previous, &digest)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	return digest, err == nil, err
}

func (r *reportStore) Replay(ctx context.Context) error {
	return postgres.ReadReceipt(ctx, r.tx, r.previous, r.actor, r.operation).Scan(&r.receipt.ID, &r.receipt.Status)
}

func (r *reportStore) Submit(ctx context.Context) error {
	var limited bool
	if err := postgres.HasRecentReport(ctx, r.tx, r.actor).Scan(&limited); err != nil {
		return err
	}
	if limited {
		return rateLimited
	}
	return postgres.CreateReport(ctx, r.tx, postgres.CreateReportParams{
		Actor: r.actor, Region: r.region, CaseID: r.caseID, TargetType: r.command.TargetType, ID: r.command.ID,
		Reason: r.command.Reason, Explanation: r.command.Explanation,
	}).Scan(&r.receipt.ID, &r.receipt.Status)
}

func (r *reportStore) Appeal(ctx context.Context) error {
	if !r.decision.Valid {
		return conflict
	}
	err := postgres.OpenAppeal(ctx, r.tx, r.command.ID, r.decision, r.command.Explanation).Scan(&r.receipt.ID, &r.receipt.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return conflict
	}
	return err
}

func (r *reportStore) Record(ctx context.Context) error {
	_, err := postgres.RecordRequest(ctx, r.tx, postgres.RecordRequestParams{
		Actor: r.actor, Operation: r.operation, KeyDigest: r.keyDigest, CommandDigest: r.commandDigest, ID: r.receipt.ID,
	})
	return err
}

func reportFailure(err error) (string, int, int) {
	code, status, retry := "PROVIDER_UNAVAILABLE", 503, 0
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, invalid):
		code, status = invalid.Error(), 400
	case errors.Is(err, pgx.ErrNoRows):
		code, status = "NOT_FOUND", 404
	case errors.Is(err, reused), errors.Is(err, conflict):
		code, status = err.Error(), 409
	case errors.Is(err, rateLimited):
		code, status, retry = rateLimited.Error(), 429, 60
	case errors.As(err, &pgErr) && pgErr.Code == "55P03":
		code, status, retry = "REQUEST_IN_PROGRESS", 409, 2
	default:
		if n, k, r := httpapi.AuthFailure(err); n != 0 {
			status, code, retry = n, k, r
		}
	}
	return code, status, retry
}

func (s *Service) submit(ctx context.Context, credentials identity.Credentials, operation, key string, cmd command) (receipt, error) {
	var out receipt
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := dbtx.SetLockTimeout(ctx, tx); err != nil {
			return err
		}
		accountID, err := s.auth(tx).Account(ctx, credentials)
		actor := pgtype.UUID(accountID)
		if err != nil {
			return err
		}
		out, err = s.apply(ctx, tx, actor, operation, key, cmd)
		return err
	})
	return out, err
}
