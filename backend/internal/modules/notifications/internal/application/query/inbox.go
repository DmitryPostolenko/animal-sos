package query

import (
	"context"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Notice struct {
	ID                    value.ID   `json:"id"`
	Type                  string     `json:"type"`
	CaseID                value.ID   `json:"case_id"`
	ReportID              value.ID   `json:"report_id"`
	CreatedAt             time.Time  `json:"created_at"`
	ReadAt                *time.Time `json:"read_at"`
	ReportReplyKey        *string    `json:"report_reply_key"`
	AccountWarningKey     *string    `json:"account_warning_key,omitempty"`
	EligibilityCaseStatus string     `json:"eligibility_case_status,omitempty"`
}

type Position struct {
	ID        value.ID  `json:"id"`
	CreatedAt time.Time `json:"created_at"`
}

type Page struct {
	Items      []Notice `json:"items"`
	NextCursor *string  `json:"next_cursor"`
}

type Reader interface {
	application.Account
	List(context.Context, value.ID, Position, int) ([]Notice, error)
	Detail(ctx context.Context, actor, id value.ID, status bool) (*Notice, error)
}

type Cursor interface {
	Encode(string, any) string
	Decode(string, string, any) bool
}

type Inbox struct {
	Work   application.Work[Reader]
	Cursor Cursor
}

func (s Inbox) List(ctx context.Context, c identity.Credentials, raw string, limit int) (Page, error) {
	if limit < 1 || limit > 100 {
		return Page{}, application.ErrInvalid
	}
	var result Page
	err := application.Authorized(ctx, s.Work, c, func(ctx context.Context, r Reader, actor value.ID) error {
		scope := "notification-list/v1/" + actor.String()
		var cursor Position
		if raw != "" && (!s.Cursor.Decode(scope, raw, &cursor) || !cursor.ID.Valid || cursor.CreatedAt.IsZero()) {
			return application.ErrInvalid
		}
		rows, err := r.List(ctx, actor, cursor, limit+1)
		if err != nil {
			return err
		}
		if len(rows) > limit {
			row := rows[limit-1]
			next := s.Cursor.Encode(scope, Position{ID: row.ID, CreatedAt: row.CreatedAt})
			if next == "" {
				return application.ErrUnavailable
			}
			result.NextCursor = &next
			rows = rows[:limit]
		}
		if rows == nil {
			rows = []Notice{}
		}
		result.Items = rows
		return nil
	})
	if err != nil {
		return Page{}, err
	}
	return result, nil
}

func (s Inbox) Detail(ctx context.Context, c identity.Credentials, id value.ID, status bool) (Notice, error) {
	var result Notice
	err := application.Authorized(ctx, s.Work, c, func(ctx context.Context, r Reader, actor value.ID) error {
		row, err := r.Detail(ctx, actor, id, status)
		if err != nil {
			return err
		}
		if row == nil {
			return application.ErrMissing
		}
		result = *row
		if !status {
			result.EligibilityCaseStatus = ""
		}
		return nil
	})
	if err != nil {
		return Notice{}, err
	}
	return result, nil
}
