package admin

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type staffContact struct {
	ID                 pgtype.UUID `json:"id"`
	RegionID           pgtype.UUID `json:"region_id"`
	Category           string      `json:"category"`
	Capabilities       []string    `json:"capabilities"`
	OrganizationName   *string     `json:"organization_name"`
	Name               string      `json:"name"`
	Phone              *string     `json:"phone"`
	URL                *string     `json:"url"`
	Hours              geo.Hours   `json:"hours"`
	VerifiedAt         time.Time   `json:"verified_at"`
	ExpiresAt          time.Time   `json:"expires_at"`
	VerificationStatus string      `json:"verification_status"`
	IsDemo             bool        `json:"is_demo"`
}

type staffContactRow struct {
	staffContact
	individualName *string
	removed        bool
}

type contactCommand struct {
	ID               pgtype.UUID         `json:"-"`
	RegionID         string              `json:"region_id"`
	Category         *string             `json:"category"`
	Capabilities     *[]string           `json:"capabilities"`
	OrganizationName optionalContactText `json:"organization_name"`
	Name             optionalContactText `json:"name"`
	Phone            optionalContactText `json:"phone"`
	URL              optionalContactText `json:"url"`
	Hours            *geo.Hours          `json:"hours"`
	VerifiedAt       *contactTime        `json:"verified_at"`
	ExpiresAt        *contactTime        `json:"expires_at"`
	Reason           string              `json:"reason"`
	Confirm          bool                `json:"confirm"`
}

type optionalContactText struct {
	Present bool
	Value   *string
}

func (p *optionalContactText) UnmarshalJSON(data []byte) error {
	p.Present = true
	return json.Unmarshal(data, &p.Value)
}

func (p optionalContactText) merge(previous *string) *string {
	if p.Present {
		return p.Value
	}
	return previous
}

type contactTime struct{ time.Time }

func (t *contactTime) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	if !strings.HasSuffix(value, "Z") || strings.ContainsRune(value, ',') {
		return errInvalidInput
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	t.Time = parsed.Truncate(time.Microsecond)
	return err
}

const (
	contactIsCurrent    = "(verified_at <= statement_timestamp() AND expires_at > statement_timestamp())"
	staffContactColumns = `
		id, region_id, category, capabilities, organization_name, name, phone, url, hours,
		verified_at, expires_at, CASE WHEN ` + contactIsCurrent + ` THEN 'current' ELSE 'expired' END,
		is_demo, removed_at IS NOT NULL`
)

var (
	formattedPhone = regexp.MustCompile(`^\+[0-9() .-]{6,39}$`)
	e164Phone      = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)
	phoneSpacing   = strings.NewReplacer("(", "", ")", "", " ", "", ".", "", "-", "")
)

func validContactCapabilities(capabilities []string) bool {
	if capabilities == nil || len(capabilities) > 4 {
		return false
	}
	for i, value := range capabilities {
		if !geo.ValidCapability(value) ||
			slices.Contains(capabilities[:i], value) {
			return false
		}
	}
	return true
}

func (s *Service) listContacts(c *gin.Context) {
	listDirectory(s, c, "contact", readStaffContactPage, func(contact staffContact) pgtype.UUID { return contact.ID })
}

