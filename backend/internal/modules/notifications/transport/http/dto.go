package transport

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type noticeResponse struct {
	ID                    value.ID   `json:"id"`
	Type                  string     `json:"type"`
	CaseID                value.ID   `json:"case_id"`
	ReportID              value.ID   `json:"report_id"`
	CreatedAt             time.Time  `json:"created_at"`
	ReadAt                *time.Time `json:"read_at"`
	ReportReplyKey        *string    `json:"report_reply_key"`
	AccountWarningKey     *string    `json:"account_warning_key,omitempty"`
	EligibilityCaseStatus string     `json:"eligibility_case_status,omitempty"`
	OutreachReply         string     `json:"outreach_reply,omitempty"`
}

type inboxPageResponse struct {
	Items      []noticeResponse `json:"items"`
	NextCursor *string          `json:"next_cursor"`
}

type deviceResponse struct {
	ID        value.ID  `json:"id"`
	DeviceID  value.ID  `json:"device_id"`
	Platform  string    `json:"platform"`
	Locale    string    `json:"locale"`
	State     string    `json:"state"`
	UpdatedAt time.Time `json:"updated_at"`
}

func inboxPage(page query.Page) inboxPageResponse {
	var items []noticeResponse
	if page.Items != nil {
		items = make([]noticeResponse, len(page.Items))
		for i, item := range page.Items {
			items[i] = noticeResponse(item)
		}
	}
	return inboxPageResponse{Items: items, NextCursor: page.NextCursor}
}
