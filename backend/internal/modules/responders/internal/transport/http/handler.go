package transport

import (
	"context"
	"errors"
	"net/http"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/application/query"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	Profiles command.Profiles
	Lookup   query.Profile
}

func (h Handler) Register(api *gin.RouterGroup) {
	api.POST("/responders/application", h.apply)
	api.POST("/me/pilot-onboarding", h.onboard)
	api.GET("/me/responder-profile", h.getProfile)
	api.PATCH("/me/responder-profile", h.patchProfile)
}

func (h Handler) apply(c *gin.Context) {
	write(c, http.StatusCreated, readApplication, h.Profiles.Apply)
}

func (h Handler) onboard(c *gin.Context) {
	write(c, http.StatusOK, readPilotOnboarding, h.Profiles.Onboard)
}

func (h Handler) patchProfile(c *gin.Context) { write(c, http.StatusOK, readPatch, h.Profiles.Patch) }

func write[T any](c *gin.Context, status int, parse func([]byte) (T, bool), run func(context.Context, identity.Credentials, string, T) (application.Profile, error)) {
	raw, key, ok := readCommand(c)
	in, valid := parse(raw)
	if !ok || !valid {
		writeProblem(c, application.ErrInvalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	result, err := run(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), key, in)
	respond(c, status, result, err)
}

func (h Handler) getProfile(c *gin.Context) {
	if c.Request.URL.RawQuery != "" {
		writeProblem(c, application.ErrInvalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	result, err := h.Lookup.Read(ctx, identity.Bearer(c.Request.Header.Values("Authorization")))
	respond(c, http.StatusOK, result, err)
}

func respond(c *gin.Context, status int, result application.Profile, err error) {
	if err != nil {
		writeProblem(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(status, result)
}

func writeProblem(c *gin.Context, err error) {
	c.Header("Cache-Control", "private, no-store")
	switch {
	case errors.Is(err, application.ErrInvalid):
		httpapi.Problem(c, 400, "VALIDATION_FAILED", 0)
	case errors.Is(err, application.ErrArea):
		httpapi.Problem(c, 400, "OUTSIDE_SERVICE_AREA", 0)
	case errors.Is(err, application.ErrReused):
		httpapi.Problem(c, 409, "IDEMPOTENCY_KEY_REUSED", 0)
	case errors.Is(err, application.ErrConflict):
		httpapi.Problem(c, 409, "RESPONDER_APPLICATION_CONFLICT", 0)
	case errors.Is(err, application.ErrBusy):
		httpapi.Problem(c, 409, "REQUEST_IN_PROGRESS", 2)
	default:
		if status, code, retry := httpapi.AuthFailure(err); status != 0 {
			httpapi.Problem(c, status, code, retry)
			return
		}
		httpapi.Problem(c, 503, "PROVIDER_UNAVAILABLE", 0)
	}
}
