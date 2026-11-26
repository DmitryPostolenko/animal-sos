package deletion

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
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

		ctx := c.Request.Context()
		var receipt Receipt
		var denial error
		err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
			account, err := auth.VerifyDeletionInTx(c, tx, mobile, id, code)
			if err != nil {
				if status, _, _ := identity.Problem(err); status >= 400 && status < 500 {
					// Commit failed proof attempts and rate reservations before replying.
					denial = err
					return nil
				}
				return err
			}
			receipt, err = s.StartAccountTx(ctx, tx, account)
			return err
		})
		switch {
		case errors.Is(err, ErrNotDeletable):
			identity.DenyDeletionProof(c)
		case err != nil:
			identity.WriteProblem(c, err)
		case denial != nil:
			identity.WriteProblem(c, denial)
		default:
			c.JSON(http.StatusAccepted, receipt)
		}
	}
}
