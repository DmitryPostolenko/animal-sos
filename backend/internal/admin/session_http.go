package admin

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func (s *Service) challenge(c *gin.Context) {
	if !s.sameOrigin(c) {
		writeStaffError(c, errCSRFInvalid)
		return
	}
	body, ok := staffStrings(c, "email", "locale")
	if !ok {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	challenge, err := s.email.StartStaffEmail(ctx, body["email"], body["locale"], c.ClientIP())
	if err != nil {
		writeStaffError(c, emailError(err))
		return
	}
	token := newStaffToken()
	err = s.storeChallenge(ctx, token, challenge.ID, challenge.ExpiresAt)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	setStaffCookie(c, pendingCookie, token, challenge.ExpiresAt)
	c.JSON(http.StatusAccepted, gin.H{
		"challenge_id": challenge.ID, "expires_at": challenge.ExpiresAt,
		"resend_after": challenge.ResendAfter, "csrf_token": s.csrf(token),
	})
}

func (s *Service) verifyEmail(c *gin.Context) {
	body, ok := staffStrings(c, "challenge_id", "code")
	challengeID := readUUID(body["challenge_id"])
	if !ok || !challengeID.Valid || !otpPattern.MatchString(body["code"]) {
		writeStaffError(c, errInvalidInput)
		return
	}
	token := readStaffCookie(c, pendingCookie)
	if token == "" {
		writeStaffError(c, errChallengeInvalid)
		return
	}
	if err := s.checkCSRF(s.credentials(c), token); err != nil {
		writeStaffError(c, err)
		return
	}

	ctx := c.Request.Context()
	state, nextToken, expires, err := s.advanceEmailChallenge(ctx, c.ClientIP(), token, challengeID, body)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	setStaffCookie(c, pendingCookie, nextToken, expires)
	c.JSON(http.StatusOK, gin.H{"state": state, "expires_at": expires, "csrf_token": s.csrf(nextToken)})
}

func (s *Service) sessionView(principal staffPrincipal) gin.H {
	return gin.H{
		"user_id": principal.AccountID.String(), "roles": principal.Roles,
		"expires_at": principal.ExpiresAt, "csrf_token": s.csrf(principal.Token),
	}
}

func (s *Service) me(c *gin.Context) {
	principal, err := s.currentPrincipal(c.Request.Context(), s.credentials(c))
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, s.sessionView(principal))
}

func (s *Service) logout(c *gin.Context) {
	ctx := c.Request.Context()
	err := s.endSession(ctx, s.credentials(c))
	if err != nil {
		writeStaffError(c, err)
		return
	}
	setStaffCookie(c, sessionCookie, "", time.Time{})
	c.Status(http.StatusNoContent)
}
