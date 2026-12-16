package transport

import (
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
)

func (s Handler) handleProfile(c *gin.Context) {
	token, ok := bearerToken(c.Request)
	if !ok {
		httpapi.WriteAuthFailure(c, contract.ErrRequired)
		return
	}
	result, err := s.Profile(c.Request.Context(), token)
	if err != nil {
		httpapi.WriteAuthFailure(c, err)
		return
	}
	c.JSON(http.StatusOK, profileResponse(result))
}

func (s Handler) handlePatch(c *gin.Context) {
	token, ok := bearerToken(c.Request)
	if !ok {
		httpapi.WriteAuthFailure(c, contract.ErrRequired)
		return
	}
	patch, ok := readProfilePatch(c)
	if !ok {
		httpapi.WriteAuthFailure(c, contract.ErrInvalid)
		return
	}
	result, err := s.Account.Update(c.Request.Context(), token, patch)
	if err != nil {
		httpapi.WriteAuthFailure(c, err)
		return
	}
	c.JSON(http.StatusOK, profileResponse(result))
}

func (s Handler) handlePolicyAcceptance(c *gin.Context) {
	body, ok := httpapi.ReadStringObject(c, "terms_version", "privacy_version")
	terms, privacy := body["terms_version"], body["privacy_version"]
	if !ok || !validVersion(terms) || !validVersion(privacy) {
		httpapi.WriteAuthFailure(c, contract.ErrInvalid)
		return
	}
	err := s.Account.Accept(c.Request.Context(), CredentialsFrom(c.Request), terms, privacy)
	if err != nil {
		httpapi.WriteAuthFailure(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func readProfilePatch(c *gin.Context) (application.ProfilePatch, bool) {
	body, ok := httpapi.ReadStringObject(c, "display_name", "locale")
	if !ok || len(body) == 0 {
		return application.ProfilePatch{}, false
	}
	var result application.ProfilePatch
	if name, supplied := body["display_name"]; supplied {
		if strings.ContainsFunc(name, unicode.IsControl) {
			return application.ProfilePatch{}, false
		}
		name = strings.TrimSpace(name)
		if name == "" || utf8.RuneCountInString(name) > 80 {
			return application.ProfilePatch{}, false
		}
		result.DisplayName = &name
	}
	if locale, supplied := body["locale"]; supplied {
		if !contract.ValidLocale(locale) {
			return application.ProfilePatch{}, false
		}
		result.Locale = &locale
	}
	return result, true
}
