package transport

import (
	"net/http"
	"slices"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/gin-gonic/gin"
)

func (s profilesHandler) registerResponders(routes *gin.RouterGroup) {
	routes.GET("/responders", s.listResponders)
	routes.GET("/responders/:id", s.getResponder)
	routes.POST("/responders/:id/contact", s.getResponderContact)
	routes.POST("/responders/:id/review", s.reviewResponder)
}

func (s profilesHandler) listResponders(c *gin.Context) {
	result, err := s.ops.ListResponders(c.Request.Context(), s.credentials(c), c.Request.URL.RawQuery)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, presentPage(result))
}

func (s profilesHandler) getResponder(c *gin.Context) {
	result, err := s.ops.ReadResponderDetail(c.Request.Context(), s.credentials(c), application.ParseID(c.Param("id")))
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, presentResponder(result))
}

func (s profilesHandler) getResponderContact(c *gin.Context) {
	var command struct {
		Reason string `json:"reason"`
	}
	if !readDirectoryObject(c, 4096, []string{"reason"}, nil, nil, &command) {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	if _, valid := application.CleanDirectoryText(command.Reason, 500); !valid {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}

	result, err := s.ops.ReadVerificationContact(c.Request.Context(), s.credentials(c), application.ParseID(c.Param("id")))
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, staffVerificationContactResponse(result))
}

func readResponderReviewCommand(c *gin.Context) (responderReviewCommand, bool) {
	var command responderReviewCommand
	required := []string{"outcome", "reason"}
	optional := []string{"approved_capabilities", "approved_area_request_id"}
	if !readDirectoryObject(c, 4096, required, optional, nil, &command) {
		return command, false
	}
	var valid bool
	command.Reason, valid = application.CleanDirectoryText(command.Reason, 500)
	if !valid {
		return command, false
	}
	switch command.Outcome {
	case "approved":
		capabilities := command.ApprovedCapabilities
		if len(capabilities) == 0 || len(capabilities) > 16 {
			return command, false
		}
		if !application.ValidContactCapabilities(capabilities) {
			return command, false
		}
		slices.Sort(capabilities)
		if command.ApprovedAreaRequestID != nil {
			proposalID := application.ParseID(*command.ApprovedAreaRequestID)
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

func (s profilesHandler) reviewResponder(c *gin.Context) {
	id := application.ParseID(c.Param("id"))
	command, valid := readResponderReviewCommand(c)
	if !id.Valid || !valid {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	request, err := s.newDirectoryRequest(c, "review_responder", id, command)
	if err != nil {
		writeStaffError(c, err)
		return
	}

	result, err := s.ops.RecordResponderReview(c.Request.Context(), s.credentials(c), id, request, application.ResponderReviewCommand(command))
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, responderReviewResponse{Responder: presentResponder(result.Responder), Review: result.Review})
}
