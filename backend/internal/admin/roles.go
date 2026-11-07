package admin

import (
	"bytes"
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	errStaffNotFound      = &staffProblem{status: http.StatusNotFound, code: "NOT_FOUND"}
	errStaffRoleConflict  = &staffProblem{status: http.StatusConflict, code: "STAFF_ROLE_CONFLICT"}
	errLastActiveAdmin    = &staffProblem{status: http.StatusConflict, code: "LAST_ACTIVE_ADMIN"}
	errStaffRoleKeyReused = &staffProblem{status: http.StatusConflict, code: "IDEMPOTENCY_KEY_REUSED"}
	staffRoleKeyPattern   = regexp.MustCompile("^[A-Za-z0-9_-]{16,128}$")
)

type staffRole struct {
	ID         pgtype.UUID        `json:"id"`
	UserID     pgtype.UUID        `json:"user_id"`
	Role       string             `json:"role"`
	RegionID   pgtype.UUID        `json:"region_id"`
	AssignedAt pgtype.Timestamptz `json:"assigned_at"`
	RevokedAt  pgtype.Timestamptz `json:"-"`
}

type staffRoleCommand struct {
	UserID   pgtype.UUID
	GrantID  pgtype.UUID
	Role     string
	RegionID pgtype.UUID
	Reason   string
}

func (s *Service) handleRoleChange(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		command, ok := readStaffRoleCommand(c, action)
		keys := c.Request.Header.Values("Idempotency-Key")
		if !ok || len(keys) != 1 || !staffRoleKeyPattern.MatchString(keys[0]) {
			writeStaffError(c, errInvalidInput)
			return
		}
		body, err := json.Marshal(command)
		if err != nil {
			writeStaffError(c, err)
			return
		}
		keyDigest := s.staffDigest("staff-role-request-key", []byte(keys[0]))
		commandDigest := s.staffDigest("staff-role-command", body)

		var result staffRole
		ctx := c.Request.Context()
		err = s.tx(ctx, func(tx pgx.Tx) error {
			if err := lockStaffRoleChanges(ctx, tx); err != nil {
				return err
			}
			actor, err := s.fullStaff(c, tx, true)
			if err != nil {
				return err
			}
			if !hasGlobalStaffRole(actor.Roles) {
				return denyStaffRoleChange(ctx, tx, actor.AccountID, errAccessDenied, "Global administrator grant required")
			}
			if !actor.StepUpUntil.Valid {
				return denyStaffRoleChange(ctx, tx, actor.AccountID, errStepUpRequired, "Fresh staff authentication required")
			}
			var fresh bool
			if err := tx.QueryRow(ctx, "SELECT $1::timestamptz > clock_timestamp()", actor.StepUpUntil).Scan(&fresh); err != nil {
				return err
			}
			if !fresh {
				return denyStaffRoleChange(ctx, tx, actor.AccountID, errStepUpRequired, "Fresh staff authentication required")
			}
			result, err = changeStaffRole(ctx, tx, actor.AccountID, action, command, keyDigest, commandDigest)
			return err
		})
		if err != nil {
			writeStaffError(c, err)
			return
		}
		if action == "grant_role" {
			c.JSON(http.StatusCreated, result)
			return
		}
		c.Status(http.StatusNoContent)
	}
}

func denyStaffRoleChange(ctx context.Context, tx pgx.Tx, actorID pgtype.UUID, denial error, reason string) error {
	if err := insertAudit(ctx, tx, auditEntry{
		ActorID: actorID, Action: "deny_access", TargetType: "staff_grant", Reason: reason,
	}); err != nil {
		return err
	}
	return denial
}

