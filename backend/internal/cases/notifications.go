package cases

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Handler) RegisterInbox(api *gin.RouterGroup) {
	api.GET("/notifications", s.listNotifications)
	api.GET("/notifications/:id", s.getNotification)
	api.POST("/notifications/:id/read", s.markNotificationRead)
}

type inAppNotification struct {
	ID                    pgtype.UUID `json:"id"`
	Type                  string      `json:"type"`
	CaseID                pgtype.UUID `json:"case_id"`
	ReportID              pgtype.UUID `json:"report_id"`
	CreatedAt             time.Time   `json:"created_at"`
	ReadAt                *time.Time  `json:"read_at"`
	ReportReplyKey        *string     `json:"report_reply_key"`
	AccountWarningKey     *string     `json:"account_warning_key,omitempty"`
	EligibilityCaseStatus string      `json:"eligibility_case_status,omitempty"`
}

type notificationPosition struct {
	ID        pgtype.UUID        `json:"id"`
	CreatedAt pgtype.Timestamptz `json:"created_at"`
}

func (s *Handler) listNotifications(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	params, limit, valid := readPageQuery(c.Request.URL.RawQuery)
	if !valid {
		writeCaseProblem(c, invalidInput)
		return
	}
	raw := params.Get("cursor")
	s.readRequest(c, true, func(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) (any, error) {
		return s.notificationPage(ctx, q, actor, raw, limit)
	})
}

func (s *Handler) notificationPage(
	ctx context.Context, q *sqlc.Queries, actor pgtype.UUID, raw string, limit int,
) (casePage[inAppNotification], error) {
	result := casePage[inAppNotification]{Items: []inAppNotification{}}
	scope := "notification-list/v1/" + actor.String()
	var cursor notificationPosition
	if raw != "" && (!s.decodeCursor(scope, raw, &cursor) || !cursor.ID.Valid || !cursor.CreatedAt.Valid) {
		return result, invalidInput
	}
	rows, err := q.ReadInAppNotificationPage(ctx, sqlc.ReadInAppNotificationPageParams{
		RecipientID: actor, BeforeTime: cursor.CreatedAt, BeforeID: cursor.ID, PageSize: int32(limit + 1),
	})
	if err != nil {
		return result, err
	}
	if len(rows) > limit {
		row := rows[limit-1]
		next := s.encodeCursor(scope, notificationPosition{ID: row.ID, CreatedAt: row.CreatedAt})
		if next == "" {
			return result, unavailable
		}
		result.NextCursor = &next
		rows = rows[:limit]
	}
	for _, row := range rows {
		result.Items = append(result.Items, notificationView(row.ID, row.Type, row.CaseID, row.ReportID, row.CreatedAt, row.ReadAt, row.ReportReplyKey, row.AccountWarningKey))
	}
	return result, nil
}

func notificationView(
	id pgtype.UUID, kind string, caseID, reportID pgtype.UUID, createdAt, readAt pgtype.Timestamptz, replyKey, warningKey pgtype.Text,
) inAppNotification {
	item := inAppNotification{ID: id, Type: kind, CaseID: caseID, ReportID: reportID, CreatedAt: createdAt.Time.UTC()}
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

func (s *Handler) getNotification(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.readRequest(c, true, func(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) (any, error) {
		row, err := q.ReadInAppNotification(ctx, sqlc.ReadInAppNotificationParams{
			ID: id, RecipientID: actor,
			IncludeCaseStatus: c.GetHeader("X-Animal-SOS-Include-Case-Status") == "true",
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, notFound
		}
		if err != nil {
			return nil, err
		}
		item := notificationView(row.ID, row.Type, row.CaseID, row.ReportID, row.CreatedAt, row.ReadAt, row.ReportReplyKey, row.AccountWarningKey)
		item.EligibilityCaseStatus = row.EligibilityCaseStatus
		return item, nil
	})
}

func (s *Handler) markNotificationRead(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" || c.Request.ContentLength != 0 {
		writeCaseProblem(c, invalidInput)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	defer tx.Rollback(ctx)
	q := sqlc.New(tx)
	actor, err := s.auth.ActiveAccountInTx(c.Request.WithContext(ctx), q)
	if err == nil {
		var updated int64
		updated, err = q.MarkInAppNotificationRead(ctx, sqlc.MarkInAppNotificationReadParams{ID: id, RecipientID: actor})
		if err == nil && updated == 0 {
			err = notFound
		}
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
