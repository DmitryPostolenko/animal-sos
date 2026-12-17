package application

import (
	"context"
	"errors"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	verification "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var (
	errResponderReviewConflict = &Failure{Code: "RESPONDER_REVIEW_CONFLICT"}
	errResponderAreaConflict   = &Failure{Code: "RESPONDER_AREA_REQUEST_CONFLICT"}
)

type responderAreaRequest struct {
	ID         value.ID
	AreaCenter geo.Point
	RadiusM    int
}

type StaffResponderDetail struct {
	verification.StaffResponderSummary
	DisplayName          string
	OrganizationName     *string
	AreaCenter           *geo.Point
	RadiusM              *int
	ApprovedCapabilities []string
	Availability         string
	RequestedArea        *responderAreaRequest
}

type staffVerificationContact struct {
	Type  string
	Value string
}

type ResponderReviewCommand struct {
	Outcome               string
	Reason                string
	ApprovedCapabilities  []string
	ApprovedAreaRequestID *string
}

type responderReviewResult struct {
	Responder StaffResponderDetail
	Review    verification.Review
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
	ctx context.Context, tx ProfilesStore, scope directoryScope, filters directoryFilters, after value.ID, limit int,
) ([]verification.StaffResponderItem, error) {
	return tx.Applicants().ResponderPage(ctx, verification.StaffResponderPageParams{
		GlobalScope:       scope.global,
		Regions:           scope.regions,
		RegionID:          filters.RegionID,
		Status:            filters.Status,
		AreaReviewPending: filters.AreaReviewPending,
		After:             after,
		Limit:             limit,
	})
}

func readStaffResponder(
	ctx context.Context, tx ProfilesStore, scope directoryScope, id value.ID, lock bool,
) (StaffResponderDetail, error) {
	var result StaffResponderDetail
	var lat, lon, proposalLat, proposalLon *float64
	var proposal responderAreaRequest
	var proposalRadius *int
	responderRow, err := tx.Applicants().Responder(ctx, id, scope.global, scope.regions, lock)
	result.ID = responderRow.ID
	result.RegionID = responderRow.RegionID
	result.VerificationStatus = responderRow.VerificationStatus
	result.RequestedCapabilities = responderRow.RequestedCapabilities
	result.UpdatedAt = responderRow.UpdatedAt
	result.DisplayName = responderRow.DisplayName
	result.OrganizationName = responderRow.OrganizationName
	lat = responderRow.Lat
	lon = responderRow.Lon
	result.RadiusM = responderRow.RadiusM
	result.ApprovedCapabilities = responderRow.ApprovedCapabilities
	result.Availability = responderRow.Availability
	proposal.ID = responderRow.ProposalID
	proposalLat = responderRow.ProposalLat
	proposalLon = responderRow.ProposalLon
	proposalRadius = responderRow.ProposalRadius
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

func (s Profiles) withStaffResponder(
	ctx context.Context, credentials Credentials, id value.ID, write bool, apply func(context.Context, ProfilesStore, Principal, StaffResponderDetail) error,
) error {
	if !id.Valid {
		return ErrInvalidInput
	}

	return s.Work(ctx, func(ctx context.Context, tx ProfilesStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, write)
		if err != nil {
			return err
		}
		scope := scopeDirectory(actor.Roles)
		denyMissing := func() error {
			return denyDirectory(ctx, tx, actor, "responder", "Responder unavailable in current staff scope", ErrStaffNotFound)
		}
		access := domain.ReviewAccess{Protected: write, Self: actor.AccountID == id}
		lock := access.LockApplicant()
		if lock {
			// Mobile updates lock their account before the responder profile.
			// NOWAIT also prevents two staff members reviewing each other from deadlocking.
			_, err := tx.Applicants().LockApplicant(ctx, id, scope.global, scope.regions)
			if errors.Is(err, value.ErrMissing) {
				return denyMissing()
			}
			if err != nil {
				return err
			}
		}
		responder, err := readStaffResponder(ctx, tx, scope, id, lock)
		if errors.Is(err, value.ErrMissing) {
			return denyMissing()
		}
		if err != nil {
			return err
		}

		if err := AuthorizeReview(access, func() error {
			return denyDirectory(ctx, tx, actor, "responder", "Self-verification is not allowed", errAccessDenied)
		}, func() error { return requireDirectoryStepUp(ctx, tx, actor, "responder") }); err != nil {
			return err
		}
		return apply(ctx, tx, actor, responder)
	})
}

