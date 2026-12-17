package application

import (
	"context"
	"crypto/hmac"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"time"

	cursorfmt "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application/cursor"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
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
	ActorID    value.ID
	TargetID   value.ID
	RegionID   value.ID
	Action     string
	TargetType string
	Reason     string
}

func insertAudit(ctx context.Context, tx AuditorStore, entry auditEntry) error {
	err := tx.RecordAudit(ctx, RecordAuditParams{
		ActorID:    entry.ActorID,
		Action:     entry.Action,
		TargetType: entry.TargetType,
		TargetID:   entry.TargetID,
		RegionID:   entry.RegionID,
		Reason:     entry.Reason,
	})
	return err
}

type auditPage struct {
	Items      []AuditEvent
	NextCursor *string
}

type auditFilters struct {
	RegionID   value.ID
	ActorID    value.ID
	Action     string
	TargetType string
	TargetID   value.ID
}

type auditCursorPosition struct {
	CreatedAt *time.Time
	ID        value.ID
}

func readAuditPage(
	ctx context.Context, tx GrantsStore, global bool, regions []value.ID, filters auditFilters, position auditCursorPosition, limit int,
) ([]AuditEvent, error) {
	return tx.AuditPage(ctx, AuditPageParams{
		GlobalScope: global,
		Regions:     regions,
		RegionID:    filters.RegionID,
		ActorID:     filters.ActorID,
		Action:      filters.Action,
		TargetType:  filters.TargetType,
		TargetID:    filters.TargetID,
		CreatedAt:   position.CreatedAt,
		ID:          position.ID,
		Limit:       limit,
	})
}

func ParseAuditQuery(query string) (auditFilters, int, string, bool) {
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
		var id *value.ID
		value := values[0]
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
			*id = ParseID(value)
			if !id.Valid {
				return filters, 0, "", false
			}
		}
	}
	return filters, limit, cursor, true
}

const auditCursorPositionBytes = 8 + 16

func (s Grants) encodeAuditCursor(event AuditEvent, binding []byte) string {
	var position [auditCursorPositionBytes]byte
	binary.BigEndian.PutUint64(position[:8], uint64(event.CreatedAt.UnixMicro()))
	copy(position[8:], event.ID.Bytes[:])
	signature := s.Digest("audit-cursor", append(binding, position[:]...))
	return base64.RawURLEncoding.EncodeToString(append(position[:], signature...))
}

func (s Grants) decodeAuditCursor(cursor string, binding []byte) (auditCursorPosition, error) {
	position := auditCursorPosition{}
	if cursor == "" {
		return position, nil
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(cursor)
	if err != nil || len(raw) != auditCursorPositionBytes+32 {
		return position, ErrInvalidInput
	}
	decoded := raw[:auditCursorPositionBytes]
	if !hmac.Equal(raw[auditCursorPositionBytes:], s.Digest("audit-cursor", append(binding, decoded...))) {
		return position, ErrInvalidInput
	}
	stamp := time.UnixMicro(int64(binary.BigEndian.Uint64(decoded[:8]))).UTC()
	position.CreatedAt = &stamp
	copy(position.ID.Bytes[:], decoded[8:])
	position.ID.Valid = true
	return position, nil
}

func (s Grants) AuditLog(
	ctx context.Context,
	credentials Credentials,
	filters auditFilters,
	cursor string,
	limit int,
) (auditPage, error) {
	var result auditPage
	err := s.Work(ctx, func(ctx context.Context, tx GrantsStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, false)
		if err != nil {
			return err
		}
		global := hasGlobalStaffRole(actor.Roles)
		if filters.RegionID.Valid && !global && !slices.Contains(actor.Roles, RoleScope{Role: "moderator", RegionID: filters.RegionID}) {
			if err := insertAudit(ctx, tx, auditEntry{
				ActorID: actor.AccountID, Action: "deny_access", TargetType: "region", TargetID: filters.RegionID,
				Reason: "Audit region outside staff scope",
			}); err != nil {
				return err
			}
			return errAccessDenied
		}

		binding, err := json.Marshal(struct {
			Actor   value.ID
			Roles   []cursorfmt.Role
			Filters auditFilters
		}{Actor: actor.AccountID, Roles: cursorRoles(actor.Roles), Filters: filters})
		if err != nil {
			return err
		}
		position, err := s.decodeAuditCursor(cursor, binding)
		if err != nil {
			return err
		}
		regions := make([]value.ID, 0, len(actor.Roles))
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
	return result, err
}
