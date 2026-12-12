package application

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

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type directoryScope struct {
	global  bool
	regions []value.ID
}

func scopeDirectory(roles []RoleScope) directoryScope {
	scope := directoryScope{global: hasGlobalStaffRole(roles), regions: make([]value.ID, 0, len(roles))}
	for _, role := range roles {
		if role.Role == "moderator" {
			scope.regions = append(scope.regions, role.RegionID)
		}
	}
	return scope
}

func (scope directoryScope) allows(region value.ID) bool {
	return scope.global || slices.Contains(scope.regions, region)
}

type directoryFilters struct {
	RegionID          value.ID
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

func ParseDirectoryQuery(query, targetType string) (directoryFilters, int, string, error) {
	var filters directoryFilters
	limit, cursor := 30, ""
	values, err := url.ParseQuery(query)
	if err != nil {
		return filters, 0, "", ErrInvalidInput
	}
	for name, values := range values {
		if len(values) != 1 || values[0] == "" {
			return filters, 0, "", ErrInvalidInput
		}
		value := values[0]
		if targetType == "report" && (name == "status" || name == "target_type" || name == "appeal_status") {
			if !setReportFilter(&filters, name, value) {
				return filters, 0, "", ErrInvalidInput
			}
			continue
		}
		if targetType == "media" && name == "moderation_state" {
			if !slices.Contains([]string{"pending", "allowed_restricted", "blocked"}, value) {
				return filters, 0, "", ErrInvalidInput
			}
			filters.State = value
			continue
		}
		if targetType == "operations" && name != "region_id" {
			return filters, 0, "", ErrInvalidInput
		}
		switch name {
		case "region_id":
			filters.RegionID = ParseID(value)
			if targetType == "region" || targetType == "events" || targetType == "assignment_candidates" || !filters.RegionID.Valid {
				return filters, 0, "", ErrInvalidInput
			}
		case "kind", "state":
			if !validQueueFilter(targetType, name, value) {
				return filters, 0, "", ErrInvalidInput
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
				return filters, 0, "", ErrInvalidInput
			}
			filters.Status = value
		case "unassigned", "urgent", "stale":
			if targetType != "case" || (value != "true" && value != "false") {
				return filters, 0, "", ErrInvalidInput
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
				return filters, 0, "", ErrInvalidInput
			}
			filters.Category = value
		case "verification_status":
			if (targetType == "contact" && (value == "current" || value == "expired")) ||
				(targetType == "responder" && validResponderStatus(value)) {
				filters.Status = value
			} else {
				return filters, 0, "", ErrInvalidInput
			}
		case "area_review_pending":
			if targetType != "responder" || (value != "true" && value != "false") {
				return filters, 0, "", ErrInvalidInput
			}
			pending := value == "true"
			filters.AreaReviewPending = &pending
		case "limit":
			limit, err = strconv.Atoi(value)
			if err != nil || limit < 1 || limit > 100 {
				return filters, 0, "", ErrInvalidInput
			}
		case "cursor":
			if len(value) > 1024 {
				return filters, 0, "", ErrInvalidInput
			}
			cursor = value
		default:
			return filters, 0, "", ErrInvalidInput
		}
	}
	return filters, limit, cursor, nil
}

func (s Access) encodeDirectoryCursor(id value.ID, binding []byte) string {
	signature := s.Digest("staff-directory-cursor", append(binding, id.Bytes[:]...))
	return base64.RawURLEncoding.EncodeToString(append(id.Bytes[:], signature...))
}

func (s Access) decodeDirectoryCursor(cursor string, binding []byte) (value.ID, error) {
	var id value.ID
	if cursor == "" {
		return id, nil
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(cursor)
	if err != nil || len(raw) != len(id.Bytes)+32 {
		return id, ErrInvalidInput
	}
	position, signature := raw[:len(id.Bytes)], raw[len(id.Bytes):]
	if !hmac.Equal(signature, s.Digest("staff-directory-cursor", append(binding, position...))) {
		return id, ErrInvalidInput
	}
	copy(id.Bytes[:], position)
	id.Valid = true
	return id, nil
}

func denyDirectory(ctx context.Context, tx AuditorStore, actor Principal, targetType, reason string, denial error) error {
	if err := insertAudit(ctx, tx, auditEntry{
		ActorID: actor.AccountID, Action: "deny_access", TargetType: targetType, Reason: reason,
	}); err != nil {
		return err
	}
	return denial
}

func requireDirectoryStepUp(ctx context.Context, tx AccessStore, actor Principal, targetType string) error {
	var fresh bool
	if actor.StepUpUntil != nil {
		checkStepUpValue, err := tx.CheckStepUp(ctx, actor.StepUpUntil)
		fresh = checkStepUpValue
		if err != nil {
			return err
		}
	}
	if !fresh {
		return denyDirectory(ctx, tx, actor, targetType, "Fresh staff authentication required", errStepUpRequired)
	}
	return nil
}

type Request struct {
	Operation                string
	KeyDigest, CommandDigest []byte
}

func (request Request) replay(ctx context.Context, tx ChangeStore, actorID value.ID) (value.ID, error) {
	// fullStaff locks the actor's account across grant checks and replay writes.
	if err := tx.ExpireRequest(ctx, actorID, request.Operation, request.KeyDigest); err != nil {
		return value.ID{}, err
	}
	var digest []byte
	var id value.ID
	readRequestData, err := tx.ReadRequest(ctx, actorID, request.Operation, request.KeyDigest)
	digest = readRequestData.Digest
	id = readRequestData.ID
	switch {
	case errors.Is(err, value.ErrMissing):
		return id, nil
	case err != nil:
		return id, err
	case !hmac.Equal(digest, request.CommandDigest):
		return value.ID{}, errStaffRoleKeyReused
	default:
		return id, nil
	}
}

func (request Request) record(ctx context.Context, tx ChangeStore, resultID value.ID, event auditEntry) error {
	err := tx.RecordRequest(ctx, RecordRequestParams{
		ActorID:       event.ActorID,
		Operation:     request.Operation,
		KeyDigest:     request.KeyDigest,
		CommandDigest: request.CommandDigest,
		ResultID:      resultID,
	})
	if err != nil {
		return err
	}
	return insertAudit(ctx, tx, event)
}

func CleanDirectoryText(value string, maxLength int) (string, bool) {
	if strings.ContainsFunc(value, unicode.IsControl) {
		return "", false
	}
	value = strings.TrimSpace(value)
	return value, value != "" && utf8.RuneCountInString(value) <= maxLength
}

func loadDirectory[T any, P AccessStore](ctx context.Context,
	s Access, work Work[P],
	credentials Credentials,
	filters directoryFilters,
	targetType string,
	cursor string,
	readPage directoryReader[T, P],
	limit int,
	itemID func(T) value.ID,
) (directoryPage[T], error) {
	var result directoryPage[T]
	err := work(ctx, func(ctx context.Context, tx P) error {
		actor, err := s.fullStaff(ctx, credentials, tx, false)
		if err != nil {
			return err
		}
		scope := scopeDirectory(actor.Roles)
		if filters.RegionID.Valid && !scope.allows(filters.RegionID) {
			return denyDirectory(ctx, tx, actor, targetType, "Directory region outside staff scope", errAccessDenied)
		}
		binding, err := json.Marshal(struct {
			Actor   value.ID
			Roles   []RoleScope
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

type directoryReader[T any, P AccessStore] func(context.Context, P, directoryScope, directoryFilters, value.ID, int) ([]T, error)
