package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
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

func readStaffContactPage(
	ctx context.Context, tx pgx.Tx, scope directoryScope, filters directoryFilters, after pgtype.UUID, limit int,
) ([]staffContact, error) {
	rows, err := postgres.ContactPage(ctx, tx, postgres.ContactPageParams{
		GlobalScope: scope.global,
		Regions:     scope.regions,
		RegionID:    filters.RegionID,
		Category:    filters.Category,
		Status:      filters.Status,
		After:       after,
		Limit:       limit,
	})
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

func validContactURL(value string) bool {
	if len(value) > 2048 || !strings.HasPrefix(value, "https://") || strings.ContainsAny(value, "?#") ||
		strings.ContainsFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return false
	}
	u, err := url.Parse(value)
	return err == nil && u.Hostname() != "" && u.User == nil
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
		err := postgres.CheckContactRegion(ctx, tx, region).Scan(&contact.RegionID)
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
	return scanStaffContact(postgres.LockContact(ctx, tx, id, scope.global, scope.regions))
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
	if err := postgres.ContactTime(ctx, tx).Scan(&now); err != nil {
		return contact, err
	}
	if contact.VerifiedAt.After(now) {
		return contact, errInvalidInput
	}
	contact.IsDemo = contact.IsDemo || demoContactName(contact.individualName) || demoContactName(contact.OrganizationName)
	if !contact.ID.Valid {
		return scanStaffContact(postgres.InsertContact(ctx, tx, postgres.InsertContactParams{
			RegionID:         contact.RegionID,
			Category:         contact.Category,
			Capabilities:     contact.Capabilities,
			OrganizationName: contact.OrganizationName,
			IndividualName:   contact.individualName,
			Phone:            contact.Phone,
			URL:              contact.URL,
			Hours:            contact.Hours,
			VerifiedAt:       contact.VerifiedAt,
			ExpiresAt:        contact.ExpiresAt,
			IsDemo:           contact.IsDemo,
		}))
	}
	return scanStaffContact(postgres.UpdateContact(ctx, tx, postgres.UpdateContactParams{
		ID:               contact.ID,
		Category:         contact.Category,
		Capabilities:     contact.Capabilities,
		OrganizationName: contact.OrganizationName,
		IndividualName:   contact.individualName,
		Phone:            contact.Phone,
		URL:              contact.URL,
		Hours:            contact.Hours,
		VerifiedAt:       contact.VerifiedAt,
		ExpiresAt:        contact.ExpiresAt,
		IsDemo:           contact.IsDemo,
	}))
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
	_, err := postgres.RemoveContact(ctx, tx, id)
	return err
}

func (s *Service) saveContact(
	ctx context.Context,
	credentials staffCredentials,
	operation string,
	command contactCommand,
	request directoryRequest,
) (staffContact, error) {
	var result staffContact
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(ctx, credentials, tx, true)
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
	return result, err
}
