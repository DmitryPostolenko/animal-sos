package moderation

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/moderation/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/requestmeta"
	"github.com/gin-gonic/gin"
)

func (s *Service) Register(api *gin.RouterGroup) {
	api.POST("/reports", s.handle("submit"))
	api.POST("/reports/:id/appeal", s.handle("appeal"))
}

func readCommand(c *gin.Context, operation string) (command, bool) {
	var cmd command
	fields := []string{"explanation"}
	if operation == "submit" {
		fields = append(fields, "target_type", "target_id", "reason")
	}
	body, ok := identity.ReadStringObjectLimit(c, 16<<10, fields...)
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
		cmd.ID = parseID(c.Param("id"))
		return cmd, cmd.ID.Valid && cmd.Explanation != nil
	}
	cmd.ID = parseID(body["target_id"])
	cmd.TargetType = body["target_type"]
	cmd.Reason = body["reason"]
	return cmd, cmd.ID.Valid && domain.ValidReport(cmd.TargetType, cmd.Reason)
}

func (s *Service) handle(operation string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		cmd, ok := readCommand(c, operation)
		keys := c.Request.Header.Values("Idempotency-Key")
		if !ok || len(keys) != 1 || !keyPattern.MatchString(keys[0]) {
			fail(c, invalid)
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
		defer cancel()
		out, err := s.submit(ctx, identity.CredentialsFrom(c.Request), operation, keys[0], cmd)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(http.StatusCreated, out)
	}
}

func fail(c *gin.Context, err error) {
	code, status, retry := reportFailure(err)
	var after *int
	if retry > 0 {
		after = &retry
		c.Header("Retry-After", strconv.Itoa(retry))
	}
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message_key": "errors." + strings.ToLower(code), "request_id": requestmeta.ID(c), "field_errors": []any{}, "retry_after_seconds": after}})
}