func readStaffContactPage(
	ctx context.Context, tx pgx.Tx, scope directoryScope, filters directoryFilters, after pgtype.UUID, limit int,
) ([]staffContact, error) {
	rows, err := tx.Query(ctx, `
		SELECT `+staffContactColumns+` FROM public.regional_contacts
		WHERE removed_at IS NULL
		  AND ($1::boolean OR region_id = ANY($2::uuid[]))
		  AND ($3::uuid IS NULL OR region_id = $3)
		  AND ($4::text = '' OR category = $4)
		  AND ($5::text = '' OR `+contactIsCurrent+` = ($5 = 'current'))
		  AND ($6::uuid IS NULL OR id > $6)
		ORDER BY id LIMIT $7`, scope.global, scope.regions, filters.RegionID, filters.Category, filters.Status, after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows(make([]staffContact, 0), rows, func(row pgx.CollectableRow) (staffContact, error) {
		contact, err := scanStaffContact(row)
		return contact.staffContact, err
	})
}

func scanStaffContact(row pgx.Row) (staffContactRow, error) {
	var contact staffContactRow
	err := row.Scan(&contact.ID, &contact.RegionID, &contact.Category, &contact.Capabilities, &contact.OrganizationName,
		&contact.individualName, &contact.Phone, &contact.URL, &contact.Hours, &contact.VerifiedAt, &contact.ExpiresAt,
		&contact.VerificationStatus, &contact.IsDemo, &contact.removed)
	if errors.Is(err, pgx.ErrNoRows) {
		return contact, errStaffNotFound
	}
	if err != nil {
		return contact, err
	}
	if contact.individualName != nil {
		contact.Name = *contact.individualName
	} else if contact.OrganizationName != nil {
		contact.Name = *contact.OrganizationName
	}
	contact.VerifiedAt = contact.VerifiedAt.UTC()
	contact.ExpiresAt = contact.ExpiresAt.UTC()
	return contact, nil
}

func readContactCommand(c *gin.Context, operation string) (contactCommand, bool) {
	var command contactCommand
	details := []string{"category", "capabilities", "organization_name", "name", "phone", "url", "hours", "verified_at", "expires_at"}
	nullable := []string{"organization_name", "name", "phone", "url"}
	required, optional := []string{"reason"}, details
	switch operation {
	case "create_contact":
		required, optional = append(append(required, "region_id"), details...), nil
	case "remove_contact":
		required, optional = append(required, "confirm"), nil
	}
	if !readDirectoryObject(c, 8192, required, optional, nullable, &command) {
		return command, false
	}
	var valid bool
	command.Reason, valid = cleanDirectoryText(command.Reason, 500)
	if !valid {
		return command, false
	}
	if operation == "create_contact" {
		regionID := readUUID(command.RegionID)
		if !regionID.Valid {
			return command, false
		}
		command.RegionID = regionID.String()
	} else {
		command.ID = readUUID(c.Param("id"))
		if !command.ID.Valid {
			return command, false
		}
	}
	if operation == "remove_contact" {
		return command, command.Confirm
	}
	if operation == "update_contact" &&
		command.Category == nil && command.Capabilities == nil && !command.OrganizationName.Present && !command.Name.Present &&
		!command.Phone.Present && !command.URL.Present && command.Hours == nil && command.VerifiedAt == nil && command.ExpiresAt == nil {
		return command, false
	}
	if command.Category != nil && !geo.ValidContactCategory(*command.Category) {
		return command, false
	}
	if command.Capabilities != nil {
		if !validContactCapabilities(*command.Capabilities) {
			return command, false
		}
		slices.Sort(*command.Capabilities)
	}
	if command.Hours != nil {
		if !geo.ValidHours(*command.Hours) {
			return command, false
		}
		slices.SortFunc(*command.Hours, func(a, b geo.Interval) int {
			if a.DayOfWeek != b.DayOfWeek {
				return cmp.Compare(a.DayOfWeek, b.DayOfWeek)
			}
			return cmp.Compare(a.OpensAt, b.OpensAt)
		})
	}
	for _, name := range []*optionalContactText{&command.Name, &command.OrganizationName} {
		if name.Value != nil {
			*name.Value, valid = cleanDirectoryText(*name.Value, 120)
			if !valid {
				return command, false
			}
		}
	}
	if command.Phone.Value != nil {
		phone := *command.Phone.Value
		if !formattedPhone.MatchString(phone) {
			return command, false
		}
		phone = phoneSpacing.Replace(phone)
		if !e164Phone.MatchString(phone) {
			return command, false
		}
		*command.Phone.Value = phone
	}
	if command.URL.Value != nil && !validContactURL(*command.URL.Value) {
		return command, false
	}
	return command, true
}

func validContactURL(value string) bool {
	if len(value) > 2048 || !strings.HasPrefix(value, "https://") || strings.ContainsAny(value, "?#") ||
		strings.ContainsFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return false
	}
	u, err := url.Parse(value)
	return err == nil && u.Hostname() != "" && u.User == nil
}

