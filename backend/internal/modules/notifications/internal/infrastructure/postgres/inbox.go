package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func notificationView(
	id pgtype.UUID, kind string, caseID, reportID pgtype.UUID, createdAt, readAt pgtype.Timestamptz, replyKey, warningKey pgtype.Text,
) query.Notice {
	item := query.Notice{ID: value.ID(id), Type: kind, CaseID: value.ID(caseID), ReportID: value.ID(reportID), CreatedAt: createdAt.Time.UTC()}
	if readAt.Valid {
		read := readAt.Time.UTC()
		item.ReadAt = &read
	}
	if replyKey.Valid {
		item.ReportReplyKey = &replyKey.String
	}
	if warningKey.Valid {
		item.AccountWarningKey = &warningKey.String
	}
	return item
}

func (s Store) List(ctx context.Context, actor value.ID, before query.Position, limit int) ([]query.Notice, error) {
	rows, err := s.q.ReadInAppNotificationPage(ctx, sqlc.ReadInAppNotificationPageParams{
		RecipientID: pgtype.UUID(actor), BeforeTime: pgtype.Timestamptz{Time: before.CreatedAt, Valid: before.ID.Valid}, BeforeID: pgtype.UUID(before.ID), PageSize: int32(limit),
	})
	if err != nil {
		return nil, err
	}
	items := make([]query.Notice, 0, len(rows))
	for _, row := range rows {
		items = append(items, notificationView(row.ID, row.Type, row.CaseID, row.ReportID, row.CreatedAt, row.ReadAt, row.ReportReplyKey, row.AccountWarningKey))
	}
	return items, nil
}

func (s Store) Detail(ctx context.Context, actor, id value.ID, status bool) (*query.Notice, error) {
	row, err := s.q.ReadInAppNotification(ctx, sqlc.ReadInAppNotificationParams{ID: pgtype.UUID(id), RecipientID: pgtype.UUID(actor), IncludeCaseStatus: status})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	item := notificationView(row.ID, row.Type, row.CaseID, row.ReportID, row.CreatedAt, row.ReadAt, row.ReportReplyKey, row.AccountWarningKey)
	item.EligibilityCaseStatus = row.EligibilityCaseStatus
	return &item, nil
}

func (s Store) MarkRead(ctx context.Context, actor, id value.ID) (bool, error) {
	n, err := s.q.MarkInAppNotificationRead(ctx, sqlc.MarkInAppNotificationReadParams{ID: pgtype.UUID(id), RecipientID: pgtype.UUID(actor)})
	return n != 0, err
}
