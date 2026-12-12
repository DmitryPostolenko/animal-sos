package transport

import (
	"context"
	"regexp"
	"time"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	Send    func(context.Context, string, string, string, value.ID) (contract.EmailChallenge, error)
	Verify  func(context.Context, command.Login, string) (command.SessionPair, error)
	Refresh func(context.Context, string, string) (command.SessionPair, error)
	Profile func(context.Context, string) (application.Profile, error)
	Account command.Account
}

var attemptKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

func validVersion(value string) bool {
	return value != "" && utf8.RuneCountInString(value) <= 80
}

func (s Handler) Register(parent *gin.RouterGroup) {
	routes := parent.Group("", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	routes.POST("/auth/email/challenge", s.handleChallenge)
	routes.POST("/auth/email/verify", s.handleVerify)
	routes.POST("/auth/refresh", s.handleRefresh)
	routes.POST("/auth/logout", s.handleLogout(false))
	routes.POST("/auth/logout-all", s.handleLogout(true))
	routes.GET("/me", s.handleProfile)
	routes.PATCH("/me", s.handlePatch)
	routes.POST("/me/policy-acceptance", s.handlePolicyAcceptance)
}
