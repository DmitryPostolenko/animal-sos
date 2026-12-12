package cases

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/gin-gonic/gin"
)

func (s *DeviceHandler) RegisterDevices(api *gin.RouterGroup) {
	api.POST("/devices", s.registerDevice)
	api.DELETE("/devices/:id", s.unregisterDevice)
}

func readDeviceRegistration(c *gin.Context) (deviceRegistration, bool) {
	raw, ok := readPrivateCaseJSON(c)
	var cmd deviceRegistration
	var deviceID string
	if !ok || !decodeCreateObject(raw, map[string]createField{
		"device_id":      {target: &deviceID},
		"platform":       {target: &cmd.platform},
		"locale":         {target: &cmd.locale},
		"provider_token": {target: &cmd.token},
	}) {
		return cmd, false
	}
	cmd.deviceID = caseUUID(deviceID)
	tokenLength := utf8.RuneCountInString(cmd.token)
	valid := cmd.deviceID.Valid && (cmd.platform == "android" || cmd.platform == "ios") &&
		len(cmd.locale) <= 35 && deviceLocalePattern.MatchString(cmd.locale) &&
		tokenLength > 0 && tokenLength <= 4096 && !strings.ContainsFunc(cmd.token, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	})
	return cmd, valid
}

func (s *DeviceHandler) registerDevice(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	cmd, valid := readDeviceRegistration(c)
	if !valid || c.Request.URL.RawQuery != "" {
		writeCaseProblem(c, invalidInput)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	result, err := s.bindDevice(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), cmd)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *DeviceHandler) unregisterDevice(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" || c.Request.ContentLength != 0 {
		writeCaseProblem(c, invalidInput)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	err := s.unbindDevice(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), id)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
