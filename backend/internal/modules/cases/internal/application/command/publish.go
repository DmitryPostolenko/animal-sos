package command

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// Keep these normalized field names stable for durable create-v1 digests.
type Create struct {
	ClientRequestID  value.ID  `json:"client_request_id"`
	AnimalType       string    `json:"animal_type"`
	Situation        string    `json:"situation"`
	Observations     []string  `json:"observations"`
	Urgency          string    `json:"urgency"`
	ObservedAt       time.Time `json:"observed_at"`
	Location         Location  `json:"location"`
	PrivateLandmark  *string   `json:"private_landmark"`
	Description      *string   `json:"description"`
	ReporterIsNearby bool      `json:"reporter_is_nearby"`
	RelatedCaseID    value.ID  `json:"related_case_id"`
	UGCRulesVersion  string    `json:"ugc_rules_version"`
}

type Location struct {
	geo.Point
	Source    string   `json:"source"`
	AccuracyM *float64 `json:"accuracy_m"`
}

func omitsPublicPoint(visibility, animalType string) bool {
	return visibility != "listed" || animalType == "bird" || animalType == "wild_mammal" || animalType == "reptile"
}

type PublicationStore interface {
	ActorStore
	ParticipantReader
	Coverage
	Creation(context.Context, ReceiptKey) (*Receipt, error)
	Draft(context.Context, value.ID, value.ID) (*Receipt, error)
	Acceptances(context.Context, value.ID, string, string) (bool, error)
	RelatedVisible(context.Context, value.ID, value.ID) (bool, error)
	Publications(context.Context, value.ID, time.Time) (int64, time.Time, error)
	Publish(context.Context, Publication) (value.ID, error)
	SaveCreation(context.Context, ReceiptKey, Receipt, time.Time) error
}

type Publication struct {
	Command                     Create
	At                          time.Time
	Author, Region              value.ID
	Visibility, EventVisibility string
	PublicPoint                 *geo.Point
	Digest                      []byte
}

type Publish struct {
	Work   application.Work[PublicationStore]
	Policy Policy
	Digest application.Digest
}

func (s Publish) Execute(ctx context.Context, credentials identity.Credentials, cmd Create, key string) (model.ParticipantCase, error) {
	payload, err := json.Marshal(cmd)
	if err != nil {
		return model.ParticipantCase{}, err
	}
	return application.Execute(ctx, s.Work, credentials, true, func(ctx context.Context, r PublicationStore, author value.ID) (model.ParticipantCase, error) {
		at, err := r.Clock(ctx)
		if err != nil {
			return model.ParticipantCase{}, err
		}
		k := ReceiptKey{Actor: author, Key: s.Digest("case-create-http-key-v1", []byte(key)), At: at}
		id, err := s.resolve(ctx, r, k, cmd, payload)
		if err != nil {
			return model.ParticipantCase{}, err
		}
		return r.Participant(ctx, id, author, value.ID{})
	})
}

func (s Publish) resolve(ctx context.Context, r PublicationStore, k ReceiptKey, cmd Create, payload []byte) (value.ID, error) {
	digest := s.Digest("case-create-http-command-v1", payload)
	replay, err := r.Creation(ctx, k)
	if err != nil {
		return value.ID{}, err
	}
	if replay != nil {
		if !hmac.Equal(replay.Digest, digest) {
			return value.ID{}, contract.ErrKeyReused
		}
		return replay.CaseID, nil
	}
	draft, err := r.Draft(ctx, k.Actor, cmd.ClientRequestID)
	if err != nil {
		return value.ID{}, err
	}
	draftDigest := s.Digest("case-create-draft-command-v1", payload)
	var id value.ID
	if draft != nil {
		if !hmac.Equal(draft.Digest, draftDigest) {
			return id, contract.ErrDraftReused
		}
		id = draft.CaseID
	} else {
		id, err = s.insert(ctx, r, k, cmd, draftDigest)
		if err != nil {
			return value.ID{}, err
		}
	}
	return id, r.SaveCreation(ctx, k, Receipt{CaseID: id, Digest: digest}, k.At.Add(requestTTL))
}

func (s Publish) insert(ctx context.Context, r PublicationStore, k ReceiptKey, cmd Create, digest []byte) (value.ID, error) {
	if !s.Policy.ReportsEnabled {
		return value.ID{}, contract.ErrReadOnly
	}
	if cmd.UGCRulesVersion != s.Policy.UGCRulesVersion {
		return value.ID{}, contract.ErrDocumentsChanged
	}
	accepted, err := r.Acceptances(ctx, k.Actor, s.Policy.TermsVersion, s.Policy.PrivacyVersion)
	if err != nil {
		return value.ID{}, err
	}
	if !accepted {
		return value.ID{}, contract.ErrDocumentsChanged
	}
	if cmd.ObservedAt.After(k.At.Add(5 * time.Minute)) {
		return value.ID{}, contract.ErrInvalid
	}
	region, err := r.Coverage().Region(ctx, cmd.Location.Point, value.ID{})
	if errors.Is(err, geo.ErrOutsideCoverage) {
		return value.ID{}, contract.ErrOutsideCoverage
	}
	if err != nil {
		return value.ID{}, err
	}
	if cmd.RelatedCaseID.Valid {
		ok, err := r.RelatedVisible(ctx, k.Actor, cmd.RelatedCaseID)
		if err != nil {
			return value.ID{}, err
		}
		if !ok {
			return value.ID{}, contract.ErrNotFound
		}
	}
	count, oldest, err := r.Publications(ctx, k.Actor, k.At.Add(-time.Hour))
	if err != nil {
		return value.ID{}, err
	}
	if count >= contract.PublicationLimit {
		remaining := oldest.Add(time.Hour).Sub(k.At)
		return value.ID{}, &contract.Failure{Code: "RATE_LIMITED", RetryAfter: max(1, int((remaining+time.Second-1)/time.Second))}
	}
	visibility, event := "listed", "public"
	if cmd.Situation == "suspected_cruelty" {
		visibility, event = "restricted", "participant"
	}
	point, err := r.Coverage().PublicPoint(ctx, region, cmd.Location.Point, omitsPublicPoint(visibility, cmd.AnimalType))
	if err != nil {
		return value.ID{}, err
	}
	return r.Publish(ctx, Publication{Command: cmd, At: k.At, Author: k.Actor, Region: region, Visibility: visibility, EventVisibility: event, PublicPoint: point, Digest: digest})
}
