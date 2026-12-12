package command

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Patch struct {
	AnimalType       *string       `json:"animal_type,omitempty"`
	Situation        *string       `json:"situation,omitempty"`
	Observations     *[]string     `json:"observations,omitempty"`
	Urgency          *string       `json:"urgency,omitempty"`
	ObservedAt       *time.Time    `json:"observed_at,omitempty"`
	Location         *Location     `json:"location,omitempty"`
	PrivateLandmark  *PatchText    `json:"private_landmark,omitempty"`
	Description      *PatchText    `json:"description,omitempty"`
	ReporterIsNearby *bool         `json:"reporter_is_nearby,omitempty"`
	ContactSharing   *ContactPatch `json:"contact_sharing,omitempty"`
}

// A nil PatchText leaves the value unchanged. A nil Value clears it.
type PatchText struct {
	Value *string `json:"value"`
}

type ContactPatch struct {
	Phone             *string  `json:"phone"`
	ShareWithAssignee bool     `json:"share_with_assignee"`
	AssignmentID      value.ID `json:"assignment_id"`
}

// Expected carries the decoded version. Report malformed input only after
// establishing access to avoid disclosing whether a private case exists.
type Expected struct {
	Version int64
	Err     error
}

type EditStore interface {
	ActorStore
	ParticipantReader
	Coverage
	ReporterCase(context.Context, value.ID, value.ID) (Editable, error)
	UpdateReceipt(context.Context, ReceiptKey) (*Receipt, error)
	SaveUpdate(context.Context, ReceiptKey, Receipt, time.Time) error
	PatchAssignment(context.Context, value.ID) (ContactGrant, error)
	PatchPoint(context.Context, value.ID) (geo.Point, error)
	UpdateLocation(context.Context, value.ID, PointChange, time.Time) error
	UpdateCase(context.Context, value.ID, Editable, bool, time.Time) error
	StillEligible(context.Context, value.ID, value.ID) (bool, error)
	SetSharing(context.Context, value.ID, bool) error
	UpdateDetails(context.Context, value.ID, Patch) error
	RecordEdit(context.Context, EditEvent) error
}

type ContactGrant struct{ ID, ResponderID value.ID }
type Editable struct {
	RegionID                                           value.ID
	Status, Visibility, AnimalType, Situation, Urgency string
	Version                                            int64
	Observations                                       []string
	ObservedAt                                         time.Time
}

type PointChange struct {
	Location                   *Location
	Landmark                   *PatchText
	Reproject, ClearPublicArea bool
	Public                     *geo.Point
}

type EditEvent struct {
	ID, Author, Assignment value.ID
	At                     time.Time
	Type, Notice           string
	Dispatch               bool
}

type Edit struct {
	Work           application.Work[EditStore]
	Digest         application.Digest
	ReportsEnabled bool
}

func (s Edit) Execute(ctx context.Context, credentials identity.Credentials, expected Expected, id value.ID, patch Patch, key string) (model.ParticipantCase, error) {
	return application.Execute(ctx, s.Work, credentials, true, func(ctx context.Context, r EditStore, author value.ID) (model.ParticipantCase, error) {
		current, err := r.ReporterCase(ctx, id, author)
		if err != nil {
			return model.ParticipantCase{}, err
		}
		if expected.Err != nil {
			return model.ParticipantCase{}, expected.Err
		}
		at, err := r.Clock(ctx)
		if err != nil {
			return model.ParticipantCase{}, err
		}
		k := ReceiptKey{Actor: author, Key: s.Digest("case-update-http-key-v1", []byte(key)), At: at}
		if err = s.resolve(ctx, r, id, current, k, expected.Version, patch); err != nil {
			return model.ParticipantCase{}, err
		}
		return r.Participant(ctx, id, author, value.ID{})
	})
}

func (s Edit) resolve(ctx context.Context, r EditStore, id value.ID, current Editable, k ReceiptKey, version int64, patch Patch) error {
	payload, err := json.Marshal(struct {
		CaseID  value.ID `json:"case_id"`
		Version int64    `json:"version"`
		Patch   Patch    `json:"patch"`
	}{id, version, patch})
	if err != nil {
		return err
	}
	digest := s.Digest("case-update-http-command-v1", payload)
	replay, err := r.UpdateReceipt(ctx, k)
	if err != nil {
		return err
	}
	if replay != nil {
		if replay.CaseID != id || !hmac.Equal(replay.Digest, digest) {
			return contract.ErrKeyReused
		}
		return nil
	}
	if err = s.validate(current, version, patch, k.At); err != nil {
		return err
	}
	if err = applyEdit(ctx, r, id, k.Actor, current, patch, k.At); err != nil {
		return err
	}
	return r.SaveUpdate(ctx, k, Receipt{CaseID: id, Digest: digest}, k.At.Add(requestTTL))
}

func (s Edit) validate(current Editable, version int64, patch Patch, now time.Time) error {
	if version != current.Version {
		return contract.ErrVersionConflict
	}
	if !s.ReportsEnabled {
		return contract.ErrReadOnly
	}
	switch current.Status {
	case "open", "accepted", "in_progress":
	default:
		return contract.ErrTransition
	}
	if version == contract.MaxVersion {
		return contract.ErrTransition
	}
	if current.Status != "open" {
		return nil
	}
	if patch.ContactSharing != nil && patch.ContactSharing.ShareWithAssignee {
		return contract.ErrAssignmentChanged
	}
	if patch.ObservedAt != nil && patch.ObservedAt.After(now.Add(5*time.Minute)) {
		return contract.ErrInvalid
	}
	return nil
}
