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

func (c ContactCommand) geoChange() geo.ContactChange {
	change := geo.ContactChange{
		Category: c.Category, Capabilities: c.Capabilities, Hours: c.Hours,
		OrganizationName: geo.ContactTextChange(c.OrganizationName),
		IndividualName:   geo.ContactTextChange(c.Name),
		Phone:            geo.ContactTextChange(c.Phone),
		URL:              geo.ContactTextChange(c.URL),
	}
	if c.VerifiedAt != nil {
		change.VerifiedAt = &c.VerifiedAt.Time
	}
	if c.ExpiresAt != nil {
		change.ExpiresAt = &c.ExpiresAt.Time
	}
	return change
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
			contact, err = tx.Geo().SaveContact(ctx, contact, command.geoChange())
			if errors.Is(err, geo.ErrInvalidContactChange) {
				return ErrInvalidInput
			}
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
