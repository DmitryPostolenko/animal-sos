package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func notificationView(
	id pgtype.UUID, kind string, caseID, reportID pgtype.UUID, createdAt, readAt pgtype.Timestamptz, replyKey, warningKey pgtype.Text, outreachReply string,
) query.Notice {
	item := query.Notice{
		ID: value.ID(id), Type: kind, CaseID: value.ID(caseID), ReportID: value.ID(reportID),
		CreatedAt: createdAt.Time.UTC(), OutreachReply: outreachReply,
	}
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

func (s Store) List(ctx context.Context, actor value.ID, before query.Position, limit int, outreach bool) ([]query.Notice, error) {
	rows, err := s.q.ReadInAppNotificationPage(ctx, sqlc.ReadInAppNotificationPageParams{
		RecipientID: pgtype.UUID(actor), IncludeOutreach: outreach, PageSize: int32(limit),
		BeforeTime: pgtype.Timestamptz{Time: before.CreatedAt, Valid: before.ID.Valid}, BeforeID: pgtype.UUID(before.ID),
	})
	if err != nil {
		return nil, err
	}
	items := make([]query.Notice, 0, len(rows))
	for _, row := range rows {
		items = append(items, notificationView(row.ID, row.Type, row.CaseID, row.ReportID,
			row.CreatedAt, row.ReadAt, row.ReportReplyKey, row.AccountWarningKey, row.OutreachReply))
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
	item := notificationView(row.ID, row.Type, row.CaseID, row.ReportID,
		row.CreatedAt, row.ReadAt, row.ReportReplyKey, row.AccountWarningKey, row.OutreachReply)
	item.EligibilityCaseStatus = row.EligibilityCaseStatus
	return &item, nil
}

func (s Store) MarkRead(ctx context.Context, actor, id value.ID) (bool, error) {
	if _, err := s.lockIncident(ctx, actor, id); err != nil {
		return false, err
	}
	n, err := s.q.MarkInAppNotificationRead(ctx, sqlc.MarkInAppNotificationReadParams{ID: pgtype.UUID(id), RecipientID: pgtype.UUID(actor)})
	return n != 0, err
}

// Ordinary notices have no incident. Each write checks the current grant in
// a fresh statement after any concurrent case change or task resolution.
func (s Store) lockIncident(ctx context.Context, actor, id value.ID) (bool, error) {
	_, err := s.q.LockOutreachIncident(ctx, sqlc.LockOutreachIncidentParams{ID: pgtype.UUID(id), RecipientID: pgtype.UUID(actor)})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s Store) RecordReply(ctx context.Context, actor, id value.ID, reply string) (string, error) {
	if found, err := s.lockIncident(ctx, actor, id); err != nil || !found {
		return "", err
	}
	n, err := s.q.RecordOutreachReply(ctx, sqlc.RecordOutreachReplyParams{
		ID: pgtype.UUID(id), RecipientID: pgtype.UUID(actor), Reply: reply,
	})
	if err != nil {
		return "", err
	}
	if n != 0 {
		return reply, nil
	}
	// A competing reply can win while UPDATE waits. Recheck access even
	// when comparing a retry, without overwriting the first response.
	recorded, err := s.q.ReadCurrentOutreachReply(ctx, sqlc.ReadCurrentOutreachReplyParams{
		ID: pgtype.UUID(id), RecipientID: pgtype.UUID(actor),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return recorded, err
}
