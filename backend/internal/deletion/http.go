package deletion

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/gin-gonic/gin"
)

func (s *Service) Register(api *gin.RouterGroup, auth *identity.Service) {
	routes := api.Group("", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	routes.POST("/account-deletion/email/challenge", challenge(auth, false))
	routes.POST("/account-deletion/request", s.confirm(auth, false))
	routes.POST("/me/deletion-request/challenge", challenge(auth, true))
	routes.POST("/me/deletion-request", s.confirm(auth, true))
}

func challenge(auth *identity.Service, mobile bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		receipt, err := auth.RequestDeletionChallenge(c, mobile)
		if err != nil {
			identity.WriteProblem(c, err)
			return
		}
		c.JSON(http.StatusAccepted, receipt)
	}
}

func (s *Service) confirm(auth *identity.Service, mobile bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, code, err := identity.ReadDeletionConfirmation(c)
		if err != nil {
			identity.WriteProblem(c, err)
			return
		}

		receipt, err := s.confirmProof(c.Request.Context(), identity.CredentialsFrom(c.Request), c.Request.Header.Values("X-Device-ID"), c.ClientIP(), auth, mobile, id, code)
		switch {
		case errors.Is(err, ErrNotDeletable):
			identity.DenyDeletionProof(c)
		case err != nil:
			identity.WriteProblem(c, err)
		default:
			c.JSON(http.StatusAccepted, receipt)
		}
	}
}
