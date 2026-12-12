package admin

import (
	"bytes"
	"context"
	"crypto/hmac"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) registerDirectory(routes *gin.RouterGroup) {
	routes.GET("/regions", s.listRegions)
	routes.POST("/regions", s.changeRegion(true))
	routes.PATCH("/regions/:id", s.changeRegion(false))
	routes.GET("/contacts", s.listContacts)
	routes.POST("/contacts", s.changeContact("create_contact"))
	routes.PATCH("/contacts/:id", s.changeContact("update_contact"))
	routes.DELETE("/contacts/:id", s.changeContact("remove_contact"))
}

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

func listDirectory[T any](
	s *Service, c *gin.Context, targetType string,
	readPage func(context.Context, pgx.Tx, directoryScope, directoryFilters, pgtype.UUID, int) ([]T, error),
	itemID func(T) pgtype.UUID,
) {
	filters, limit, cursor, err := parseDirectoryQuery(c.Request.URL.RawQuery, targetType)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	var result directoryPage[T]
	err = s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(c, tx, false)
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
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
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
		if err := tx.QueryRow(ctx, "SELECT $1::timestamptz > clock_timestamp()", actor.StepUpUntil).Scan(&fresh); err != nil {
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

func (s *Service) newDirectoryRequest(c *gin.Context, operation string, targetID pgtype.UUID, command any) (directoryRequest, error) {
	keys := c.Request.Header.Values("Idempotency-Key")
	if len(keys) != 1 || !staffRoleKeyPattern.MatchString(keys[0]) {
		return directoryRequest{}, errInvalidInput
	}
	body, err := json.Marshal(struct {
		TargetID pgtype.UUID
		Command  any
	}{targetID, command})
	if err != nil {
		return directoryRequest{}, err
	}
	return directoryRequest{
		operation:     operation,
		keyDigest:     s.staffDigest("staff-directory-request-key", []byte(keys[0])),
		commandDigest: s.staffDigest("staff-directory-command", body),
	}, nil
}

func (request directoryRequest) replay(ctx context.Context, tx pgx.Tx, actorID pgtype.UUID) (pgtype.UUID, error) {
	// fullStaff locks the actor's account across grant checks and replay writes.
	if _, err := tx.Exec(ctx, `
		DELETE FROM public.staff_directory_requests
		WHERE actor_id = $1 AND operation = $2 AND key_digest = $3 AND expires_at <= statement_timestamp()`,
		actorID, request.operation, request.keyDigest); err != nil {
		return pgtype.UUID{}, err
	}
	var digest []byte
	var id pgtype.UUID
	err := tx.QueryRow(ctx, `
		SELECT command_digest, result_id FROM public.staff_directory_requests
		WHERE actor_id = $1 AND operation = $2 AND key_digest = $3`,
		actorID, request.operation, request.keyDigest).Scan(&digest, &id)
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
	_, err := tx.Exec(ctx, `
		INSERT INTO public.staff_directory_requests (actor_id, operation, key_digest, command_digest, result_id)
		VALUES ($1, $2, $3, $4, $5)`,
		event.ActorID, request.operation, request.keyDigest, request.commandDigest, resultID)
	if err != nil {
		return err
	}
	return insertAudit(ctx, tx, event)
}

func readDirectoryObject(c *gin.Context, maxBytes int64, required, optional, nullable []string, dst any) bool {
	contentType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || contentType != "application/json" {
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes))
	if err != nil || !utf8.Valid(raw) {
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return false
	}
	seen := make(map[string]bool, len(required)+len(optional))
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok || seen[name] || (!slices.Contains(required, name) && !slices.Contains(optional, name)) {
			return false
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil || (bytes.Equal(value, []byte("null")) && !slices.Contains(nullable, name)) {
			return false
		}
		seen[name] = true
	}
	for _, name := range required {
		if !seen[name] {
			return false
		}
	}
	end, err := decoder.Token()
	if err != nil || end != json.Delim('}') {
		return false
	}
	_, err = decoder.Token()
	return err == io.EOF && json.Unmarshal(raw, dst) == nil
}

func cleanDirectoryText(value string, maxLength int) (string, bool) {
	if strings.ContainsFunc(value, unicode.IsControl) {
		return "", false
	}
	value = strings.TrimSpace(value)
	return value, value != "" && utf8.RuneCountInString(value) <= maxLength
}
