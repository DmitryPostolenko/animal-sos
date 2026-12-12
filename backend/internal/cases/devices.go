package cases

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/notifications"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DeviceHandler struct {
	db     *pgxpool.Pool
	auth   func(pgx.Tx) identity.Access
	tokens *notifications.DeviceTokenCodec
}

func NewDeviceHandler(db *pgxpool.Pool, auth func(pgx.Tx) identity.Access, tokens *notifications.DeviceTokenCodec) *DeviceHandler {
	return &DeviceHandler{db: db, auth: auth, tokens: tokens}
}

var (
	deviceLocalePattern  = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$`)
	installationMismatch = &caseProblem{status: http.StatusForbidden, code: "DEVICE_INSTALLATION_MISMATCH"}
	deviceTokenBound     = &caseProblem{status: http.StatusConflict, code: "DEVICE_TOKEN_BOUND"}
)

type deviceRegistration struct {
	deviceID pgtype.UUID
	platform string
	locale   string
	token    string
}

type deviceBinding struct {
	ID        pgtype.UUID `json:"id"`
	DeviceID  pgtype.UUID `json:"device_id"`
	Platform  string      `json:"platform"`
	Locale    string      `json:"locale"`
	State     string      `json:"state"`
	UpdatedAt time.Time   `json:"updated_at"`
}

func (s *DeviceHandler) bindDevice(ctx context.Context, credentials identity.Credentials, cmd deviceRegistration) (deviceBinding, error) {
	var result deviceBinding
	if s.tokens == nil {
		return result, unavailable
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)
	q := sqlc.New(tx)
	session, err := s.auth(tx).Installation(ctx, credentials)
	actor, family, installation := pgtype.UUID(session.Account), pgtype.UUID(session.Family), pgtype.UUID(session.Device)
	if err != nil {
		return result, err
	}
	if cmd.deviceID != installation {
		return result, installationMismatch
	}
	token, fingerprint := s.tokens.Seal(actor, installation, cmd.token)
	if err := q.LockPushTokenDigest(ctx, fingerprint); err != nil {
		return result, err
	}
	if err := q.ExpirePushBindings(ctx, fingerprint); err != nil {
		return result, err
	}
	row, err := q.RegisterPushDevice(ctx, sqlc.RegisterPushDeviceParams{
		AccountID: actor, FamilyID: family, DeviceID: installation, Platform: cmd.platform,
		Locale: cmd.locale, TokenCipher: token, TokenDigest: fingerprint,
	})
	if err != nil {
		var postgres *pgconn.PgError
		if errors.As(err, &postgres) && postgres.Code == "23505" && postgres.ConstraintName == "push_devices_active_token" {
			return result, deviceTokenBound
		}
		return result, err
	}
	result = deviceBinding{ID: row.ID, DeviceID: row.DeviceID, Platform: row.Platform, Locale: row.Locale,
		State: "active", UpdatedAt: row.UpdatedAt.Time.UTC()}
	return result, tx.Commit(ctx)
}

func (s *DeviceHandler) unbindDevice(ctx context.Context, credentials identity.Credentials, id pgtype.UUID) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := sqlc.New(tx)
	accountID, err := s.auth(tx).Account(ctx, credentials)
	actor := pgtype.UUID(accountID)
	if err == nil {
		var count int64
		count, err = q.DisableOwnedPushDevice(ctx, sqlc.DisableOwnedPushDeviceParams{ID: id, AccountID: actor})
		if err == nil && count == 0 {
			err = notFound
		}
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	return err
}
