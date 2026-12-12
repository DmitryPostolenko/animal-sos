package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Reviews struct{ Tx pgx.Tx }

func (s Reviews) Apply(ctx context.Context, id value.ID, in contract.Decision, clear bool) (contract.Review, error) {
	tag, err := s.Tx.Exec(ctx, `
		UPDATE public.responder_profiles SET
			verification_status = $2, approved_capabilities = $3, updated_at = statement_timestamp(),
			area_center = CASE WHEN $4 THEN requested_area_center ELSE area_center END,
			radius_m = CASE WHEN $4 THEN requested_radius_m ELSE radius_m END,
			requested_area_id = CASE WHEN $5 THEN NULL ELSE requested_area_id END,
			requested_area_center = CASE WHEN $5 THEN NULL ELSE requested_area_center END,
			requested_radius_m = CASE WHEN $5 THEN NULL ELSE requested_radius_m END
		WHERE user_id = $1`, pgtype.UUID(id), in.Outcome, in.Approved, in.Selected != nil, clear)
	if err != nil {
		return contract.Review{}, err
	}
	if tag.RowsAffected() != 1 {
		return contract.Review{}, contract.ErrTransition
	}
	return scanReview(s.Tx.QueryRow(ctx, `
		INSERT INTO public.responder_reviews (responder_id, reviewer_id, reason, outcome, approved_capabilities)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, reviewer_id, reviewed_at, reason, outcome, approved_capabilities`, pgtype.UUID(id), pgtype.UUID(in.Actor), in.Reason, in.Outcome, in.Approved))
}

func (s Reviews) Lookup(ctx context.Context, review, applicant, actor value.ID) (contract.Review, error) {
	return scanReview(s.Tx.QueryRow(ctx, `
		SELECT id, reviewer_id, reviewed_at, reason, outcome, approved_capabilities
		FROM public.responder_reviews WHERE id = $1 AND responder_id = $2 AND reviewer_id = $3`, pgtype.UUID(review), pgtype.UUID(applicant), pgtype.UUID(actor)))
}

func scanReview(row pgx.Row) (contract.Review, error) {
	var result contract.Review
	var id, reviewer pgtype.UUID
	err := row.Scan(&id, &reviewer, &result.ReviewedAt, &result.Reason, &result.Outcome, &result.ApprovedCapabilities)
	if err != nil {
		return contract.Review{}, err
	}
	result.ID = value.ID(id)
	result.ReviewerID = value.ID(reviewer)
	result.ReviewedAt = result.ReviewedAt.UTC()
	return result, nil
}

func (s Reviews) Notice(ctx context.Context, id value.ID, record contract.Review) error {
	return sqlc.New(s.Tx).RecordResponderDecisionNotice(ctx, sqlc.RecordResponderDecisionNoticeParams{
		ReviewID: pgtype.UUID(record.ID), RecipientID: pgtype.UUID(id), CreatedAt: pgtype.Timestamptz{Time: record.ReviewedAt, Valid: true},
	})
}
