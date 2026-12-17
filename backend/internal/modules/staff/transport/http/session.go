package transport

import (
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/gin-gonic/gin"
)

func (s sessionsHandler) challenge(c *gin.Context) {
	if !s.sameOrigin(c) {
		writeStaffError(c, application.ErrCSRFInvalid)
		return
	}
	body, ok := staffStrings(c, "email", "locale")
	if !ok {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	ctx := c.Request.Context()
	challenge, token, err := s.ops.Challenge(ctx, body["email"], body["locale"], c.ClientIP())
	if err != nil {
		writeStaffError(c, err)
		return
	}
	setStaffCookie(c, pendingCookie, token, challenge.ExpiresAt)
	c.JSON(http.StatusAccepted, gin.H{
		"challenge_id": challenge.ID, "expires_at": challenge.ExpiresAt,
		"resend_after": challenge.ResendAfter, "csrf_token": s.ops.CSRF(token),
	})
}

func (s sessionsHandler) verifyEmail(c *gin.Context) {
	body, ok := staffStrings(c, "challenge_id", "code")
	challengeID := application.ParseID(body["challenge_id"])
	if !ok || !challengeID.Valid || !otpPattern.MatchString(body["code"]) {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	token := readStaffCookie(c, pendingCookie)
	if token == "" {
		writeStaffError(c, application.ErrChallengeInvalid)
		return
	}
	if err := s.ops.CheckCSRF(s.credentials(c), token); err != nil {
		writeStaffError(c, err)
		return
	}

	ctx := c.Request.Context()
	state, nextToken, expires, err := s.ops.AdvanceEmailChallenge(ctx, c.ClientIP(), token, challengeID, body)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	setStaffCookie(c, pendingCookie, nextToken, expires)
	c.JSON(http.StatusOK, gin.H{"state": state, "expires_at": expires, "csrf_token": s.ops.CSRF(nextToken)})
}

func (s sessionsHandler) sessionView(principal application.Principal) gin.H {
	return gin.H{
		"user_id": principal.AccountID.String(), "roles": mapItems(principal.Roles, presentRole),
		"expires_at": principal.ExpiresAt, "csrf_token": s.ops.CSRF(principal.Token),
	}
}

func (s sessionsHandler) me(c *gin.Context) {
	principal, err := s.ops.CurrentPrincipal(c.Request.Context(), s.credentials(c))
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, s.sessionView(principal))
}

func (s sessionsHandler) logout(c *gin.Context) {
	ctx := c.Request.Context()
	err := s.ops.EndSession(ctx, s.credentials(c))
	if err != nil {
		writeStaffError(c, err)
		return
	}
	setStaffCookie(c, sessionCookie, "", time.Time{})
	c.Status(http.StatusNoContent)
}
