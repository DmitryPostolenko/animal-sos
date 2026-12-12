package transport

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application/command"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

var deviceLocalePattern = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$`)

func (s Handler) RegisterDevices(api *gin.RouterGroup) {
	api.POST("/devices", s.registerDevice)
	api.DELETE("/devices/:id", s.unregisterDevice)
}

func readDeviceRegistration(c *gin.Context) (command.Registration, bool) {

	fields, ok := httpapi.ReadStrictStringObject(c, 32<<10, "device_id", "platform", "locale", "provider_token")
	if !ok {
		return command.Registration{}, false
	}
	cmd := command.Registration{DeviceID: value.ParseID(fields["device_id"]), Platform: fields["platform"], Locale: fields["locale"], Token: fields["provider_token"]}
	tokenLength := utf8.RuneCountInString(cmd.Token)
	valid := cmd.DeviceID.Valid && (cmd.Platform == "android" || cmd.Platform == "ios") &&
		len(cmd.Locale) <= 35 && deviceLocalePattern.MatchString(cmd.Locale) &&
		tokenLength > 0 && tokenLength <= 4096 && !strings.ContainsFunc(cmd.Token, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	})
	return cmd, valid
}

func (s Handler) registerDevice(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	cmd, valid := readDeviceRegistration(c)
	if !valid || c.Request.URL.RawQuery != "" {
		writeProblem(c, application.ErrInvalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	result, err := s.Devices.Bind(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), cmd)
	if err != nil {
		writeProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s Handler) unregisterDevice(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := value.ParseID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" || c.Request.ContentLength != 0 {
		writeProblem(c, application.ErrInvalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	err := s.Devices.Unbind(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), id)
	if err != nil {
		writeProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
