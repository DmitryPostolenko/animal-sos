package admin

import (
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) registerResponders(routes *gin.RouterGroup) {
	routes.GET("/responders", s.listResponders)
	routes.GET("/responders/:id", s.getResponder)
	routes.POST("/responders/:id/contact", s.getResponderContact)
	routes.POST("/responders/:id/review", s.reviewResponder)
}

func (s *Service) listResponders(c *gin.Context) {
	listDirectory(s, c, "responder", readStaffResponderPage, func(item staffResponderItem) pgtype.UUID { return item.ID })
}

func (s *Service) getResponder(c *gin.Context) {
	result, err := s.readResponderDetail(c.Request.Context(), s.credentials(c), readUUID(c.Param("id")))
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

	result, err := s.readVerificationContact(c.Request.Context(), s.credentials(c), readUUID(c.Param("id")))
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

	result, err := s.recordResponderReview(c.Request.Context(), s.credentials(c), id, request, command)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
