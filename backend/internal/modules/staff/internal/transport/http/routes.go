package transport

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
)

type Routes struct {
	Origin     string
	Access     application.Access
	Rules      cases.Rules
	Sessions   application.Sessions
	Grants     application.Grants
	Directory  application.Directory
	Profiles   application.Profiles
	Casework   application.Casework
	Operations application.Operations
	Reviews    application.Reviews
	Moderation application.Moderation
	Media      application.Media
	Deletion   application.Deletion
}

type shared struct {
	origin string
	application.Access
}

type sessionsHandler struct {
	shared
	ops application.Sessions
}

type grantsHandler struct {
	shared
	ops application.Grants
}

type directoryHandler struct {
	shared
	ops application.Directory
}

type profilesHandler struct {
	shared
	ops application.Profiles
}

type caseworkHandler struct {
	shared
	ops       application.Casework
	caseRules cases.Rules
}

type operationsHandler struct {
	shared
	ops application.Operations
}

type reviewsHandler struct {
	shared
	ops application.Reviews
}

type moderationHandler struct {
	shared
	ops application.Moderation
}

type mediaHandler struct {
	shared
	ops application.Media
}

type deletionHandler struct {
	shared
	ops application.Deletion
}

func (r Routes) Register(api *gin.RouterGroup) {
	routes := api.Group("/admin", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	common := shared{origin: r.Origin, Access: r.Access}
	sessions := sessionsHandler{common, r.Sessions}
	routes.POST("/auth/email/challenge", sessions.challenge)
	routes.POST("/auth/email/verify", sessions.verifyEmail)
	routes.POST("/auth/mfa/enroll", sessions.enroll)
	routes.POST("/auth/mfa/verify", sessions.verifyMFA)
	routes.POST("/auth/step-up", sessions.stepUp)
	routes.POST("/auth/logout", sessions.logout)
	routes.GET("/me", sessions.me)
	grantsHandler{common, r.Grants}.registerAccess(routes)
	directoryHandler{common, r.Directory}.registerDirectory(routes)
	profilesHandler{common, r.Profiles}.registerResponders(routes)
	caseworkHandler{common, r.Casework, r.Rules}.registerCases(routes)
	operationsHandler{common, r.Operations}.registerOperations(routes)
	reviewsHandler{common, r.Reviews}.registerReports(routes)
	moderationHandler{common, r.Moderation}.registerModeration(routes)

	deletion := deletionHandler{common, r.Deletion}
	routes.GET("/deletion-jobs", deletion.listDeletionJobs)
	routes.POST("/users/:id/deletion-request", deletion.requestDeletion("user"))
	routes.POST("/cases/:id/deletion-request", deletion.requestDeletion("case"))
	if r.Media.Reader != nil {
		mediaHandler{common, r.Media}.registerMedia(routes)
	}
}

const (
	pendingCookie = "__Host-asos-staff-pending"
	sessionCookie = "__Host-asos-staff-session"
)

var (
	tokenPattern = regexp.MustCompile("^[A-Za-z0-9_-]{43}$")
	otpPattern   = regexp.MustCompile("^[0-9]{6}$")
)

func writeStaffError(c *gin.Context, err error) {
	var problem *application.Failure
	if !errors.As(err, &problem) {
		if status, code, retry := httpapi.AuthFailure(err); status != 0 {
			httpapi.Problem(c, status, code, retry)
			return
		}
		httpapi.Problem(c, 503, "PROVIDER_UNAVAILABLE", 0)
		return
	}
	status := 409
	switch problem.Code {
	case "VALIDATION_FAILED":
		status = 400
	case "AUTH_REQUIRED", "AUTH_CHALLENGE_INVALID", "STAFF_MFA_INVALID":
		status = 401
	case "ACCESS_DENIED", "CSRF_INVALID", "STAFF_STEP_UP_REQUIRED":
		status = 403
	case "NOT_FOUND":
		status = 404
	case "RATE_LIMITED":
		status = 429
	}
	httpapi.Problem(c, status, problem.Code, problem.RetryAfter)
}

func (s shared) sameOrigin(c *gin.Context) bool {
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
	return httpapi.ReadStringObject(c, keys...)
}

func (s shared) credentials(c *gin.Context) application.Credentials {
	return application.Credentials{Session: readStaffCookie(c, sessionCookie), Pending: readStaffCookie(c, pendingCookie),
		SameOrigin: s.sameOrigin(c), CSRF: c.Request.Header.Values("X-CSRF-Token")}
}