func (s *Service) changeContact(operation string) gin.HandlerFunc {
	return func(c *gin.Context) {
		command, ok := readContactCommand(c, operation)
		if !ok {
			writeStaffError(c, errInvalidInput)
			return
		}
		request, err := s.newDirectoryRequest(c, operation, command.ID, command)
		if err != nil {
			writeStaffError(c, err)
			return
		}

		ctx := c.Request.Context()
		var result staffContact
		err = s.tx(ctx, func(tx pgx.Tx) error {
			actor, err := s.fullStaff(c, tx, true)
			if err != nil {
				return err
			}
			scope := scopeDirectory(actor.Roles)
			contact, err := resolveContactCommand(ctx, tx, actor, scope, operation, command)
			if err != nil {
				return err
			}
			replayID, err := request.replay(ctx, tx, actor.AccountID)
			if err != nil {
				return err
			}
			if replayID.Valid {
				result, err = replayContact(ctx, tx, scope, operation, replayID, contact)
				return err
			}
			if contact.removed {
				return errStaffNotFound
			}
			reason := "Manual contact update"
			switch operation {
			case "remove_contact":
				reason = "Manual contact removal"
				err = removeStaffContact(ctx, tx, contact.ID)
			default:
				if operation == "create_contact" {
					reason = "Manual contact creation"
				}
				contact, err = saveStaffContact(ctx, tx, contact, command)
			}
			if err != nil {
				return err
			}
			result = contact.staffContact
			return request.record(ctx, tx, result.ID, auditEntry{
				ActorID: actor.AccountID, Action: "change_config", TargetType: "contact",
				TargetID: result.ID, RegionID: result.RegionID, Reason: reason,
			})
		})
		if err != nil {
			writeStaffError(c, err)
			return
		}
		switch operation {
		case "create_contact":
			c.JSON(http.StatusCreated, result)
		case "remove_contact":
			c.Status(http.StatusNoContent)
		default:
			c.JSON(http.StatusOK, result)
		}
	}
}

func resolveContactCommand(
	ctx context.Context, tx pgx.Tx, actor staffPrincipal, scope directoryScope, operation string, command contactCommand,
) (staffContactRow, error) {
	if operation == "create_contact" {
		var contact staffContactRow
		region := readUUID(command.RegionID)
		if !scope.allows(region) {
			return contact, denyDirectory(ctx, tx, actor, "contact", "Contact region outside staff scope", errAccessDenied)
		}
		err := tx.QueryRow(ctx, "SELECT id FROM public.service_regions WHERE id = $1 FOR KEY SHARE", region).Scan(&contact.RegionID)
		if errors.Is(err, pgx.ErrNoRows) {
			err = errStaffNotFound
		}
		return contact, err
	}

	contact, err := readStaffContact(ctx, tx, scope, command.ID)
	if errors.Is(err, errStaffNotFound) || (err == nil && contact.removed && operation != "remove_contact") {
		return contact, denyDirectory(ctx, tx, actor, "contact", "Contact unavailable in current staff scope", errStaffNotFound)
	}
	if err != nil {
		return contact, err
	}
	if operation == "remove_contact" {
		err = requireDirectoryStepUp(ctx, tx, actor, "contact")
	}
	return contact, err
}

func readStaffContact(ctx context.Context, tx pgx.Tx, scope directoryScope, id pgtype.UUID) (staffContactRow, error) {
	return scanStaffContact(tx.QueryRow(ctx, `
		SELECT `+staffContactColumns+` FROM public.regional_contacts
		WHERE id = $1 AND ($2::boolean OR region_id = ANY($3::uuid[])) FOR UPDATE`, id, scope.global, scope.regions))
}

func replayContact(
	ctx context.Context, tx pgx.Tx, scope directoryScope, operation string, id pgtype.UUID, contact staffContactRow,
) (staffContact, error) {
	if operation == "create_contact" {
		var err error
		contact, err = readStaffContact(ctx, tx, scope, id)
		if err != nil {
			return contact.staffContact, err
		}
	}
	if contact.removed != (operation == "remove_contact") {
		return staffContact{}, errStaffNotFound
	}
	return contact.staffContact, nil
}

