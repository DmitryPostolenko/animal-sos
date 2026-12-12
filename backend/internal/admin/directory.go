package admin

import (
	"context"
	"crypto/hmac"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type directoryScope struct {
	global  bool
	regions []pgtype.UUID
}

func scopeDirectory(roles []roleScope) directoryScope {
	scope := directoryScope{global: hasGlobalStaffRole(roles), regions: make([]pgtype.UUID, 0, len(roles))}
	for _, role := range roles {
		if role.Role == "moderator" {
			scope.regions = append(scope.regions, role.RegionID)
		}
	}
	return scope
}

func (scope directoryScope) allows(region pgtype.UUID) bool {
	return scope.global || slices.Contains(scope.regions, region)
}

type directoryFilters struct {
	RegionID          pgtype.UUID
	Kind              string `json:",omitempty"`
	State             string `json:",omitempty"`
	Category          string
	Status            string
	Unassigned        bool  `json:",omitempty"`
	Stale             bool  `json:",omitempty"`
	Urgent            bool  `json:",omitempty"`
	AreaReviewPending *bool `json:",omitempty"`
}

type directoryPage[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

func parseDirectoryQuery(query, targetType string) (directoryFilters, int, string, error) {
	var filters directoryFilters
	limit, cursor := 30, ""
	values, err := url.ParseQuery(query)
	if err != nil {
		return filters, 0, "", errInvalidInput
	}
	for name, values := range values {
		if len(values) != 1 || values[0] == "" {
			return filters, 0, "", errInvalidInput
		}
		value := values[0]
		if targetType == "report" && (name == "status" || name == "target_type" || name == "appeal_status") {
			if !setReportFilter(&filters, name, value) {
				return filters, 0, "", errInvalidInput
			}
			continue
		}
		if targetType == "media" && name == "moderation_state" {
			if !slices.Contains([]string{"pending", "allowed_restricted", "blocked"}, value) {
				return filters, 0, "", errInvalidInput
			}
			filters.State = value
			continue
		}
		if targetType == "operations" && name != "region_id" {
			return filters, 0, "", errInvalidInput
		}
		switch name {
		case "region_id":
			filters.RegionID = readUUID(value)
			if targetType == "region" || targetType == "events" || targetType == "assignment_candidates" || !filters.RegionID.Valid {
				return filters, 0, "", errInvalidInput
			}
		case "kind", "state":
			if !validQueueFilter(targetType, name, value) {
				return filters, 0, "", errInvalidInput
			}
			if name == "kind" {
				filters.Kind = value
			} else {
				filters.State = value
			}
		case "status":
			if targetType == "deletion" && slices.Contains([]string{"requested", "processing", "completed", "failed"}, value) {
				filters.Status = value
				continue
			}
			if targetType != "case" || !slices.Contains([]string{"open", "accepted", "in_progress", "completed", "cancelled"}, value) {
				return filters, 0, "", errInvalidInput
			}
			filters.Status = value
		case "unassigned", "urgent", "stale":
			if targetType != "case" || (value != "true" && value != "false") {
				return filters, 0, "", errInvalidInput
			}
			switch name {
			case "unassigned":
				filters.Unassigned = value == "true"
			case "urgent":
				filters.Urgent = value == "true"
			case "stale":
				filters.Stale = value == "true"
			}
		case "category":
			if targetType != "contact" || !geo.ValidContactCategory(value) {
				return filters, 0, "", errInvalidInput
			}
			filters.Category = value
		case "verification_status":
			if (targetType == "contact" && (value == "current" || value == "expired")) ||
				(targetType == "responder" && validResponderStatus(value)) {
				filters.Status = value
			} else {
				return filters, 0, "", errInvalidInput
			}
		case "area_review_pending":
			if targetType != "responder" || (value != "true" && value != "false") {
				return filters, 0, "", errInvalidInput
			}
			pending := value == "true"
			filters.AreaReviewPending = &pending
		case "limit":
			limit, err = strconv.Atoi(value)
			if err != nil || limit < 1 || limit > 100 {
				return filters, 0, "", errInvalidInput
			}
		case "cursor":
			if len(value) > 1024 {
				return filters, 0, "", errInvalidInput
			}
			cursor = value
		default:
			return filters, 0, "", errInvalidInput
		}
	}
	return filters, limit, cursor, nil
}

func (s *Service) encodeDirectoryCursor(id pgtype.UUID, binding []byte) string {
	signature := s.staffDigest("staff-directory-cursor", append(binding, id.Bytes[:]...))
	return base64.RawURLEncoding.EncodeToString(append(id.Bytes[:], signature...))
}

func (s *Service) decodeDirectoryCursor(cursor string, binding []byte) (pgtype.UUID, error) {
	var id pgtype.UUID
	if cursor == "" {
		return id, nil
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(cursor)
	if err != nil || len(raw) != len(id.Bytes)+32 {
		return id, errInvalidInput
	}
	position, signature := raw[:len(id.Bytes)], raw[len(id.Bytes):]
	if !hmac.Equal(signature, s.staffDigest("staff-directory-cursor", append(binding, position...))) {
		return id, errInvalidInput
	}
	copy(id.Bytes[:], position)
	id.Valid = true
	return id, nil
}

func denyDirectory(ctx context.Context, tx pgx.Tx, actor staffPrincipal, targetType, reason string, denial error) error {
	if err := insertAudit(ctx, tx, auditEntry{
		ActorID: actor.AccountID, Action: "deny_access", TargetType: targetType, Reason: reason,
	}); err != nil {
		return err
	}
	return denial
}

func requireDirectoryStepUp(ctx context.Context, tx pgx.Tx, actor staffPrincipal, targetType string) error {
	var fresh bool
	if actor.StepUpUntil.Valid {
		if err := postgres.CheckStepUp(ctx, tx, actor.StepUpUntil).Scan(&fresh); err != nil {
			return err
		}
	}
	if !fresh {
		return denyDirectory(ctx, tx, actor, targetType, "Fresh staff authentication required", errStepUpRequired)
	}
	return nil
}

type directoryRequest struct {
	operation     string
	keyDigest     []byte
	commandDigest []byte
}

func (request directoryRequest) replay(ctx context.Context, tx pgx.Tx, actorID pgtype.UUID) (pgtype.UUID, error) {
	// fullStaff locks the actor's account across grant checks and replay writes.
	if _, err := postgres.ExpireRequest(ctx, tx, actorID, request.operation, request.keyDigest); err != nil {
		return pgtype.UUID{}, err
	}
	var digest []byte
	var id pgtype.UUID
	err := postgres.ReadRequest(ctx, tx, actorID, request.operation, request.keyDigest).Scan(&digest, &id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return id, nil
	case err != nil:
		return id, err
	case !hmac.Equal(digest, request.commandDigest):
		return pgtype.UUID{}, errStaffRoleKeyReused
	default:
		return id, nil
	}
}

func (request directoryRequest) record(ctx context.Context, tx pgx.Tx, resultID pgtype.UUID, event auditEntry) error {
	_, err := postgres.RecordRequest(ctx, tx, postgres.RecordRequestParams{
		ActorID:       event.ActorID,
		Operation:     request.operation,
		KeyDigest:     request.keyDigest,
		CommandDigest: request.commandDigest,
		ResultID:      resultID,
	})
	if err != nil {
		return err
	}
	return insertAudit(ctx, tx, event)
}

func cleanDirectoryText(value string, maxLength int) (string, bool) {
	if strings.ContainsFunc(value, unicode.IsControl) {
		return "", false
	}
	value = strings.TrimSpace(value)
	return value, value != "" && utf8.RuneCountInString(value) <= maxLength
}

func loadDirectory[T any](ctx context.Context,
	s *Service,
	credentials staffCredentials,
	filters directoryFilters,
	targetType string,
	cursor string,
	readPage directoryReader[T],
	limit int,
	itemID func(T) pgtype.UUID,
) (directoryPage[T], error) {
	var result directoryPage[T]
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(ctx, credentials, tx, false)
		if err != nil {
			return err
		}
		scope := scopeDirectory(actor.Roles)
		if filters.RegionID.Valid && !scope.allows(filters.RegionID) {
			return denyDirectory(ctx, tx, actor, targetType, "Directory region outside staff scope", errAccessDenied)
		}
		binding, err := json.Marshal(struct {
			Actor   pgtype.UUID
			Roles   []roleScope
			Target  string
			Filters directoryFilters
		}{actor.AccountID, actor.Roles, targetType, filters})
		if err != nil {
			return err
		}
		position, err := s.decodeDirectoryCursor(cursor, binding)
		if err != nil {
			return err
		}
		result.Items, err = readPage(ctx, tx, scope, filters, position, limit+1)
		if err != nil {
			return err
		}
		if len(result.Items) > limit {
			result.Items = result.Items[:limit]
			next := s.encodeDirectoryCursor(itemID(result.Items[limit-1]), binding)
			result.NextCursor = &next
		}
		region := filters.RegionID
		if !region.Valid && !scope.global && len(scope.regions) == 1 {
			region = scope.regions[0]
		}
		return insertAudit(ctx, tx, auditEntry{
			ActorID: actor.AccountID, Action: "read_private", TargetType: targetType, RegionID: region,
			Reason: "Staff directory read",
		})
	})
	return result, err
}

type directoryReader[T any] func(context.Context, pgx.Tx, directoryScope, directoryFilters, pgtype.UUID, int) ([]T, error)
