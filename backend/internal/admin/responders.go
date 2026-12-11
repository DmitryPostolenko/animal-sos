package admin

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/gin-gonic/gin"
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

func (s *Service) registerResponders(routes *gin.RouterGroup) {
	routes.GET("/responders", s.listResponders)
	routes.GET("/responders/:id", s.getResponder)
	routes.POST("/responders/:id/contact", s.getResponderContact)
	routes.POST("/responders/:id/review", s.reviewResponder)
}

func validResponderStatus(status string) bool {
	switch status {
	case "not_applied", "pending_review", "approved", "rejected", "suspended":
		return true
	default:
		return false
	}
}

const responderSummaryColumns = `p.user_id, p.region_id, p.verification_status, p.requested_capabilities, p.updated_at`
const responderDetailColumns = responderSummaryColumns + `,
	p.display_name, p.organization_name,
	public.ST_Y(p.area_center::geometry), public.ST_X(p.area_center::geometry), p.radius_m,
	p.approved_capabilities, p.availability, p.requested_area_id,
	public.ST_Y(p.requested_area_center::geometry), public.ST_X(p.requested_area_center::geometry), p.requested_radius_m`
const scopedResponderProfile = `
	FROM public.responder_profiles p
	JOIN public.identity_accounts a ON a.id = p.user_id AND a.status = 'active'
	WHERE p.user_id = $1 AND ($2::boolean OR p.region_id = ANY($3::uuid[]))`

const scopedResponderApplication = scopedResponderProfile + ` AND p.verification_status <> 'not_applied'`

func (s *Service) listResponders(c *gin.Context) {
	listDirectory(s, c, "responder", readStaffResponderPage, func(item staffResponderItem) pgtype.UUID { return item.ID })
}

