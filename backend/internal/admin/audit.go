package admin

import (
	"context"
	"crypto/hmac"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	auditActions = []string{
		"sign_in", "sign_out", "mfa_enroll", "step_up", "grant_role", "revoke_role",
		"read_private", "grant_media_access", "deny_access", "change_status", "change_assignment", "moderate",
		"change_config", "requeue", "resolve_task", "request_deletion", "send_reply", "send_reminder", "warn_account",
	}
	auditTargetTypes = []string{
		"staff_session", "staff_grant", "case", "message", "media", "user", "responder",
		"report", "region", "contact", "job", "operator_task", "deletion", "config",
	}
)

type auditEntry struct {
	ActorID    pgtype.UUID
	TargetID   pgtype.UUID
	RegionID   pgtype.UUID
	Action     string
	TargetType string
	Reason     string
}

func insertAudit(ctx context.Context, tx pgx.Tx, entry auditEntry) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO public.staff_audit_events (actor_id, action, target_type, target_id, region_id, reason)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))`,
		entry.ActorID, entry.Action, entry.TargetType, entry.TargetID, entry.RegionID, entry.Reason)
	return err
}

type auditEvent struct {
	ID         pgtype.UUID        `json:"id"`
	ActorID    pgtype.UUID        `json:"actor_id"`
	Action     string             `json:"action"`
	TargetType string             `json:"target_type"`
	TargetID   pgtype.UUID        `json:"target_id"`
	RegionID   pgtype.UUID        `json:"region_id"`
	Reason     pgtype.Text        `json:"reason"`
	RequestID  pgtype.UUID        `json:"request_id"`
	CreatedAt  pgtype.Timestamptz `json:"created_at"`
}

type auditPage struct {
	Items      []auditEvent `json:"items"`
	NextCursor *string      `json:"next_cursor"`
}

type auditFilters struct {
	RegionID   pgtype.UUID
	ActorID    pgtype.UUID
	Action     string
	TargetType string
	TargetID   pgtype.UUID
}

type auditCursorPosition struct {
	CreatedAt pgtype.Timestamptz
	ID        pgtype.UUID
}

func (s *Service) handleAudit(c *gin.Context) {
	filters, limit, cursor, ok := parseAuditQuery(c.Request.URL.RawQuery)
	if !ok {
		writeStaffError(c, errInvalidInput)
		return
	}

	var result auditPage
	ctx := c.Request.Context()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(c, tx, false)
		if err != nil {
			return err
		}
		global := hasGlobalStaffRole(actor.Roles)
		if filters.RegionID.Valid && !global && !slices.Contains(actor.Roles, roleScope{Role: "moderator", RegionID: filters.RegionID}) {
			if err := insertAudit(ctx, tx, auditEntry{
				ActorID: actor.AccountID, Action: "deny_access", TargetType: "region", TargetID: filters.RegionID,
				Reason: "Audit region outside staff scope",
			}); err != nil {
				return err
			}
			return errAccessDenied
		}

		binding, err := json.Marshal(struct {
			Actor   pgtype.UUID
			Roles   []roleScope
			Filters auditFilters
		}{Actor: actor.AccountID, Roles: actor.Roles, Filters: filters})
		if err != nil {
			return err
		}
		position, err := s.decodeAuditCursor(cursor, binding)
		if err != nil {
			return err
		}
		regions := make([]pgtype.UUID, 0, len(actor.Roles))
		for _, role := range actor.Roles {
			if role.Role == "moderator" {
				regions = append(regions, role.RegionID)
			}
		}
		result.Items, err = readAuditPage(ctx, tx, global, regions, filters, position, limit+1)
		if err != nil {
			return err
		}
		if len(result.Items) > limit {
			result.Items = result.Items[:limit]
			last := result.Items[limit-1]
			next := s.encodeAuditCursor(last, binding)
			result.NextCursor = &next
		}
		auditedRegion := filters.RegionID
		if !auditedRegion.Valid && !global && len(regions) == 1 {
			auditedRegion = regions[0]
		}
		return insertAudit(ctx, tx, auditEntry{
			ActorID: actor.AccountID, Action: "read_private", TargetType: "config", RegionID: auditedRegion,
			Reason: "Staff audit read",
		})
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func readAuditPage(
	ctx context.Context, tx pgx.Tx, global bool, regions []pgtype.UUID, filters auditFilters, position auditCursorPosition, limit int,
) ([]auditEvent, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, actor_id, action, target_type, target_id, region_id, reason, request_id, created_at
		FROM public.staff_audit_events
		WHERE ($1::boolean OR region_id = ANY($2::uuid[]))
		  AND ($3::uuid IS NULL OR region_id = $3)
		  AND ($4::uuid IS NULL OR actor_id = $4)
		  AND ($5::text = '' OR action = $5)
		  AND ($6::text = '' OR target_type = $6)
		  AND ($7::uuid IS NULL OR target_id = $7)
		  AND ($8::timestamptz IS NULL OR (created_at, id) < ($8, $9::uuid))
		ORDER BY created_at DESC, id DESC
		LIMIT $10`,
		global, regions, filters.RegionID, filters.ActorID, filters.Action, filters.TargetType, filters.TargetID, position.CreatedAt, position.ID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows(make([]auditEvent, 0), rows, pgx.RowToStructByPos[auditEvent])
}

