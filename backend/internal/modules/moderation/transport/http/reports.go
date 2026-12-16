package transport

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/application"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type Service struct{ Reports application.Reports }

type receipt struct {
	ID     value.ID `json:"id"`
	Status string   `json:"status"`
}

var keyPattern = regexp.MustCompile("^[A-Za-z0-9_-]{16,128}$")

func (s *Service) Register(api *gin.RouterGroup) {
	api.POST("/reports", s.handle("submit"))
	api.POST("/reports/:id/appeal", s.handle("appeal"))
}

func readCommand(c *gin.Context, operation string) (application.Command, bool) {
	var cmd application.Command
	fields := []string{"explanation"}
	if operation == "submit" {
		fields = append(fields, "target_type", "target_id", "reason")
	}
	body, ok := httpapi.ReadStringObjectLimit(c, 16<<10, fields...)
	if !ok || c.Request.URL.RawQuery != "" {
		return cmd, false
	}
	if text, supplied := body["explanation"]; supplied {
		if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > 1000 || strings.ContainsFunc(text, func(r rune) bool {
			return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t'
		}) {
			return cmd, false
		}
		cmd.Explanation = &text
	}
	if operation == "appeal" {
		cmd.ID = value.ParseID(c.Param("id"))
		return cmd, cmd.ID.Valid && cmd.Explanation != nil
	}
	cmd.ID = value.ParseID(body["target_id"])
	cmd.TargetType = body["target_type"]
	cmd.Reason = body["reason"]
	return cmd, cmd.ID.Valid && application.ValidReport(cmd.TargetType, cmd.Reason)
}

func (s *Service) handle(operation string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		cmd, ok := readCommand(c, operation)
		keys := c.Request.Header.Values("Idempotency-Key")
		if !ok || len(keys) != 1 || !keyPattern.MatchString(keys[0]) {
			fail(c, application.ErrInvalid)
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
		defer cancel()
		out, err := s.Reports.Submit(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), operation, keys[0], cmd)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(http.StatusCreated, receipt(out))
	}
}

func fail(c *gin.Context, err error) {
	code, status, retry := reportFailure(err)
	httpapi.Problem(c, status, code, retry)
}

func reportFailure(err error) (string, int, int) {
	code, status, retry := "PROVIDER_UNAVAILABLE", 503, 0

	switch {
	case errors.Is(err, application.ErrInvalid):
		code, status = application.ErrInvalid.Error(), 400
	case errors.Is(err, application.ErrNotFound):
		code, status = "NOT_FOUND", 404
	case errors.Is(err, application.ErrReused), errors.Is(err, application.ErrConflict):
		code, status = err.Error(), 409
	case errors.Is(err, application.ErrLimited):
		code, status, retry = application.ErrLimited.Error(), 429, 60
	case errors.Is(err, application.ErrBusy):
		code, status, retry = "REQUEST_IN_PROGRESS", 409, 2
	default:
		if n, k, r := httpapi.AuthFailure(err); n != 0 {
			status, code, retry = n, k, r
		}
	}
	return code, status, retry
}
