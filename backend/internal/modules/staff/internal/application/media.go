package application

import (
	"context"
	"errors"
	"time"

	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var errStaffMediaRate = &Failure{Code: "RATE_LIMITED", RetryAfter: 60}

type staffMediaTarget struct {
	regionID    value.ID
	objectKey   string
	ContentType string
	byteLimit   int64
	ExpiresAt   time.Time
}

func readStaffMediaTarget(ctx context.Context, tx MediaStore, actor Principal, id value.ID, rendition string) (staffMediaTarget, error) {
	scope := scopeDirectory(actor.Roles)
	var target staffMediaTarget
	mediaTargetRow, err := tx.MediaTarget(ctx, MediaTargetParams{
		ID:          id,
		Rendition:   rendition,
		GlobalScope: scope.global,
		Regions:     scope.regions,
		ExpiresAt:   actor.ExpiresAt,
	})
	target.regionID = mediaTargetRow.RegionID
	target.objectKey = mediaTargetRow.ObjectKey
	target.ContentType = mediaTargetRow.ContentType
	target.byteLimit = mediaTargetRow.ByteLimit
	target.ExpiresAt = mediaTargetRow.ExpiresAt
	return target, err
}

func staffMediaDenial(ctx context.Context, tx AuditorStore, actor Principal, id value.ID, err error) error {
	if !errors.Is(err, value.ErrMissing) {
		return err
	}
	if err := insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, Action: "deny_access",
		TargetType: "media", Reason: "Staff media access unavailable in current scope"}); err != nil {
		return err
	}
	return ErrStaffNotFound
}

type RequestMediaAccessInput struct {
	Rendition    string `json:"rendition"`
	Reason       string `json:"reason"`
	Acknowledged *bool  `json:"acknowledge_warning"`
}

func (s Media) GrantMediaAccess(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
	body RequestMediaAccessInput,
	token string,
	reason string,
) (staffMediaTarget, error) {
	var target staffMediaTarget
	err := s.Work(ctx, func(ctx context.Context, tx MediaStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, true)
		if err != nil {
			return err
		}
		if err = requireDirectoryStepUp(ctx, tx, actor, "media"); err != nil {
			return err
		}
		target, err = readStaffMediaTarget(ctx, tx, actor, id, body.Rendition)
		if err != nil {
			return staffMediaDenial(ctx, tx, actor, id, err)
		}
		var recent int
		recent, err = tx.CountMediaGrants(ctx, actor.ID)
		if err != nil {
			return err
		}
		if recent >= 20 {
			return errStaffMediaRate
		}
		err = tx.InsertMediaGrant(ctx, InsertMediaGrantParams{
			GrantDigest: s.Digest("staff-media-grant", []byte(token)),
			ID:          actor.ID,
			MediaID:     id,
			Rendition:   body.Rendition,
			Reason:      reason,
			ExpiresAt:   target.ExpiresAt,
		})
		if err != nil {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: target.regionID,
			Action: "grant_media_access", TargetType: "media", Reason: reason})
	})
	return target, err
}

func (s Media) consumeMediaGrant(
	ctx context.Context,
	credentials Credentials,
	digest []byte,
	id value.ID,
) (string, string, staffMediaTarget, error) {
	var rendition string
	var reason string
	var target staffMediaTarget
	err := s.Work(ctx, func(ctx context.Context, tx MediaStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, false)
		if err != nil {
			return err
		}
		mediaGrantRow, err := tx.MediaGrant(ctx, digest, actor.ID, id)
		rendition = mediaGrantRow.Rendition
		reason = mediaGrantRow.Reason
		if err != nil {
			return staffMediaDenial(ctx, tx, actor, id, err)
		}
		target, err = readStaffMediaTarget(ctx, tx, actor, id, rendition)
		if err != nil {
			return staffMediaDenial(ctx, tx, actor, id, err)
		}
		if rendition == "original" {
			if err = requireDirectoryStepUp(ctx, tx, actor, "media"); err != nil {
				return err
			}
		}
		err = tx.ConsumeGrant(ctx, digest)
		return err
	})
	return rendition, reason, target, err
}

func (s Media) auditMediaStream(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
	rendition string,
	digest []byte,
	target staffMediaTarget,
	reason string,
) error {

	return s.Work(ctx, func(ctx context.Context, tx MediaStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, false)
		if err != nil {
			return err
		}
		current, err := readStaffMediaTarget(ctx, tx, actor, id, rendition)
		if err != nil {
			return staffMediaDenial(ctx, tx, actor, id, err)
		}
		if rendition == "original" {
			if err = requireDirectoryStepUp(ctx, tx, actor, "media"); err != nil {
				return err
			}
		}
		var live bool
		live, err = tx.VerifyGrant(ctx, digest, actor.ID, id)
		if err != nil {
			return err
		}
		if current.objectKey != target.objectKey || !live {
			return staffMediaDenial(ctx, tx, actor, id, value.ErrMissing)
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: current.regionID,
			Action: "read_private", TargetType: "media", Reason: reason})
	})
}

func (s Media) Stream(ctx context.Context, credentials Credentials, id value.ID, token string) ([]byte, string, error) {
	digest := s.Digest("staff-media-grant", []byte(token))
	rendition, reason, target, err := s.consumeMediaGrant(ctx, credentials, digest, id)
	if err != nil {
		return nil, "", err
	}
	data, err := s.Reader.Read(ctx, target.objectKey, target.byteLimit)
	if errors.Is(err, media.ErrObjectMissing) || (err == nil && (len(data) == 0 || (rendition == "original" && int64(len(data)) != target.byteLimit))) {
		return nil, "", ErrStaffNotFound
	}
	if err != nil {
		return nil, "", err
	}
	if err = s.auditMediaStream(ctx, credentials, id, rendition, digest, target, reason); err != nil {
		return nil, "", err
	}
	return data, target.ContentType, nil
}
