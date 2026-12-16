package transport

import (
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

func (s Handler) handleChallenge(c *gin.Context) {
	body, ok := httpapi.ReadStringObject(c, "email", "locale")
	device, validDevice := contract.OptionalDevice(c.Request.Header.Values("X-Device-ID"))
	if !ok || !validDevice {
		httpapi.WriteAuthFailure(c, contract.ErrInvalid)
		return
	}
	result, err := s.Send(c.Request.Context(), body["email"], body["locale"], c.ClientIP(), device)
	if err != nil {
		httpapi.WriteAuthFailure(c, err)
		return
	}
	c.JSON(http.StatusAccepted, result)
}

func (s Handler) handleVerify(c *gin.Context) {
	body, ok := httpapi.ReadStringObject(c, "challenge_id", "code", "terms_version", "privacy_version", "device_id")
	id := value.ParseID(body["challenge_id"])
	var device value.ID
	if raw, supplied := body["device_id"]; supplied {
		device = value.ParseID(raw)
		if !device.Valid {
			httpapi.WriteAuthFailure(c, contract.ErrInvalid)
			return
		}
	}
	if !ok || !id.Valid || !contract.ValidCode(body["code"]) ||
		!validVersion(body["terms_version"]) || !validVersion(body["privacy_version"]) {
		httpapi.WriteAuthFailure(c, contract.ErrInvalid)
		return
	}
	result, err := s.Verify(c.Request.Context(), command.Login{
		ID: id, Code: body["code"], TermsVersion: body["terms_version"], PrivacyVersion: body["privacy_version"], DeviceID: device,
	}, c.ClientIP())
	if err != nil {
		httpapi.WriteAuthFailure(c, err)
		return
	}
	c.JSON(http.StatusOK, sessionResponse(result))
}

func (s Handler) handleRefresh(c *gin.Context) {
	body, ok := httpapi.ReadStringObject(c, "refresh_token")
	keys := c.Request.Header.Values("Idempotency-Key")
	if !ok || !contract.ValidToken(body["refresh_token"]) || len(keys) != 1 || !attemptKeyPattern.MatchString(keys[0]) {
		httpapi.WriteAuthFailure(c, contract.ErrInvalid)
		return
	}
	result, err := s.Refresh(c.Request.Context(), body["refresh_token"], keys[0])
	if err != nil {
		httpapi.WriteAuthFailure(c, err)
		return
	}
	c.JSON(http.StatusOK, sessionResponse(result))
}

func (s Handler) handleLogout(all bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := bearerToken(c.Request)
		if !ok {
			httpapi.WriteAuthFailure(c, contract.ErrRequired)
			return
		}
		if err := s.Account.Logout(c.Request.Context(), token, all); err != nil {
			httpapi.WriteAuthFailure(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}

func bearerToken(request *http.Request) (string, bool) {
	token := CredentialsFrom(request).Token()
	return token, token != ""
}

func CredentialsFrom(request *http.Request) contract.Credentials {
	return contract.Bearer(request.Header.Values("Authorization"))
}