func (r StaffResponderDetail) applicant() verification.Applicant {
	in := verification.Applicant{ID: r.ID, Region: r.RegionID, Status: r.VerificationStatus, Requested: r.RequestedCapabilities}
	if r.AreaCenter != nil && r.RadiusM != nil {
		in.Current = &verification.Area{Lat: r.AreaCenter.Lat, Lon: r.AreaCenter.Lon, Radius: int32(*r.RadiusM)}
	}
	if area := r.RequestedArea; area != nil {
		in.ProposalID = area.ID
		in.Proposal = &verification.Area{Lat: area.AreaCenter.Lat, Lon: area.AreaCenter.Lon, Radius: int32(area.RadiusM)}
	}
	return in
}

func (s Profiles) ReadResponderDetail(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
) (StaffResponderDetail, error) {
	var result StaffResponderDetail
	err := s.withStaffResponder(ctx, credentials, id, false,
		func(ctx context.Context, tx ProfilesStore, actor Principal, responder StaffResponderDetail) error {
			result = responder
			return insertAudit(ctx, tx, auditEntry{
				ActorID: actor.AccountID, TargetID: responder.ID, RegionID: responder.RegionID,
				Action: "read_private", TargetType: "responder", Reason: "Responder review detail read",
			})
		})
	return result, err
}

func (s Profiles) ReadVerificationContact(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
) (staffVerificationContact, error) {
	var result staffVerificationContact
	err := s.withStaffResponder(ctx, credentials, id, true,
		func(ctx context.Context, tx ProfilesStore, actor Principal, responder StaffResponderDetail) error {
			if responder.VerificationStatus != "pending_review" &&
				!(responder.VerificationStatus == "approved" && responder.RequestedArea != nil) {
				return denyDirectory(ctx, tx, actor, "responder", "Responder contact requires an active review", errResponderReviewConflict)
			}
			verificationContactRow, err := tx.Applicants().VerificationContact(ctx, responder.ID)
			result.Type = verificationContactRow.Type
			result.Value = verificationContactRow.Value
			if err != nil {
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

func (s Profiles) RecordResponderReview(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
	request Request,
	command ResponderReviewCommand,
) (responderReviewResult, error) {
	var result responderReviewResult
	err := s.withStaffResponder(ctx, credentials, id, true,
		func(ctx context.Context, tx ProfilesStore, actor Principal, responder StaffResponderDetail) error {
			replayID, err := request.replay(ctx, tx, actor.AccountID)
			if err != nil {
				return err
			}

			result.Responder = responder
			reviews := tx.Verification()
			if replayID.Valid {
				result.Review, err = reviews.Lookup(ctx, replayID, responder.ID, actor.AccountID)
				return err
			}
			result.Review, err = reviews.Decide(ctx, responder.applicant(), verification.Decision{
				Actor: actor.AccountID, Outcome: command.Outcome, Reason: command.Reason,
				Selected: command.ApprovedAreaRequestID, Approved: command.ApprovedCapabilities,
			})
			switch {
			case errors.Is(err, verification.ErrTransition):
				return errResponderReviewConflict
			case errors.Is(err, verification.ErrArea):
				return errResponderAreaConflict
			case errors.Is(err, verification.ErrCapability):
				return ErrInvalidInput
			case err != nil:
				return err
			}
			result.Responder, err = readStaffResponder(ctx, tx, scopeDirectory(actor.Roles), responder.ID, false)
			if err != nil {
				return err
			}
			return request.record(ctx, tx, result.Review.ID, auditEntry{
				ActorID: actor.AccountID, TargetID: responder.ID, RegionID: responder.RegionID,
				Action: "change_status", TargetType: "responder", Reason: "Responder verification outcome: " + command.Outcome,
			})
		})
	return result, err
}

func (s Profiles) ListResponders(ctx context.Context, c Credentials, query string) (DirectoryPage[verification.StaffResponderItem], error) {
	filters, limit, cursor, err := ParseDirectoryQuery(query, "responder")
	if err != nil {
		return DirectoryPage[verification.StaffResponderItem]{}, err
	}
	return loadDirectory(ctx, s.Access, s.Work, c, filters, "responder", cursor, readStaffResponderPage, limit, func(v verification.StaffResponderItem) value.ID { return v.ID })
}
