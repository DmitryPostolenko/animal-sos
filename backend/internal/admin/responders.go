package admin

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	verification "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	errResponderReviewConflict = &staffProblem{status: http.StatusConflict, code: "RESPONDER_REVIEW_CONFLICT"}
	errResponderAreaConflict   = &staffProblem{status: http.StatusConflict, code: "RESPONDER_AREA_REQUEST_CONFLICT"}
)

type staffResponderSummary struct {
	ID                    pgtype.UUID `json:"id"`
	RegionID              pgtype.UUID `json:"region_id"`
	VerificationStatus    string      `json:"verification_status"`
	RequestedCapabilities []string    `json:"requested_capabilities"`
	UpdatedAt             time.Time   `json:"updated_at"`
}

type staffResponderItem struct {
	staffResponderSummary
	AreaReviewPending bool `json:"area_review_pending"`
}

type responderAreaRequest struct {
	ID         pgtype.UUID `json:"id"`
	AreaCenter geo.Point   `json:"area_center"`
	RadiusM    int         `json:"radius_m"`
}

type staffResponderDetail struct {
	staffResponderSummary
	DisplayName          string                `json:"display_name"`
	OrganizationName     *string               `json:"organization_name"`
	AreaCenter           *geo.Point            `json:"area_center"`
	RadiusM              *int                  `json:"radius_m"`
	ApprovedCapabilities []string              `json:"approved_capabilities"`
	Availability         string                `json:"availability"`
	RequestedArea        *responderAreaRequest `json:"requested_area"`
}

type staffVerificationContact struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type responderReviewCommand struct {
	Outcome               string   `json:"outcome"`
	Reason                string   `json:"reason"`
	ApprovedCapabilities  []string `json:"approved_capabilities"`
	ApprovedAreaRequestID *string  `json:"approved_area_request_id"`
}

type responderReviewResult struct {
	Responder staffResponderDetail `json:"responder"`
	Review    verification.Review  `json:"review"`
}

func validResponderStatus(status string) bool {
	switch status {
	case "not_applied", "pending_review", "approved", "rejected", "suspended":
		return true
	default:
		return false
	}
}

func readStaffResponderPage(
	ctx context.Context, tx pgx.Tx, scope directoryScope, filters directoryFilters, after pgtype.UUID, limit int,
) ([]staffResponderItem, error) {
	rows, err := postgres.ResponderPage(ctx, tx, postgres.ResponderPageParams{
		GlobalScope:       scope.global,
		Regions:           scope.regions,
		RegionID:          filters.RegionID,
		Status:            filters.Status,
		AreaReviewPending: filters.AreaReviewPending,
		After:             after,
		Limit:             limit,
	})
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]staffResponderItem, 0)
	for rows.Next() {
		var item staffResponderItem
		if err := rows.Scan(&item.ID, &item.RegionID, &item.VerificationStatus, &item.RequestedCapabilities,
			&item.UpdatedAt, &item.AreaReviewPending); err != nil {
			return nil, err
		}
		item.UpdatedAt = item.UpdatedAt.UTC()
		items = append(items, item)
	}
	return items, rows.Err()
}

func readStaffResponder(
	ctx context.Context, tx pgx.Tx, scope directoryScope, id pgtype.UUID, lock bool,
) (staffResponderDetail, error) {
	var result staffResponderDetail
	var lat, lon, proposalLat, proposalLon *float64
	var proposal responderAreaRequest
	var proposalRadius *int
	err := postgres.Responder(ctx, tx, id, scope.global, scope.regions, lock).Scan(
		&result.ID, &result.RegionID, &result.VerificationStatus, &result.RequestedCapabilities, &result.UpdatedAt,
		&result.DisplayName, &result.OrganizationName, &lat, &lon, &result.RadiusM,
		&result.ApprovedCapabilities, &result.Availability, &proposal.ID, &proposalLat, &proposalLon, &proposalRadius)
	if err != nil {
		return result, err
	}
	result.UpdatedAt = result.UpdatedAt.UTC()
	if lat != nil && lon != nil {
		result.AreaCenter = &geo.Point{Lat: *lat, Lon: *lon}
	}
	if proposal.ID.Valid {
		if proposalLat == nil || proposalLon == nil || proposalRadius == nil {
			return result, errors.New("incomplete responder area proposal")
		}
		proposal.AreaCenter = geo.Point{Lat: *proposalLat, Lon: *proposalLon}
		proposal.RadiusM = *proposalRadius
		result.RequestedArea = &proposal
	}
	return result, nil
}

