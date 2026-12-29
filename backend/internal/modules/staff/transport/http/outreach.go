package transport

import (
	"net/http"
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type outreachMessage struct {
	Recipient string    `json:"recipient"`
	Type      string    `json:"type"`
	CreatedAt time.Time `json:"created_at"`
	Reply     *string   `json:"reply"`
}
type outreachResponse struct {
	TaskID     value.ID          `json:"task_id"`
	Version    int64             `json:"version"`
	Recipients []string          `json:"recipients"`
	Messages   []outreachMessage `json:"messages"`
}

func presentOutreach(result application.Outreach) outreachResponse {
	out := outreachResponse{TaskID: result.TaskID, Version: result.Version, Recipients: result.Recipients, Messages: []outreachMessage{}}
	for _, message := range result.Messages {
		out.Messages = append(out.Messages, outreachMessage(message))
	}
	return out
}

func (s caseworkHandler) postOutreach(contact bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := application.ParseID(c.Param("id"))
		var body struct {
			TaskID    value.ID `json:"task_id"`
			Recipient string   `json:"recipient"`
			Reason    string   `json:"reason"`
		}
		if !id.Valid || c.Request.URL.RawQuery != "" ||
			!readDirectoryObject(c, 8192, []string{"task_id", "recipient", "reason"}, nil, nil, &body) || !body.TaskID.Valid ||
			(body.Recipient != "reporter" && body.Recipient != "current_assignee") {
			writeStaffError(c, application.ErrInvalidInput)
			return
		}
		reason, ok := application.CleanDirectoryText(body.Reason, 500)
		if !ok {
			writeStaffError(c, application.ErrInvalidInput)
			return
		}
		version, err := cases.ExpectedCaseVersion(c.Request.Header.Values("If-Match"))
		if err != nil {
			writeStaffCaseError(c, err)
			return
		}
		op := "case_remind"
		if contact {
			op = "case_contact"
		}
		cmd := application.Prompt{TaskID: body.TaskID, Recipient: body.Recipient, Reason: reason, Version: version, Contact: contact}
		request, err := s.newDirectoryRequest(c, op, id, cmd)
		if err != nil {
			writeStaffError(c, err)
			return
		}
		result, err := s.ops.PostPrompt(c.Request.Context(), s.credentials(c), id, cmd, request)
		if err != nil {
			writeStaffCaseError(c, err)
			return
		}
		c.JSON(http.StatusCreated, struct {
			ID        value.ID  `json:"id"`
			State     string    `json:"state"`
			CreatedAt time.Time `json:"created_at"`
		}{result.ID, "posted", result.CreatedAt})
	}
}
