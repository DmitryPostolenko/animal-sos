package identity

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/requestmeta"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) Register(parent *gin.RouterGroup) {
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

func (s *Service) handleChallenge(c *gin.Context) {
	body, ok := ReadStringObject(c, "email", "locale")
	email, validEmail := NormalizeEmail(body["email"])
	device, validDevice := optionalUUIDHeader(c.Request.Header.Values("X-Device-ID"))
	if !ok || !validEmail || !validLocale(body["locale"]) || !validDevice {
		writeError(c, errInvalidInput)
		return
	}
	result, err := s.startChallenge(c.Request.Context(), email, body["locale"], c.ClientIP(), device)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, result)
}

func (s *Service) handleVerify(c *gin.Context) {
	body, ok := ReadStringObject(c, "challenge_id", "code", "terms_version", "privacy_version", "device_id")
	id := parseUUID(body["challenge_id"])
	var device pgtype.UUID
	if value, supplied := body["device_id"]; supplied {
		device = parseUUID(value)
		if !device.Valid {
			writeError(c, errInvalidInput)
			return
		}
	}
	if !ok || !id.Valid || !codePattern.MatchString(body["code"]) ||
		!validVersion(body["terms_version"]) || !validVersion(body["privacy_version"]) {
		writeError(c, errInvalidInput)
		return
	}
	result, err := s.verify(c.Request.Context(), verifyInput{
		ID: id, Code: body["code"], TermsVersion: body["terms_version"], PrivacyVersion: body["privacy_version"], DeviceID: device,
	}, c.ClientIP())
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *Service) handleRefresh(c *gin.Context) {
	body, ok := ReadStringObject(c, "refresh_token")
	keys := c.Request.Header.Values("Idempotency-Key")
	if !ok || !tokenPattern.MatchString(body["refresh_token"]) || len(keys) != 1 || !attemptKeyPattern.MatchString(keys[0]) {
		writeError(c, errInvalidInput)
		return
	}
	result, err := s.refresh(c.Request.Context(), body["refresh_token"], keys[0])
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *Service) handleLogout(all bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := bearerToken(c.Request)
		if !ok {
			writeError(c, errAuthRequired)
			return
		}
		if err := s.logout(c.Request.Context(), token, all); err != nil {
			writeError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}

func (s *Service) handleProfile(c *gin.Context) {
	token, ok := bearerToken(c.Request)
	if !ok {
		writeError(c, errAuthRequired)
		return
	}
	result, err := s.readProfile(c.Request.Context(), token)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *Service) handlePatch(c *gin.Context) {
	token, ok := bearerToken(c.Request)
	if !ok {
		writeError(c, errAuthRequired)
		return
	}
	patch, ok := readProfilePatch(c)
	if !ok {
		writeError(c, errInvalidInput)
		return
	}
	result, err := s.updateProfile(c.Request.Context(), token, patch)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *Service) handlePolicyAcceptance(c *gin.Context) {
	body, ok := ReadStringObject(c, "terms_version", "privacy_version")
	terms, privacy := body["terms_version"], body["privacy_version"]
	if !ok || !validVersion(terms) || !validVersion(privacy) {
		writeError(c, errInvalidInput)
		return
	}
	err := s.acceptPolicy(c.Request.Context(), CredentialsFrom(c.Request), terms, privacy)
	if err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func writeError(c *gin.Context, err error) {
	var problem *requestError
	if !errors.As(err, &problem) {
		problem = errUnavailable
	}
	var retryAfter *int
	if problem.retryAfter > 0 {
		retryAfter = &problem.retryAfter
		c.Header("Retry-After", strconv.Itoa(problem.retryAfter))
	}
	c.JSON(problem.status, gin.H{"error": gin.H{
		"code": problem.code, "message_key": "errors." + strings.ToLower(problem.code),
		"request_id": requestmeta.ID(c), "field_errors": []any{}, "retry_after_seconds": retryAfter,
	}})
}

// RequireActiveAccount validates a mobile bearer session and writes a safe denial.
func (s *Service) RequireActiveAccount(c *gin.Context) (pgtype.UUID, bool) {
	request := c.Request
	token, ok := bearerToken(request)
	if !ok {
		writeError(c, errAuthRequired)
		return pgtype.UUID{}, false
	}
	account, err := s.authenticate(request.Context(), token)
	if err != nil {
		writeError(c, err)
		return pgtype.UUID{}, false
	}
	return account, true
}

func readProfilePatch(c *gin.Context) (profilePatch, bool) {
	body, ok := ReadStringObject(c, "display_name", "locale")
	if !ok || len(body) == 0 {
		return profilePatch{}, false
	}
	var result profilePatch
	if name, supplied := body["display_name"]; supplied {
		if strings.ContainsFunc(name, unicode.IsControl) {
			return profilePatch{}, false
		}
		name = strings.TrimSpace(name)
		if name == "" || utf8.RuneCountInString(name) > 80 {
			return profilePatch{}, false
		}
		result.DisplayName = pgtype.Text{String: name, Valid: true}
	}
	if locale, supplied := body["locale"]; supplied {
		if !validLocale(locale) {
			return profilePatch{}, false
		}
		result.Locale = pgtype.Text{String: locale, Valid: true}
	}
	return result, true
}

// These requests are flat objects with string members. Read one member at a
// time so duplicate names, explicit nulls and unknown fields are rejected.
func ReadStringObject(c *gin.Context, allowed ...string) (map[string]string, bool) {
	return ReadStringObjectLimit(c, 4096, allowed...)
}

// ReadStringObjectLimit applies the same strict decoding to larger bounded commands.
func ReadStringObjectLimit(c *gin.Context, maxBytes int64, allowed ...string) (map[string]string, bool) {
	contentType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || contentType != "application/json" {
		return nil, false
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes))
	if err != nil || !utf8.Valid(body) {
		return nil, false
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return nil, false
	}
	result := make(map[string]string, len(allowed))
	for decoder.More() {
		token, err := decoder.Token()
		name, isString := token.(string)
		if err != nil || !isString {
			return nil, false
		}
		_, seen := result[name]
		if seen || !allowedField(name, allowed) {
			return nil, false
		}
		var value *string
		if err := decoder.Decode(&value); err != nil || value == nil {
			return nil, false
		}
		result[name] = *value
	}
	end, err := decoder.Token()
	if err != nil || end != json.Delim('}') {
		return nil, false
	}
	_, err = decoder.Token()
	return result, err == io.EOF
}

func bearerToken(request *http.Request) (string, bool) {
	values := request.Header.Values("Authorization")
	if len(values) != 1 {
		return "", false
	}
	scheme, token, found := strings.Cut(values[0], " ")
	return token, found && strings.EqualFold(scheme, "Bearer") && tokenPattern.MatchString(token)
}

func CredentialsFrom(request *http.Request) Credentials {
	token, ok := bearerToken(request)
	if !ok {
		token = ""
	}
	return Credentials{supplied: len(request.Header.Values("Authorization")) != 0, token: token}
}
