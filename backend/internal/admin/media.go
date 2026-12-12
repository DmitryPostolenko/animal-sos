package admin

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var errStaffMediaRate = &staffProblem{status: http.StatusTooManyRequests, code: "RATE_LIMITED", retryAfter: 60}

type staffMediaTarget struct {
	regionID    pgtype.UUID
	objectKey   string
	contentType string
	byteLimit   int64
	expiresAt   time.Time
}

func readStaffMediaTarget(ctx context.Context, tx pgx.Tx, actor staffPrincipal, id pgtype.UUID, rendition string) (staffMediaTarget, error) {
	scope := scopeDirectory(actor.Roles)
	var target staffMediaTarget
	err := postgres.MediaTarget(ctx, tx, postgres.MediaTargetParams{
		ID:          id,
		Rendition:   rendition,
		GlobalScope: scope.global,
		Regions:     scope.regions,
		ExpiresAt:   actor.ExpiresAt,
	}).Scan(
		&target.regionID, &target.objectKey, &target.contentType, &target.byteLimit, &target.expiresAt)
	return target, err
}

func staffMediaDenial(ctx context.Context, tx pgx.Tx, actor staffPrincipal, id pgtype.UUID, err error) error {
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err := insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, Action: "deny_access",
		TargetType: "media", Reason: "Staff media access unavailable in current scope"}); err != nil {
		return err
	}
	return errStaffNotFound
}

type requestMediaAccessInput struct {
	Rendition    string `json:"rendition"`
	Reason       string `json:"reason"`
	Acknowledged *bool  `json:"acknowledge_warning"`
}

func (s *Service) grantMediaAccess(
	ctx context.Context,
	credentials staffCredentials,
	id pgtype.UUID,
	body requestMediaAccessInput,
	token string,
	reason string,
) (staffMediaTarget, error) {
	var target staffMediaTarget
	err := s.tx(ctx, func(tx pgx.Tx) error {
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
		err = postgres.CountMediaGrants(ctx, tx, actor.ID).Scan(&recent)
		if err != nil {
			return err
		}
		if recent >= 20 {
			return errStaffMediaRate
		}
		_, err = postgres.InsertMediaGrant(ctx, tx, postgres.InsertMediaGrantParams{
			GrantDigest: s.staffDigest("staff-media-grant", []byte(token)),
			ID:          actor.ID,
			MediaID:     id,
			Rendition:   body.Rendition,
			Reason:      reason,
			ExpiresAt:   target.expiresAt,
		})
		if err != nil {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: target.regionID,
			Action: "grant_media_access", TargetType: "media", Reason: reason})
	})
	return target, err
}

func (s *Service) consumeMediaGrant(
	ctx context.Context,
	credentials staffCredentials,
	digest []byte,
	id pgtype.UUID,
) (string, string, staffMediaTarget, error) {
	var rendition string
	var reason string
	var target staffMediaTarget
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(ctx, credentials, tx, false)
		if err != nil {
			return err
		}
		err = postgres.MediaGrant(ctx, tx, digest, actor.ID, id).Scan(&rendition, &reason)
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
		_, err = postgres.ConsumeGrant(ctx, tx, digest)
		return err
	})
	return rendition, reason, target, err
}

func (s *Service) auditMediaStream(
	ctx context.Context,
	credentials staffCredentials,
	id pgtype.UUID,
	rendition string,
	digest []byte,
	target staffMediaTarget,
	reason string,
) error {

	return s.tx(ctx, func(tx pgx.Tx) error {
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
		err = postgres.VerifyGrant(ctx, tx, digest, actor.ID, id).Scan(&live)
		if err != nil {
			return err
		}
		if current.objectKey != target.objectKey || !live {
			return staffMediaDenial(ctx, tx, actor, id, pgx.ErrNoRows)
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: current.regionID,
			Action: "read_private", TargetType: "media", Reason: reason})
	})
}
