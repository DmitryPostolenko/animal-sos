package application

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

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type ContactCommand struct {
	ID               value.ID            `json:"-"`
	RegionID         string              `json:"region_id"`
	Category         *string             `json:"category"`
	Capabilities     *[]string           `json:"capabilities"`
	OrganizationName OptionalContactText `json:"organization_name"`
	Name             OptionalContactText `json:"name"`
	Phone            OptionalContactText `json:"phone"`
	URL              OptionalContactText `json:"url"`
	Hours            *geo.Hours          `json:"hours"`
	VerifiedAt       *contactTime        `json:"verified_at"`
	ExpiresAt        *contactTime        `json:"expires_at"`
	Reason           string              `json:"reason"`
	Confirm          bool                `json:"confirm"`
}

type OptionalContactText struct {
	Present bool
	Value   *string
}

func (p *OptionalContactText) UnmarshalJSON(data []byte) error {
	p.Present = true
	return json.Unmarshal(data, &p.Value)
}

type contactTime struct{ time.Time }

func (t *contactTime) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	if !strings.HasSuffix(value, "Z") || strings.ContainsRune(value, ',') {
		return ErrInvalidInput
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	t.Time = parsed.Truncate(time.Microsecond)
	return err
}

var (
	FormattedPhone = regexp.MustCompile(`^\+[0-9() .-]{6,39}$`)
	E164Phone      = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)
	PhoneSpacing   = strings.NewReplacer("(", "", ")", "", " ", "", ".", "", "-", "")
)

func ValidContactCapabilities(capabilities []string) bool {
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
	ctx context.Context, tx DirectoryStore, scope directoryScope, filters directoryFilters, after value.ID, limit int,
) ([]geo.StaffContact, error) {
	return tx.Geo().ContactPage(ctx, geo.StaffContactPageParams{
		GlobalScope: scope.global,
		Regions:     scope.regions,
		RegionID:    filters.RegionID,
		Category:    filters.Category,
		Status:      filters.Status,
		After:       after,
		Limit:       limit,
	})
}

func ValidContactURL(value string) bool {
	if len(value) > 2048 || !strings.HasPrefix(value, "https://") || strings.ContainsAny(value, "?#") ||
		strings.ContainsFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return false
	}
	u, err := url.Parse(value)
	return err == nil && u.Hostname() != "" && u.User == nil
}

func resolveContactCommand(
	ctx context.Context, tx DirectoryStore, actor Principal, scope directoryScope, operation string, command ContactCommand,
) (geo.ContactRecord, error) {
	if operation == "create_contact" {
		var contact geo.ContactRecord
		region := ParseID(command.RegionID)
		if !scope.allows(region) {
			return contact, denyDirectory(ctx, tx, actor, "contact", "Contact region outside staff scope", errAccessDenied)
		}
		checkContactRegionValue, err := tx.Geo().CheckContactRegion(ctx, region)
		contact.RegionID = checkContactRegionValue
		if errors.Is(err, value.ErrMissing) {
			err = ErrStaffNotFound
		}
		return contact, err
	}

	contact, err := readStaffContact(ctx, tx, scope, command.ID)
	if errors.Is(err, ErrStaffNotFound) || (err == nil && contact.Removed && operation != "remove_contact") {
		return contact, denyDirectory(ctx, tx, actor, "contact", "Contact unavailable in current staff scope", ErrStaffNotFound)
	}
	if err != nil {
		return contact, err
	}
	if operation == "remove_contact" {
		err = requireDirectoryStepUp(ctx, tx, actor, "contact")
	}
	return contact, err
}

func readStaffContact(ctx context.Context, tx DirectoryStore, scope directoryScope, id value.ID) (geo.ContactRecord, error) {
	row, err := tx.Geo().LockContact(ctx, id, scope.global, scope.regions)
	if errors.Is(err, value.ErrMissing) {
		return row, ErrStaffNotFound
	}
	return row, err
}

func replayContact(
	ctx context.Context, tx DirectoryStore, scope directoryScope, operation string, id value.ID, contact geo.ContactRecord,
) (geo.StaffContact, error) {
	if operation == "create_contact" {
		var err error
		contact, err = readStaffContact(ctx, tx, scope, id)
		if err != nil {
			return contact.StaffContact, err
		}
	}
	if contact.Removed != (operation == "remove_contact") {
		return geo.StaffContact{}, ErrStaffNotFound
	}
	return contact.StaffContact, nil
}

