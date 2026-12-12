package deletion

import (
	"context"
	"errors"
	"net/http"
	"time"

	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/deletion/internal/transport/http"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
)

func (s *Service) Register(api *gin.RouterGroup, auth Proofs) {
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

func challenge(auth Proofs, mobile bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		receipt, err := transport.Challenge(c, mobile, auth.Start)
		if err != nil {
			httpapi.WriteAuthFailure(c, err)
			return
		}
		c.JSON(http.StatusAccepted, receipt)
	}
}

func (s *Service) confirm(auth Proofs, mobile bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, code, err := transport.ReadDeletionConfirmation(c)
		if err != nil {
			httpapi.WriteAuthFailure(c, err)
			return
		}

		in, err := transport.Request(c, mobile)
		if err != nil {
			httpapi.WriteAuthFailure(c, err)
			return
		}
		receipt, err := s.confirmProof(c.Request.Context(), in, auth, id, code)
		switch {
		case errors.Is(err, ErrNotDeletable):
			httpapi.WriteAuthFailure(c, identity.ErrChallenge)
		case err != nil:
			httpapi.WriteAuthFailure(c, err)
		default:
			c.JSON(http.StatusAccepted, receipt)
		}
	}
}
