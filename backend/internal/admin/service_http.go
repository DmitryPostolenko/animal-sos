package admin

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/media"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/requestmeta"
	"github.com/gin-gonic/gin"
)

func (s *Service) Register(api *gin.RouterGroup, mediaStore media.ObjectStore, erasure *deletion.Service) {
	routes := api.Group("/admin", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	routes.POST("/auth/email/challenge", s.challenge)
	routes.POST("/auth/email/verify", s.verifyEmail)
	routes.POST("/auth/mfa/enroll", s.enroll)
	routes.POST("/auth/mfa/verify", s.verifyMFA)
	routes.POST("/auth/step-up", s.stepUp)
	routes.POST("/auth/logout", s.logout)
	routes.GET("/me", s.me)
	s.registerAccess(routes)
	s.registerDirectory(routes)
	s.registerResponders(routes)
	s.registerCases(routes)
	s.registerOperations(routes)
	s.registerReports(routes)
	s.registerModeration(routes)
	routes.GET("/deletion-jobs", s.listDeletionJobs)
	routes.POST("/users/:id/deletion-request", s.requestDeletion(erasure, "user"))
	routes.POST("/cases/:id/deletion-request", s.requestDeletion(erasure, "case"))
	if mediaStore != nil {
		s.registerMedia(routes, mediaStore)
	}
}

func writeStaffError(c *gin.Context, err error) {
	var problem *staffProblem
	if !errors.As(err, &problem) {
		problem = &staffProblem{status: 503, code: "PROVIDER_UNAVAILABLE"}
	}
	var retry *int
	if problem.retryAfter > 0 {
		retry = &problem.retryAfter
		c.Header("Retry-After", strconv.Itoa(*retry))
	}
	c.JSON(problem.status, gin.H{"error": gin.H{
		"code":                problem.code,
		"message_key":         "errors." + strings.ToLower(problem.code),
		"request_id":          requestmeta.ID(c),
		"field_errors":        []any{},
		"retry_after_seconds": retry,
	}})
}

func (s *Service) sameOrigin(c *gin.Context) bool {
	values := c.Request.Header.Values("Origin")
	return len(values) == 1 && values[0] == s.origin
}

func readStaffCookie(c *gin.Context, name string) string {
	cookies := c.Request.CookiesNamed(name)
	if len(cookies) != 1 || !tokenPattern.MatchString(cookies[0].Value) {
		return ""
	}
	return cookies[0].Value
}

func setStaffCookie(c *gin.Context, name, token string, expires time.Time) {
	cookie := &http.Cookie{
		Name: name, Value: token, Path: "/", Expires: expires,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	}
	if token == "" {
		cookie.Expires = time.Unix(0, 0).UTC()
		cookie.MaxAge = -1
	}
	http.SetCookie(c.Writer, cookie)
}

func staffStrings(c *gin.Context, keys ...string) (map[string]string, bool) {
	return identity.ReadStringObject(c, keys...)
}

func (s *Service) credentials(c *gin.Context) staffCredentials {
	return staffCredentials{session: readStaffCookie(c, sessionCookie), pending: readStaffCookie(c, pendingCookie),
		sameOrigin: s.sameOrigin(c), csrf: c.Request.Header.Values("X-CSRF-Token")}
}