func saveStaffContact(ctx context.Context, tx pgx.Tx, current staffContactRow, command contactCommand) (staffContactRow, error) {
	contact := current
	if command.Category != nil {
		contact.Category = *command.Category
	}
	if command.Capabilities != nil {
		contact.Capabilities = *command.Capabilities
	}
	if command.Hours != nil {
		contact.Hours = *command.Hours
	}
	for dst, field := range map[**string]optionalContactText{
		&contact.OrganizationName: command.OrganizationName,
		&contact.individualName:   command.Name,
		&contact.Phone:            command.Phone,
		&contact.URL:              command.URL,
	} {
		if field.Present {
			*dst = field.Value
		}
	}
	if command.VerifiedAt != nil {
		contact.VerifiedAt = command.VerifiedAt.Time
	}
	if command.ExpiresAt != nil {
		contact.ExpiresAt = command.ExpiresAt.Time
	}
	if (contact.individualName == nil && contact.OrganizationName == nil) || (contact.Phone == nil && contact.URL == nil) ||
		!contact.ExpiresAt.After(contact.VerifiedAt) {
		return contact, errInvalidInput
	}
	verificationChanged := !contact.VerifiedAt.Equal(current.VerifiedAt) || !contact.ExpiresAt.Equal(current.ExpiresAt)
	if current.ID.Valid && (contactDetailsChanged(current, contact) || verificationChanged) &&
		(!contact.VerifiedAt.After(current.VerifiedAt) || command.ExpiresAt == nil) {
		return contact, errInvalidInput
	}
	var now time.Time
	if err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
		return contact, err
	}
	if contact.VerifiedAt.After(now) {
		return contact, errInvalidInput
	}
	contact.IsDemo = contact.IsDemo || demoContactName(contact.individualName) || demoContactName(contact.OrganizationName)
	if !contact.ID.Valid {
		return scanStaffContact(tx.QueryRow(ctx, `
			INSERT INTO public.regional_contacts
				(region_id, category, capabilities, organization_name, name, phone, url, hours, verified_at, expires_at, is_demo)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING `+staffContactColumns,
			contact.RegionID, contact.Category, contact.Capabilities, contact.OrganizationName, contact.individualName,
			contact.Phone, contact.URL, contact.Hours, contact.VerifiedAt, contact.ExpiresAt, contact.IsDemo))
	}
	return scanStaffContact(tx.QueryRow(ctx, `
		UPDATE public.regional_contacts
		SET category = $2, capabilities = $3, organization_name = $4, name = $5, phone = $6, url = $7,
			hours = $8, verified_at = $9, expires_at = $10, is_demo = $11
		WHERE id = $1 RETURNING `+staffContactColumns, contact.ID, contact.Category, contact.Capabilities,
		contact.OrganizationName, contact.individualName, contact.Phone, contact.URL, contact.Hours,
		contact.VerifiedAt, contact.ExpiresAt, contact.IsDemo))
}

func contactDetailsChanged(before, after staffContactRow) bool {
	return before.Category != after.Category || !slices.Equal(before.Capabilities, after.Capabilities) ||
		!slices.Equal(before.Hours, after.Hours) || !equalContactText(before.OrganizationName, after.OrganizationName) ||
		!equalContactText(before.individualName, after.individualName) || !equalContactText(before.Phone, after.Phone) ||
		!equalContactText(before.URL, after.URL)
}

func equalContactText(a, b *string) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}

func demoContactName(name *string) bool {
	return name != nil && strings.HasPrefix(strings.ToUpper(*name), "DEMO")
}

func removeStaffContact(ctx context.Context, tx pgx.Tx, id pgtype.UUID) error {
	_, err := tx.Exec(ctx, `
		UPDATE public.regional_contacts
		SET removed_at = statement_timestamp(), name = NULL, organization_name = NULL, phone = NULL, url = NULL,
			capabilities = '{}'::text[], hours = '[]'::jsonb
		WHERE id = $1`, id)
	return err
}
