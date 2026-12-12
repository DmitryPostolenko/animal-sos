package transport

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/application"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
)

func Register(api *gin.RouterGroup, auth identity.StartDeletion, s application.Confirmation) {
	routes := api.Group("", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	routes.POST("/account-deletion/email/challenge", challenge(auth, false))
	routes.POST("/account-deletion/request", confirm(s, false))
	routes.POST("/me/deletion-request/challenge", challenge(auth, true))
	routes.POST("/me/deletion-request", confirm(s, true))
}

func challenge(auth identity.StartDeletion, mobile bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		receipt, err := Challenge(c, mobile, auth)
		if err != nil {
			httpapi.WriteAuthFailure(c, err)
			return
		}
		c.JSON(http.StatusAccepted, receipt)
	}
}

func confirm(s application.Confirmation, mobile bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, code, err := ReadDeletionConfirmation(c)
		if err != nil {
			httpapi.WriteAuthFailure(c, err)
			return
		}

		in, err := Request(c, mobile)
		if err != nil {
			httpapi.WriteAuthFailure(c, err)
			return
		}
		receipt, err := s.Confirm(c.Request.Context(), in, id, code)
		switch {
		case errors.Is(err, contract.ErrNotDeletable):
			httpapi.WriteAuthFailure(c, identity.ErrChallenge)
		case err != nil:
			httpapi.WriteAuthFailure(c, err)
		default:
			c.JSON(http.StatusAccepted, receipt)
		}
	}
}