func changeStaffRole(
	ctx context.Context, tx pgx.Tx, actorID pgtype.UUID, action string, command staffRoleCommand, keyDigest, commandDigest []byte,
) (staffRole, error) {
	var accountStatus string
	err := tx.QueryRow(ctx, "SELECT status FROM public.identity_accounts WHERE id = $1 FOR UPDATE", command.UserID).Scan(&accountStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return staffRole{}, errStaffNotFound
	}
	if err != nil {
		return staffRole{}, err
	}
	var grant staffRole
	if action == "grant_role" {
		if accountStatus != "active" {
			return staffRole{}, errStaffNotFound
		}
		if command.RegionID.Valid {
			var regionID pgtype.UUID
			err := tx.QueryRow(ctx, "SELECT id FROM public.service_regions WHERE id = $1 FOR KEY SHARE", command.RegionID).Scan(&regionID)
			if errors.Is(err, pgx.ErrNoRows) {
				return staffRole{}, errStaffNotFound
			}
			if err != nil {
				return staffRole{}, err
			}
		}
	} else {
		grant, err = readStaffRole(ctx, tx, command.GrantID, command.UserID)
		if err != nil {
			return staffRole{}, err
		}
	}

	if _, err := tx.Exec(ctx, `
		DELETE FROM public.staff_role_requests
		WHERE actor_id = $1 AND action = $2 AND key_digest = $3 AND expires_at <= statement_timestamp()`,
		actorID, action, keyDigest); err != nil {
		return staffRole{}, err
	}
	var recordedDigest []byte
	var resultID pgtype.UUID
	err = tx.QueryRow(ctx, `
		SELECT command_digest, grant_id FROM public.staff_role_requests
		WHERE actor_id = $1 AND action = $2 AND key_digest = $3`,
		actorID, action, keyDigest).Scan(&recordedDigest, &resultID)
	switch {
	case err == nil:
		if !hmac.Equal(recordedDigest, commandDigest) {
			return staffRole{}, errStaffRoleKeyReused
		}
		if action == "revoke_role" {
			return grant, nil
		}
		result, err := readStaffRole(ctx, tx, resultID, command.UserID)
		if err == nil && result.RevokedAt.Valid {
			return staffRole{}, errStaffNotFound
		}
		return result, err
	case !errors.Is(err, pgx.ErrNoRows):
		return staffRole{}, err
	}

	var safeReason string
	if action == "grant_role" {
		grant, err = createStaffRole(ctx, tx, command)
		safeReason = "Manual staff role grant"
	} else {
		err = revokeStaffRole(ctx, tx, grant, accountStatus)
		safeReason = "Manual staff role revocation"
	}
	if err != nil {
		return staffRole{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO public.staff_role_requests (actor_id, action, key_digest, command_digest, grant_id)
		VALUES ($1, $2, $3, $4, $5)`, actorID, action, keyDigest, commandDigest, grant.ID); err != nil {
		return staffRole{}, err
	}
	// Free-text reasons may contain private data. Keep only a keyed command
	// digest for replay and a controlled operational reason in the audit.
	err = insertAudit(ctx, tx, auditEntry{
		ActorID: actorID, Action: action, TargetType: "staff_grant", TargetID: grant.ID, RegionID: grant.RegionID, Reason: safeReason,
	})
	return grant, err
}

func readStaffRole(ctx context.Context, tx pgx.Tx, grantID, userID pgtype.UUID) (staffRole, error) {
	var grant staffRole
	err := tx.QueryRow(ctx, `
		SELECT id, account_id, role, region_id, assigned_at, revoked_at FROM public.staff_grants
		WHERE id = $1 AND account_id = $2`, grantID, userID).
		Scan(&grant.ID, &grant.UserID, &grant.Role, &grant.RegionID, &grant.AssignedAt, &grant.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return staffRole{}, errStaffNotFound
	}
	return grant, err
}

func createStaffRole(ctx context.Context, tx pgx.Tx, command staffRoleCommand) (staffRole, error) {
	var grant staffRole
	err := tx.QueryRow(ctx, `
		INSERT INTO public.staff_grants (account_id, role, region_id)
		SELECT $1, $2, $3
		WHERE (SELECT count(*) FROM public.staff_grants WHERE account_id = $1 AND revoked_at IS NULL) < 100
		ON CONFLICT DO NOTHING
		RETURNING id, account_id, role, region_id, assigned_at, revoked_at`, command.UserID, command.Role, command.RegionID).
		Scan(&grant.ID, &grant.UserID, &grant.Role, &grant.RegionID, &grant.AssignedAt, &grant.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return staffRole{}, errStaffRoleConflict
	}
	return grant, err
}

func revokeStaffRole(ctx context.Context, tx pgx.Tx, grant staffRole, accountStatus string) error {
	if grant.RevokedAt.Valid {
		return errStaffRoleConflict
	}
	if grant.Role == "admin" && accountStatus == "active" {
		var anotherAdmin pgtype.UUID
		err := tx.QueryRow(ctx, `
			SELECT account.id
			FROM public.staff_grants AS staff_grant
			JOIN public.identity_accounts AS account ON account.id = staff_grant.account_id
			WHERE staff_grant.role = 'admin' AND staff_grant.revoked_at IS NULL AND account.status = 'active' AND account.id <> $1
			LIMIT 1 FOR SHARE OF account`, grant.UserID).Scan(&anotherAdmin)
		if errors.Is(err, pgx.ErrNoRows) {
			return errLastActiveAdmin
		}
		if err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, "UPDATE public.staff_grants SET revoked_at = statement_timestamp() WHERE id = $1", grant.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE public.staff_sessions SET revoked_at = statement_timestamp(), step_up_until = NULL
		WHERE account_id = $1 AND revoked_at IS NULL`, grant.UserID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "DELETE FROM public.staff_pending WHERE account_id = $1", grant.UserID)
	return err
}

func readStaffRoleCommand(c *gin.Context, action string) (staffRoleCommand, bool) {
	command := staffRoleCommand{UserID: readUUID(c.Param("user_id"))}
	if !command.UserID.Valid {
		return command, false
	}
	allowed := []string{"role", "region_id", "reason"}
	if action == "revoke_role" {
		command.GrantID = readUUID(c.Param("role_id"))
		if !command.GrantID.Valid {
			return command, false
		}
		allowed = []string{"confirm", "reason"}
	}
	body, ok := readStaffRoleObject(c, allowed)
	if !ok || json.Unmarshal(body["reason"], &command.Reason) != nil || strings.ContainsFunc(command.Reason, unicode.IsControl) {
		return command, false
	}
	command.Reason = strings.TrimSpace(command.Reason)
	if command.Reason == "" || utf8.RuneCountInString(command.Reason) > 500 {
		return command, false
	}
	if action == "revoke_role" {
		return command, bytes.Equal(body["confirm"], []byte("true"))
	}
	if json.Unmarshal(body["role"], &command.Role) != nil {
		return command, false
	}
	switch command.Role {
	case "admin":
		return command, bytes.Equal(body["region_id"], []byte("null"))
	case "moderator":
		var region string
		if json.Unmarshal(body["region_id"], &region) != nil {
			return command, false
		}
		command.RegionID = readUUID(region)
		return command, command.RegionID.Valid
	default:
		return command, false
	}
}

func readStaffRoleObject(c *gin.Context, required []string) (map[string]json.RawMessage, bool) {
	contentType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || contentType != "application/json" {
		return nil, false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
	if err != nil || !utf8.Valid(raw) {
		return nil, false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return nil, false
	}
	fields := make(map[string]json.RawMessage, len(required))
	for _, name := range required {
		fields[name] = nil
	}
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		previous, required := fields[name]
		if err != nil || !ok || !required || previous != nil {
			return nil, false
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, false
		}
		fields[name] = value
	}
	for _, value := range fields {
		if value == nil {
			return nil, false
		}
	}
	end, err := decoder.Token()
	if err != nil || end != json.Delim('}') {
		return nil, false
	}
	_, err = decoder.Token()
	return fields, err == io.EOF
}
