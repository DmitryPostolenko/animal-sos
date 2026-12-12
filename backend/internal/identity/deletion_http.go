package identity

import "github.com/gin-gonic/gin"

// RequestDeletionChallenge delivers only to the current verified address on mobile.
// On the public surface even unbound requests receive the same email and receipt.
func (s *Service) RequestDeletionChallenge(c *gin.Context, mobile bool) (EmailChallenge, error) {
	device, ok := optionalUUIDHeader(c.Request.Header.Values("X-Device-ID"))
	if !ok || c.Request.URL.RawQuery != "" {
		return EmailChallenge{}, errInvalidInput
	}
	target := deletionRecipient{purpose: deletionWeb, device: device}
	if mobile {
		target.purpose = deletionMobile
		if c.Request.ContentLength != 0 || len(c.Request.TransferEncoding) != 0 {
			return EmailChallenge{}, errInvalidInput
		}
	} else {
		body, valid := ReadStringObject(c, "email", "locale")
		email, normalized := NormalizeEmail(body["email"])
		if !valid || !normalized || !validLocale(body["locale"]) {
			return EmailChallenge{}, errInvalidInput
		}
		target.email, target.locale = email, body["locale"]
	}

	return s.sendDeletionProof(c.Request.Context(), CredentialsFrom(c.Request), c.ClientIP(), target)
}

// WriteProblem uses the same wire envelope and retry metadata as sign-in.
func WriteProblem(c *gin.Context, err error) { writeError(c, err) }

// DenyDeletionProof conceals missing and ineligible accounts after verification.
func DenyDeletionProof(c *gin.Context) { writeError(c, errChallengeInvalid) }