func (s *Service) withStaffResponder(
	ctx context.Context, credentials staffCredentials, id pgtype.UUID, write bool, apply func(context.Context, pgx.Tx, staffPrincipal, staffResponderDetail) error,
) error {
	if !id.Valid {
		return errInvalidInput
	}

	return s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(ctx, credentials, tx, write)
		if err != nil {
			return err
		}
		scope := scopeDirectory(actor.Roles)
		denyMissing := func() error {
			return denyDirectory(ctx, tx, actor, "responder", "Responder unavailable in current staff scope", errStaffNotFound)
		}
		access := domain.ReviewAccess{Protected: write, Self: actor.AccountID == id}
		lock := access.LockApplicant()
		if lock {
			// Mobile updates lock their account before the responder profile.
			// NOWAIT also prevents two staff members reviewing each other from deadlocking.
			var accountID pgtype.UUID
			err := postgres.LockApplicant(ctx, tx, id, scope.global, scope.regions).Scan(&accountID)
			if errors.Is(err, pgx.ErrNoRows) {
				return denyMissing()
			}
			if err != nil {
				return err
			}
		}
		responder, err := readStaffResponder(ctx, tx, scope, id, lock)
		if errors.Is(err, pgx.ErrNoRows) {
			return denyMissing()
		}
		if err != nil {
			return err
		}

		if err := application.AuthorizeReview(access, func() error {
			return denyDirectory(ctx, tx, actor, "responder", "Self-verification is not allowed", errAccessDenied)
		}, func() error { return requireDirectoryStepUp(ctx, tx, actor, "responder") }); err != nil {
			return err
		}
		return apply(ctx, tx, actor, responder)
	})
}

func (r staffResponderDetail) applicant() verification.Applicant {
	in := verification.Applicant{ID: value.ID(r.ID), Region: value.ID(r.RegionID), Status: r.VerificationStatus, Requested: r.RequestedCapabilities}
	if r.AreaCenter != nil && r.RadiusM != nil {
		in.Current = &verification.Area{Lat: r.AreaCenter.Lat, Lon: r.AreaCenter.Lon, Radius: int32(*r.RadiusM)}
	}
	if area := r.RequestedArea; area != nil {
		in.ProposalID = value.ID(area.ID)
		in.Proposal = &verification.Area{Lat: area.AreaCenter.Lat, Lon: area.AreaCenter.Lon, Radius: int32(area.RadiusM)}
	}
	return in
}

func (s *Service) readResponderDetail(
	ctx context.Context,
	credentials staffCredentials,
	id pgtype.UUID,
) (staffResponderDetail, error) {
	var result staffResponderDetail
	err := s.withStaffResponder(ctx, credentials, id, false,
		func(ctx context.Context, tx pgx.Tx, actor staffPrincipal, responder staffResponderDetail) error {
			result = responder
			return insertAudit(ctx, tx, auditEntry{
				ActorID: actor.AccountID, TargetID: responder.ID, RegionID: responder.RegionID,
				Action: "read_private", TargetType: "responder", Reason: "Responder review detail read",
			})
		})
	return result, err
}

func (s *Service) readVerificationContact(
	ctx context.Context,
	credentials staffCredentials,
	id pgtype.UUID,
) (staffVerificationContact, error) {
	var result staffVerificationContact
	err := s.withStaffResponder(ctx, credentials, id, true,
		func(ctx context.Context, tx pgx.Tx, actor staffPrincipal, responder staffResponderDetail) error {
			if responder.VerificationStatus != "pending_review" &&
				!(responder.VerificationStatus == "approved" && responder.RequestedArea != nil) {
				return denyDirectory(ctx, tx, actor, "responder", "Responder contact requires an active review", errResponderReviewConflict)
			}
			if err := postgres.VerificationContact(ctx, tx, responder.ID).Scan(&result.Type, &result.Value); err != nil {
				return err
			}
			// A controlled purpose keeps free-text personal data out of the audit log.
			purpose := "Contact for responder application verification"
			if responder.VerificationStatus == "approved" {
				purpose = "Contact for responder area proposal verification"
			}
			return insertAudit(ctx, tx, auditEntry{
				ActorID: actor.AccountID, TargetID: responder.ID, RegionID: responder.RegionID,
				Action: "read_private", TargetType: "responder", Reason: purpose,
			})
		})
	return result, err
}

func (s *Service) recordResponderReview(
	ctx context.Context,
	credentials staffCredentials,
	id pgtype.UUID,
	request directoryRequest,
	command responderReviewCommand,
) (responderReviewResult, error) {
	var result responderReviewResult
	err := s.withStaffResponder(ctx, credentials, id, true,
		func(ctx context.Context, tx pgx.Tx, actor staffPrincipal, responder staffResponderDetail) error {
			replayID, err := request.replay(ctx, tx, actor.AccountID)
			if err != nil {
				return err
			}

			result.Responder = responder
			reviews := s.verify(tx)
			if replayID.Valid {
				result.Review, err = reviews.Lookup(ctx, value.ID(replayID), value.ID(responder.ID), value.ID(actor.AccountID))
				return err
			}
			result.Review, err = reviews.Decide(ctx, responder.applicant(), verification.Decision{
				Actor: value.ID(actor.AccountID), Outcome: command.Outcome, Reason: command.Reason,
				Selected: command.ApprovedAreaRequestID, Approved: command.ApprovedCapabilities,
			})
			switch {
			case errors.Is(err, verification.ErrTransition):
				return errResponderReviewConflict
			case errors.Is(err, verification.ErrArea):
				return errResponderAreaConflict
			case errors.Is(err, verification.ErrCapability):
				return errInvalidInput
			case err != nil:
				return err
			}
			result.Responder, err = readStaffResponder(ctx, tx, scopeDirectory(actor.Roles), responder.ID, false)
			if err != nil {
				return err
			}
			return request.record(ctx, tx, pgtype.UUID(result.Review.ID), auditEntry{
				ActorID: actor.AccountID, TargetID: responder.ID, RegionID: responder.RegionID,
				Action: "change_status", TargetType: "responder", Reason: "Responder verification outcome: " + command.Outcome,
			})
		})
	return result, err
}