func parseAuditQuery(query string) (auditFilters, int, string, bool) {
	filters := auditFilters{}
	limit, cursor := 30, ""
	values, err := url.ParseQuery(query)
	if err != nil {
		return filters, 0, "", false
	}
	for name, values := range values {
		if len(values) != 1 || values[0] == "" {
			return filters, 0, "", false
		}
		value := values[0]
		var id *pgtype.UUID
		switch name {
		case "region_id":
			id = &filters.RegionID
		case "actor_id":
			id = &filters.ActorID
		case "target_id":
			id = &filters.TargetID
		case "action":
			if !slices.Contains(auditActions, value) {
				return filters, 0, "", false
			}
			filters.Action = value
		case "target_type":
			if !slices.Contains(auditTargetTypes, value) {
				return filters, 0, "", false
			}
			filters.TargetType = value
		case "limit":
			limit, err = strconv.Atoi(value)
			if err != nil || limit < 1 || limit > 100 {
				return filters, 0, "", false
			}
		case "cursor":
			if len(value) > 1024 {
				return filters, 0, "", false
			}
			cursor = value
		default:
			return filters, 0, "", false
		}
		if id != nil {
			*id = readUUID(value)
			if !id.Valid {
				return filters, 0, "", false
			}
		}
	}
	return filters, limit, cursor, true
}

const auditCursorPositionBytes = 8 + 16

func (s *Service) encodeAuditCursor(event auditEvent, binding []byte) string {
	var position [auditCursorPositionBytes]byte
	binary.BigEndian.PutUint64(position[:8], uint64(event.CreatedAt.Time.UnixMicro()))
	copy(position[8:], event.ID.Bytes[:])
	signature := s.staffDigest("audit-cursor", append(binding, position[:]...))
	return base64.RawURLEncoding.EncodeToString(append(position[:], signature...))
}

func (s *Service) decodeAuditCursor(cursor string, binding []byte) (auditCursorPosition, error) {
	position := auditCursorPosition{}
	if cursor == "" {
		return position, nil
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(cursor)
	if err != nil || len(raw) != auditCursorPositionBytes+32 {
		return position, errInvalidInput
	}
	decoded := raw[:auditCursorPositionBytes]
	if !hmac.Equal(raw[auditCursorPositionBytes:], s.staffDigest("audit-cursor", append(binding, decoded...))) {
		return position, errInvalidInput
	}
	position.CreatedAt = pgtype.Timestamptz{Time: time.UnixMicro(int64(binary.BigEndian.Uint64(decoded[:8]))).UTC(), Valid: true}
	copy(position.ID.Bytes[:], decoded[8:])
	position.ID.Valid = true
	return position, nil
}