func saveStaffContact(ctx context.Context, tx DirectoryStore, current geo.ContactRecord, command ContactCommand) (geo.ContactRecord, error) {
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
	for dst, field := range map[**string]OptionalContactText{
		&contact.OrganizationName: command.OrganizationName,
		&contact.IndividualName:   command.Name,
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
	if (contact.IndividualName == nil && contact.OrganizationName == nil) || (contact.Phone == nil && contact.URL == nil) ||
		!contact.ExpiresAt.After(contact.VerifiedAt) {
		return contact, ErrInvalidInput
	}
	verificationChanged := !contact.VerifiedAt.Equal(current.VerifiedAt) || !contact.ExpiresAt.Equal(current.ExpiresAt)
	if current.ID.Valid && (contactDetailsChanged(current, contact) || verificationChanged) &&
		(!contact.VerifiedAt.After(current.VerifiedAt) || command.ExpiresAt == nil) {
		return contact, ErrInvalidInput
	}
	now, err := tx.Geo().ContactTime(ctx)
	if err != nil {
		return contact, err
	}
	if contact.VerifiedAt.After(now) {
		return contact, ErrInvalidInput
	}
	contact.IsDemo = contact.IsDemo || demoContactName(contact.IndividualName) || demoContactName(contact.OrganizationName)
	if !contact.ID.Valid {
		return tx.Geo().InsertContact(ctx, geo.StaffInsertContactParams{
			RegionID:         contact.RegionID,
			Category:         contact.Category,
			Capabilities:     contact.Capabilities,
			OrganizationName: contact.OrganizationName,
			IndividualName:   contact.IndividualName,
			Phone:            contact.Phone,
			URL:              contact.URL,
			Hours:            contact.Hours,
			VerifiedAt:       contact.VerifiedAt,
			ExpiresAt:        contact.ExpiresAt,
			IsDemo:           contact.IsDemo,
		})
	}
	return tx.Geo().UpdateContact(ctx, geo.StaffUpdateContactParams{
		ID:               contact.ID,
		Category:         contact.Category,
		Capabilities:     contact.Capabilities,
		OrganizationName: contact.OrganizationName,
		IndividualName:   contact.IndividualName,
		Phone:            contact.Phone,
		URL:              contact.URL,
		Hours:            contact.Hours,
		VerifiedAt:       contact.VerifiedAt,
		ExpiresAt:        contact.ExpiresAt,
		IsDemo:           contact.IsDemo,
	})
}

func contactDetailsChanged(before, after geo.ContactRecord) bool {
	return before.Category != after.Category || !slices.Equal(before.Capabilities, after.Capabilities) ||
		!slices.Equal(before.Hours, after.Hours) || !equalContactText(before.OrganizationName, after.OrganizationName) ||
		!equalContactText(before.IndividualName, after.IndividualName) || !equalContactText(before.Phone, after.Phone) ||
		!equalContactText(before.URL, after.URL)
}

func equalContactText(a, b *string) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}

func demoContactName(name *string) bool {
	return name != nil && strings.HasPrefix(strings.ToUpper(*name), "DEMO")
}

func removeStaffContact(ctx context.Context, tx DirectoryStore, id value.ID) error {
	return tx.Geo().RemoveContact(ctx, id)
}

func (s Directory) SaveContact(
	ctx context.Context,
	credentials Credentials,
	operation string,
	command ContactCommand,
	request Request,
) (geo.StaffContact, error) {
	var result geo.StaffContact
	err := s.Work(ctx, func(ctx context.Context, tx DirectoryStore) error {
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
		if contact.Removed {
			return ErrStaffNotFound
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
		result = contact.StaffContact
		return request.record(ctx, tx, result.ID, auditEntry{
			ActorID: actor.AccountID, Action: "change_config", TargetType: "contact",
			TargetID: result.ID, RegionID: result.RegionID, Reason: reason,
		})
	})
	return result, err
}

func (s Directory) ListContacts(ctx context.Context, c Credentials, query string) (directoryPage[geo.StaffContact], error) {
	filters, limit, cursor, err := ParseDirectoryQuery(query, "contact")
	if err != nil {
		return directoryPage[geo.StaffContact]{}, err
	}
	return loadDirectory(ctx, s.Access, s.Work, c, filters, "contact", cursor, readStaffContactPage, limit, func(v geo.StaffContact) value.ID { return v.ID })
}
