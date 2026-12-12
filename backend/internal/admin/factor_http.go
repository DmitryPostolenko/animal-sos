package admin

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func (s *Service) enroll(c *gin.Context) {
	ctx := c.Request.Context()
	secret, codes, expires, err := s.beginEnrollment(ctx, s.credentials(c))
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"setup_secret": secret, "recovery_codes": codes, "expires_at": expires})
}

func (s *Service) verifyMFA(c *gin.Context) {
	body, ok := staffStrings(c, "code", "recovery_code")
	code, recovery := body["code"], body["recovery_code"]
	if !ok || len(body) != 1 || (!otpPattern.MatchString(code) && !validRecovery(recovery)) {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	principal, err := s.verifySecondFactor(ctx, s.credentials(c), recovery, code)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	setStaffCookie(c, sessionCookie, principal.Token, principal.ExpiresAt)
	setStaffCookie(c, pendingCookie, "", time.Time{})
	c.JSON(http.StatusOK, s.sessionView(principal))
}

func (s *Service) stepUp(c *gin.Context) {
	body, ok := staffStrings(c, "code")
	if !ok || !otpPattern.MatchString(body["code"]) {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	expires, err := s.refreshStepUp(ctx, s.credentials(c), body)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"expires_at": expires})
}
