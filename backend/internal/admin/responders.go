package admin

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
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

type responderReviewRecord struct {
	ID                   pgtype.UUID `json:"id"`
	ReviewerID           pgtype.UUID `json:"reviewer_id"`
	ReviewedAt           time.Time   `json:"reviewed_at"`
	Reason               string      `json:"reason"`
	Outcome              string      `json:"outcome"`
	ApprovedCapabilities []string    `json:"approved_capabilities"`
}

type responderReviewResult struct {
	Responder staffResponderDetail  `json:"responder"`
	Review    responderReviewRecord `json:"review"`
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
		lock := write && actor.AccountID != id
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
		if write {
			if actor.AccountID == id {
				return denyDirectory(ctx, tx, actor, "responder", "Self-verification is not allowed", errAccessDenied)
			}
			if err := requireDirectoryStepUp(ctx, tx, actor, "responder"); err != nil {
				return err
			}
		}
		return apply(ctx, tx, actor, responder)
	})
}

func validateResponderDecision(
	ctx context.Context, tx pgx.Tx, responder staffResponderDetail, command responderReviewCommand,
) error {

	review := domain.Review{Status: responder.VerificationStatus, Outcome: command.Outcome, SelectedArea: command.ApprovedAreaRequestID,
		HasCurrentArea: responder.AreaCenter != nil && responder.RadiusM != nil, Requested: responder.RequestedCapabilities, Approved: command.ApprovedCapabilities}
	if responder.RequestedArea != nil {
		review.ProposedArea = responder.RequestedArea.ID.String()
	}
	err := application.ValidateReview(ctx, review, func(ctx context.Context, useProposal bool) error {
		center, radius := responder.AreaCenter, responder.RadiusM
		if useProposal {
			center, radius = &responder.RequestedArea.AreaCenter, &responder.RequestedArea.RadiusM
		}
		_, err := sqlc.New(tx).ValidateResponderArea(ctx, sqlc.ValidateResponderAreaParams{
			RegionID: responder.RegionID, RadiusM: int32(*radius), Lon: center.Lon, Lat: center.Lat,
		})
		return err
	})
	switch {
	case errors.Is(err, domain.ErrTransition):
		return errResponderReviewConflict
	case errors.Is(err, domain.ErrArea), errors.Is(err, pgx.ErrNoRows):
		return errResponderAreaConflict
	case errors.Is(err, domain.ErrCapability):
		return errInvalidInput
	}
	return err
}

func applyResponderDecision(
	ctx context.Context, tx pgx.Tx, actorID, id pgtype.UUID, command responderReviewCommand,
) (responderReviewRecord, error) {
	var record responderReviewRecord
	capabilities := command.ApprovedCapabilities
	if capabilities == nil {
		capabilities = []string{}
	}
	usesProposal := command.ApprovedAreaRequestID != nil
	clearsProposal := usesProposal || command.Outcome == "rejected"
	_, err := postgres.UpdateResponder(ctx, tx, postgres.UpdateResponderParams{
		ID:             id,
		Outcome:        command.Outcome,
		Capabilities:   capabilities,
		UsesProposal:   usesProposal,
		ClearsProposal: clearsProposal,
	})
	if err != nil {
		return record, err
	}
	return scanResponderReview(postgres.RecordReview(ctx, tx, postgres.RecordReviewParams{
		ID:           id,
		ActorID:      actorID,
		Reason:       command.Reason,
		Outcome:      command.Outcome,
		Capabilities: capabilities,
	}))
}

func readResponderReview(ctx context.Context, tx pgx.Tx, id, responderID, actorID pgtype.UUID) (responderReviewRecord, error) {
	return scanResponderReview(postgres.Review(ctx, tx, id, responderID, actorID))
}

func scanResponderReview(row pgx.Row) (responderReviewRecord, error) {
	var result responderReviewRecord
	err := row.Scan(&result.ID, &result.ReviewerID, &result.ReviewedAt, &result.Reason, &result.Outcome, &result.ApprovedCapabilities)
	result.ReviewedAt = result.ReviewedAt.UTC()
	return result, err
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
			if replayID.Valid {
				result.Review, err = readResponderReview(ctx, tx, replayID, responder.ID, actor.AccountID)
				return err
			}
			if err := validateResponderDecision(ctx, tx, responder, command); err != nil {
				return err
			}
			result.Review, err = applyResponderDecision(ctx, tx, actor.AccountID, responder.ID, command)
			if err != nil {
				return err
			}
			if err := s.caseOps(tx).RevokeIncompatible(ctx, value.ID(responder.ID), value.ID(actor.AccountID)); err != nil {
				return err
			}
			result.Responder, err = readStaffResponder(ctx, tx, scopeDirectory(actor.Roles), responder.ID, false)
			if err != nil {
				return err
			}
			if err := sqlc.New(tx).RecordResponderDecisionNotice(ctx, sqlc.RecordResponderDecisionNoticeParams{
				ReviewID: result.Review.ID, RecipientID: responder.ID,
				CreatedAt: pgtype.Timestamptz{Time: result.Review.ReviewedAt, Valid: true},
			}); err != nil {
				return err
			}
			return request.record(ctx, tx, result.Review.ID, auditEntry{
				ActorID: actor.AccountID, TargetID: responder.ID, RegionID: responder.RegionID,
				Action: "change_status", TargetType: "responder", Reason: "Responder verification outcome: " + command.Outcome,
			})
		})
	return result, err
}
