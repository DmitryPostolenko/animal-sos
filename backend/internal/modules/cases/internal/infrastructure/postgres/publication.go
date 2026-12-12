package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) Coverage() geo.Coverage { return s.coverage }

func (s Store) Creation(ctx context.Context, k command.ReceiptKey) (*command.Receipt, error) {
	r, err := s.q.FindCaseCreateRequest(ctx, sqlc.FindCaseCreateRequestParams{AccountID: pgtype.UUID(k.Actor), KeyDigest: k.Key, At: timestamp(k.At)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &command.Receipt{CaseID: value.ID(r.CaseID), Digest: r.CommandDigest}, nil
}

func (s Store) Draft(ctx context.Context, author, draft value.ID) (*command.Receipt, error) {
	r, err := s.q.FindCaseByDraft(ctx, sqlc.FindCaseByDraftParams{AuthorID: pgtype.UUID(author), ClientRequestID: pgtype.UUID(draft)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &command.Receipt{CaseID: value.ID(r.ID), Digest: r.CreateDigest}, nil
}

func (s Store) Acceptances(ctx context.Context, author value.ID, terms, privacy string) (bool, error) {
	return s.q.HasCurrentCaseDocuments(ctx, sqlc.HasCurrentCaseDocumentsParams{AccountID: pgtype.UUID(author), TermsVersion: terms, PrivacyVersion: privacy})
}

func (s Store) RelatedVisible(ctx context.Context, author, id value.ID) (bool, error) {
	_, err := s.q.FindVisibleRelatedCase(ctx, sqlc.FindVisibleRelatedCaseParams{ID: pgtype.UUID(id), AuthorID: pgtype.UUID(author)})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s Store) Publications(ctx context.Context, author value.ID, after time.Time) (int64, time.Time, error) {
	result, err := s.q.RecentPublications(ctx, sqlc.RecentPublicationsParams{AuthorID: pgtype.UUID(author), After: timestamp(after)})
	return result.Total, result.Oldest.Time, err
}

func (s Store) SaveCreation(ctx context.Context, k command.ReceiptKey, r command.Receipt, expires time.Time) error {
	if err := s.q.DeleteExpiredCaseCreateKey(ctx, sqlc.DeleteExpiredCaseCreateKeyParams{AccountID: pgtype.UUID(k.Actor), KeyDigest: k.Key, At: timestamp(k.At)}); err != nil {
		return err
	}
	return s.q.RecordCaseCreation(ctx, sqlc.RecordCaseCreationParams{AccountID: pgtype.UUID(k.Actor), KeyDigest: k.Key, CommandDigest: r.Digest, CaseID: pgtype.UUID(r.CaseID), ExpiresAt: timestamp(expires)})
}

func (s Store) Publish(ctx context.Context, p command.Publication) (value.ID, error) {
	queries, at, cmd := s.q, timestamp(p.At), p.Command
	author, region := pgtype.UUID(p.Author), pgtype.UUID(p.Region)
	id, err := queries.InsertPublishedCase(ctx, sqlc.InsertPublishedCaseParams{
		AuthorID: author, ClientRequestID: pgtype.UUID(cmd.ClientRequestID), CreateDigest: p.Digest,
		UgcRulesVersion: cmd.UGCRulesVersion, RegionID: region, RelatedCaseID: pgtype.UUID(cmd.RelatedCaseID),
		AnimalType: cmd.AnimalType, Situation: cmd.Situation, Observations: cmd.Observations,
		Urgency: cmd.Urgency, Visibility: p.Visibility,
		ObservedAt: pgtype.Timestamptz{Time: cmd.ObservedAt, Valid: true}, CreatedAt: at,
	})
	if err != nil {
		return value.ID{}, err
	}
	location := sqlc.InsertPublishedLocationParams{
		CaseID: id, Lat: cmd.Location.Lat, Lon: cmd.Location.Lon, Source: cmd.Location.Source,
		PrivateLandmark: nullableText(cmd.PrivateLandmark), UpdatedAt: at,
	}
	if cmd.Location.AccuracyM != nil {
		location.AccuracyM = pgtype.Float8{Float64: *cmd.Location.AccuracyM, Valid: true}
	}
	if p.PublicPoint != nil {
		location.PublicLon = pgtype.Float8{Float64: p.PublicPoint.Lon, Valid: true}
		location.PublicLat = pgtype.Float8{Float64: p.PublicPoint.Lat, Valid: true}
	}
	if err := queries.InsertPublishedLocation(ctx, location); err != nil {
		return value.ID{}, err
	}
	if err := queries.InsertPublishedDetails(ctx, sqlc.InsertPublishedDetailsParams{
		CaseID: id, Description: nullableText(cmd.Description), ReporterIsNearby: cmd.ReporterIsNearby,
	}); err != nil {
		return value.ID{}, err
	}
	event, err := queries.InsertCaseCreatedEvent(ctx, sqlc.InsertCaseCreatedEventParams{
		CaseID: id, ActorID: author, VisibilityClass: p.EventVisibility, CreatedAt: at,
	})
	if err != nil {
		return value.ID{}, err
	}
	return value.ID(id), queries.EnqueueCaseDispatch(ctx, sqlc.EnqueueCaseDispatchParams{EventID: event, AvailableAt: at})
}

func nullableText(text *string) pgtype.Text {
	if text == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *text, Valid: true}
}
