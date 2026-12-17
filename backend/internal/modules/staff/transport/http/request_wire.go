package transport

import (
	"encoding/json"
	"strings"
	"time"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// These are the existing wire fields. Some also form the normalized
// representation used by the directory receipt digest; preserve their order.
type staffCaseCommand struct {
	Version       int64  `json:"-"`
	Reason        string `json:"reason"`
	ResponderID   string `json:"responder_id"`
	Replace       bool   `json:"replace_active_assignment"`
	Event         string `json:"event"`
	Outcome       string `json:"outcome"`
	Note          string `json:"outcome_note"`
	CancelReason  string `json:"cancel_reason"`
	TargetID      string `json:"target_case_id"`
	TargetVersion int64  `json:"target_version"`
}

type staffCaseMessagesRequest struct {
	Reason      string  `json:"reason"`
	AfterCursor *string `json:"after_cursor"`
	Limit       int     `json:"limit"`
}

type contactCommand struct {
	ID               value.ID            `json:"-"`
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

type deletionCommand struct {
	Confirm bool   `json:"confirm"`
	Reason  string `json:"reason"`
	Version int64  `json:"-"`
}

type requestMediaAccessInput struct {
	Rendition    string `json:"rendition"`
	Reason       string `json:"reason"`
	Acknowledged *bool  `json:"acknowledge_warning"`
}

type changeModerationUserStatusInput struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

type warnModerationUserInput struct {
	Key    string `json:"message_key"`
	Reason string `json:"reason"`
}

type moderateCaseInput struct {
	Action  string `json:"action"`
	Reason  string `json:"reason"`
	Version int64  `json:"version"`
}

type decideMediaInput struct {
	Moderation  string `json:"moderation_state"`
	Sensitivity string `json:"sensitivity"`
	Reason      string `json:"reason"`
}

type moderateMessageInput struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}

type regionCommand struct {
	ID                  value.ID     `json:"-"`
	Name                *string      `json:"name"`
	Polygon             *geo.Polygon `json:"polygon"`
	Enabled             *bool        `json:"enabled"`
	Timezone            *string      `json:"timezone"`
	OperatorHours       *geo.Hours   `json:"operator_hours"`
	Locale              *string      `json:"locale"`
	PublicGridM         *int         `json:"public_grid_m"`
	ResponderRadiusMaxM *int         `json:"responder_radius_max_m"`
	Reason              string       `json:"reason"`
}

type reportInput struct {
	Action string `json:"action"`
	Key    string `json:"message_key"`
	Reason string `json:"reason"`
}

type responderReviewCommand struct {
	Outcome               string   `json:"outcome"`
	Reason                string   `json:"reason"`
	ApprovedCapabilities  []string `json:"approved_capabilities"`
	ApprovedAreaRequestID *string  `json:"approved_area_request_id"`
}

type optionalContactText application.OptionalContactText

func (p *optionalContactText) UnmarshalJSON(data []byte) error {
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
		return application.ErrInvalidInput
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	t.Time = parsed.Truncate(time.Microsecond)
	return err
}

func (c contactCommand) command() application.ContactCommand {
	out := application.ContactCommand{
		ID: c.ID, RegionID: c.RegionID, Category: c.Category, Capabilities: c.Capabilities,
		OrganizationName: application.OptionalContactText(c.OrganizationName), Name: application.OptionalContactText(c.Name),
		Phone: application.OptionalContactText(c.Phone), URL: application.OptionalContactText(c.URL),
		Hours: c.Hours, Reason: c.Reason, Confirm: c.Confirm,
	}
	if c.VerifiedAt != nil {
		out.VerifiedAt = &c.VerifiedAt.Time
	}
	if c.ExpiresAt != nil {
		out.ExpiresAt = &c.ExpiresAt.Time
	}
	return out
}
