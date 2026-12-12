package cases

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/notifications"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type deviceHandler struct {
	db     *pgxpool.Pool
	auth   *identity.Service
	tokens *notifications.DeviceTokenCodec
}

func RegisterDevices(api *gin.RouterGroup, db *pgxpool.Pool, auth *identity.Service, tokens *notifications.DeviceTokenCodec) {
	s := &deviceHandler{db: db, auth: auth, tokens: tokens}
	api.POST("/devices", s.registerDevice)
	api.DELETE("/devices/:id", s.unregisterDevice)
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

func readDeviceRegistration(c *gin.Context) (deviceRegistration, bool) {
	raw, ok := readPrivateCaseJSON(c)
	var cmd deviceRegistration
	var deviceID string
	if !ok || !decodeCreateObject(raw, map[string]createField{
		"device_id":      {target: &deviceID},
		"platform":       {target: &cmd.platform},
		"locale":         {target: &cmd.locale},
		"provider_token": {target: &cmd.token},
	}) {
		return cmd, false
	}
	cmd.deviceID = caseUUID(deviceID)
	tokenLength := utf8.RuneCountInString(cmd.token)
	valid := cmd.deviceID.Valid && (cmd.platform == "android" || cmd.platform == "ios") &&
		len(cmd.locale) <= 35 && deviceLocalePattern.MatchString(cmd.locale) &&
		tokenLength > 0 && tokenLength <= 4096 && !strings.ContainsFunc(cmd.token, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	})
	return cmd, valid
}

func (s *deviceHandler) registerDevice(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	cmd, valid := readDeviceRegistration(c)
	if !valid || c.Request.URL.RawQuery != "" {
		writeCaseProblem(c, invalidInput)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	result, err := s.bindDevice(c.Request.WithContext(ctx), cmd)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *deviceHandler) bindDevice(request *http.Request, cmd deviceRegistration) (deviceBinding, error) {
	var result deviceBinding
	if s.tokens == nil {
		return result, unavailable
	}
	ctx := request.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)
	q := sqlc.New(tx)
	actor, family, installation, err := s.auth.ActiveInstallationInTx(request, q)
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

func (s *deviceHandler) unregisterDevice(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" || c.Request.ContentLength != 0 {
		writeCaseProblem(c, invalidInput)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	defer tx.Rollback(ctx)
	q := sqlc.New(tx)
	actor, err := s.auth.ActiveAccountInTx(c.Request.WithContext(ctx), q)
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
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
