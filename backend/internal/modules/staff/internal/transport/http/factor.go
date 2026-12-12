package transport

import (
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	"github.com/gin-gonic/gin"
)

func (s sessionsHandler) enroll(c *gin.Context) {
	ctx := c.Request.Context()
	secret, codes, expires, err := s.ops.BeginEnrollment(ctx, s.credentials(c))
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"setup_secret": secret, "recovery_codes": codes, "expires_at": expires})
}

func (s sessionsHandler) verifyMFA(c *gin.Context) {
	body, ok := staffStrings(c, "code", "recovery_code")
	code, recovery := body["code"], body["recovery_code"]
	if !ok || len(body) != 1 || (!otpPattern.MatchString(code) && !application.ValidRecovery(recovery)) {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	ctx := c.Request.Context()
	principal, err := s.ops.VerifySecondFactor(ctx, s.credentials(c), recovery, code)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	setStaffCookie(c, sessionCookie, principal.Token, principal.ExpiresAt)
	setStaffCookie(c, pendingCookie, "", time.Time{})
	c.JSON(http.StatusOK, s.sessionView(principal))
}

func (s sessionsHandler) stepUp(c *gin.Context) {
	body, ok := staffStrings(c, "code")
	if !ok || !otpPattern.MatchString(body["code"]) {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	ctx := c.Request.Context()
	expires, err := s.ops.RefreshStepUp(ctx, s.credentials(c), body)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"expires_at": expires})
}