func readStaffResponderPage(
	ctx context.Context, tx pgx.Tx, scope directoryScope, filters directoryFilters, after pgtype.UUID, limit int,
) ([]staffResponderItem, error) {
	rows, err := tx.Query(ctx, `
		SELECT `+responderSummaryColumns+`, p.requested_area_id IS NOT NULL
		FROM public.responder_profiles p
		JOIN public.identity_accounts a ON a.id = p.user_id AND a.status = 'active'
		WHERE p.verification_status <> 'not_applied' AND ($1::boolean OR p.region_id = ANY($2::uuid[]))
			AND ($3::uuid IS NULL OR p.region_id = $3)
			AND ($4::text = '' OR p.verification_status = $4)
			AND ($5::boolean IS NULL OR (p.requested_area_id IS NOT NULL) = $5)
			AND ($6::uuid IS NULL OR p.user_id > $6)
		ORDER BY p.user_id LIMIT $7`, scope.global, scope.regions, filters.RegionID, filters.Status, filters.AreaReviewPending, after, limit)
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
	query := "SELECT " + responderDetailColumns + scopedResponderApplication
	if lock {
		query += " FOR UPDATE OF p"
	}
	var result staffResponderDetail
	var lat, lon, proposalLat, proposalLon *float64
	var proposal responderAreaRequest
	var proposalRadius *int
	err := tx.QueryRow(ctx, query, id, scope.global, scope.regions).Scan(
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
	c *gin.Context, id pgtype.UUID, write bool, apply func(context.Context, pgx.Tx, staffPrincipal, staffResponderDetail) error,
) error {
	if !id.Valid {
		return errInvalidInput
	}
	ctx := c.Request.Context()
	return s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(c, tx, write)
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
			err := tx.QueryRow(ctx, "SELECT a.id"+scopedResponderApplication+" FOR SHARE OF a NOWAIT",
				id, scope.global, scope.regions).Scan(&accountID)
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

func (s *Service) getResponder(c *gin.Context) {
	var result staffResponderDetail
	err := s.withStaffResponder(c, readUUID(c.Param("id")), false,
		func(ctx context.Context, tx pgx.Tx, actor staffPrincipal, responder staffResponderDetail) error {
			result = responder
			return insertAudit(ctx, tx, auditEntry{
				ActorID: actor.AccountID, TargetID: responder.ID, RegionID: responder.RegionID,
				Action: "read_private", TargetType: "responder", Reason: "Responder review detail read",
			})
		})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *Service) getResponderContact(c *gin.Context) {
	var command struct {
		Reason string `json:"reason"`
	}
	if !readDirectoryObject(c, 4096, []string{"reason"}, nil, nil, &command) {
		writeStaffError(c, errInvalidInput)
		return
	}
	if _, valid := cleanDirectoryText(command.Reason, 500); !valid {
		writeStaffError(c, errInvalidInput)
		return
	}
	var result staffVerificationContact
	err := s.withStaffResponder(c, readUUID(c.Param("id")), true,
		func(ctx context.Context, tx pgx.Tx, actor staffPrincipal, responder staffResponderDetail) error {
			if responder.VerificationStatus != "pending_review" &&
				!(responder.VerificationStatus == "approved" && responder.RequestedArea != nil) {
				return denyDirectory(ctx, tx, actor, "responder", "Responder contact requires an active review", errResponderReviewConflict)
			}
			if err := tx.QueryRow(ctx, `
				SELECT verification_contact_type, verification_contact_value FROM public.responder_profiles WHERE user_id = $1`,
				responder.ID).Scan(&result.Type, &result.Value); err != nil {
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
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func readResponderReviewCommand(c *gin.Context) (responderReviewCommand, bool) {
	var command responderReviewCommand
	required := []string{"outcome", "reason"}
	optional := []string{"approved_capabilities", "approved_area_request_id"}
	if !readDirectoryObject(c, 4096, required, optional, nil, &command) {
		return command, false
	}
	var valid bool
	command.Reason, valid = cleanDirectoryText(command.Reason, 500)
	if !valid {
		return command, false
	}
	switch command.Outcome {
	case "approved":
		capabilities := command.ApprovedCapabilities
		if len(capabilities) == 0 || len(capabilities) > 16 {
			return command, false
		}
		if !validContactCapabilities(capabilities) {
			return command, false
		}
		slices.Sort(capabilities)
		if command.ApprovedAreaRequestID != nil {
			proposalID := readUUID(*command.ApprovedAreaRequestID)
			if !proposalID.Valid {
				return command, false
			}
			*command.ApprovedAreaRequestID = proposalID.String()
		}
		return command, true
	case "rejected", "suspended":
		return command, command.ApprovedCapabilities == nil && command.ApprovedAreaRequestID == nil
	default:
		return command, false
	}
}

func (s *Service) reviewResponder(c *gin.Context) {
	id := readUUID(c.Param("id"))
	command, valid := readResponderReviewCommand(c)
	if !id.Valid || !valid {
		writeStaffError(c, errInvalidInput)
		return
	}
	request, err := s.newDirectoryRequest(c, "review_responder", id, command)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	var result responderReviewResult
	err = s.withStaffResponder(c, id, true,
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
			if err := cases.RevokeIncompatibleResponderAssignments(ctx, sqlc.New(tx), responder.ID, actor.AccountID); err != nil {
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
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func validateResponderDecision(
	ctx context.Context, tx pgx.Tx, responder staffResponderDetail, command responderReviewCommand,
) error {
	switch command.Outcome {
	case "rejected":
		if responder.VerificationStatus != "pending_review" {
			return errResponderReviewConflict
		}
	case "suspended":
		if responder.VerificationStatus != "approved" {
			return errResponderReviewConflict
		}
	case "approved":
		switch responder.VerificationStatus {
		case "pending_review", "approved", "suspended":
		default:
			return errResponderReviewConflict
		}
		center, radius := responder.AreaCenter, responder.RadiusM
		if command.ApprovedAreaRequestID != nil {
			proposal := responder.RequestedArea
			if proposal == nil || proposal.ID.String() != *command.ApprovedAreaRequestID {
				return errResponderAreaConflict
			}
			center, radius = &proposal.AreaCenter, &proposal.RadiusM
		} else if responder.VerificationStatus == "pending_review" || center == nil || radius == nil {
			return errResponderAreaConflict
		}
		for _, capability := range command.ApprovedCapabilities {
			if !slices.Contains(responder.RequestedCapabilities, capability) {
				return errInvalidInput
			}
		}
		_, err := sqlc.New(tx).ValidateResponderArea(ctx, sqlc.ValidateResponderAreaParams{
			RegionID: responder.RegionID, RadiusM: int32(*radius), Lon: center.Lon, Lat: center.Lat,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errResponderAreaConflict
		}
		return err
	}
	return nil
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
	_, err := tx.Exec(ctx, `
		UPDATE public.responder_profiles SET
			verification_status = $2, approved_capabilities = $3, updated_at = statement_timestamp(),
			area_center = CASE WHEN $4 THEN requested_area_center ELSE area_center END,
			radius_m = CASE WHEN $4 THEN requested_radius_m ELSE radius_m END,
			requested_area_id = CASE WHEN $5 THEN NULL ELSE requested_area_id END,
			requested_area_center = CASE WHEN $5 THEN NULL ELSE requested_area_center END,
			requested_radius_m = CASE WHEN $5 THEN NULL ELSE requested_radius_m END
		WHERE user_id = $1`, id, command.Outcome, capabilities, usesProposal, clearsProposal)
	if err != nil {
		return record, err
	}
	return scanResponderReview(tx.QueryRow(ctx, `
		INSERT INTO public.responder_reviews (responder_id, reviewer_id, reason, outcome, approved_capabilities)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, reviewer_id, reviewed_at, reason, outcome, approved_capabilities`,
		id, actorID, command.Reason, command.Outcome, capabilities))
}

func readResponderReview(ctx context.Context, tx pgx.Tx, id, responderID, actorID pgtype.UUID) (responderReviewRecord, error) {
	return scanResponderReview(tx.QueryRow(ctx, `
		SELECT id, reviewer_id, reviewed_at, reason, outcome, approved_capabilities
		FROM public.responder_reviews WHERE id = $1 AND responder_id = $2 AND reviewer_id = $3`, id, responderID, actorID))
}

func scanResponderReview(row pgx.Row) (responderReviewRecord, error) {
	var result responderReviewRecord
	err := row.Scan(&result.ID, &result.ReviewerID, &result.ReviewedAt, &result.Reason, &result.Outcome, &result.ApprovedCapabilities)
	result.ReviewedAt = result.ReviewedAt.UTC()
	return result, err
}
