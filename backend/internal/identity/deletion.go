package identity

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	deletionWeb    = "deletion_web"
	deletionMobile = "deletion_mobile"
)

type deletionRecipient struct {
	account pgtype.UUID
	device  pgtype.UUID
	email   string
	locale  string
	purpose string
}

// RequestDeletionChallenge delivers only to the current verified address on mobile.
// On the public surface even unbound requests receive the same email and receipt.
func (s *Service) RequestDeletionChallenge(c *gin.Context, mobile bool) (EmailChallenge, error) {
	ctx := c.Request.Context()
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

	number, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return EmailChallenge{}, err
	}
	code := fmt.Sprintf("%06d", number.Int64())
	var result EmailChallenge
	err = s.transact(ctx, func(q *sqlc.Queries) error {
		if err := s.resolveDeletionRecipient(c.Request, q, &target); err != nil {
			return err
		}
		if s.cfg.Mailer.address == "" {
			return errUnavailable
		}
		var err error
		result, err = s.issueDeletionProof(ctx, q, target, code, c.ClientIP())
		return err
	})
	if err != nil {
		return EmailChallenge{}, err
	}
	if err := s.cfg.Mailer.send(ctx, target.email, code, "account deletion"); err != nil {
		return EmailChallenge{}, err
	}
	return result, nil
}

func (s *Service) resolveDeletionRecipient(request *http.Request, q *sqlc.Queries, target *deletionRecipient) error {
	ctx := request.Context()
	if target.purpose == deletionWeb {
		account, err := q.LockWebDeletionRecipient(ctx, target.email)
		if isMissing(err) {
			// A later registration of this address cannot claim this proof.
			return nil
		}
		target.account = account
		return err
	}
	account, _, installation, err := s.ActiveInstallationInTx(request, q)
	if err != nil {
		return err
	}
	address, err := q.ReadDeletionAddress(ctx, account)
	if err != nil {
		return err
	}
	target.account, target.email, target.locale = account, address.Email, address.Locale
	if installation.Valid {
		target.device = installation
	}
	return nil
}

func (s *Service) issueDeletionProof(ctx context.Context, q *sqlc.Queries, target deletionRecipient, code, ip string) (EmailChallenge, error) {
	emailKey := s.keyedDigest("deletion-send-email", []byte(target.email))
	scopes := []rateScope{
		{key: emailKey, limit: 5, checkResend: true},
		{key: s.keyedDigest("send-ip", []byte(ip)), limit: s.cfg.IPSendsPerHour},
	}
	if target.device.Valid {
		scopes = append(scopes, rateScope{key: s.keyedDigest("send-device", target.device.Bytes[:]), limit: s.cfg.DeviceSendsPerHour})
	}
	at, err := reserveRateEvents(ctx, q, scopes)
	if err != nil {
		return EmailChallenge{}, err
	}
	if err := q.InvalidatePriorDeletionProof(ctx, sqlc.InvalidatePriorDeletionProofParams{
		EmailKey: emailKey, Purpose: target.purpose, InvalidatedAt: at,
	}); err != nil {
		return EmailChallenge{}, err
	}
	id := randomUUID()
	result := EmailChallenge{ID: id.String(), ExpiresAt: at.Time.Add(challengeTTL), ResendAfter: at.Time.Add(resendDelay)}
	err = q.CreateIdentityChallenge(ctx, sqlc.CreateIdentityChallengeParams{
		ID: id, Email: target.email, Locale: target.locale, EmailKey: emailKey, Purpose: target.purpose,
		DeletionAccountID: target.account, CodeDigest: s.keyedDigest("otp", id.Bytes[:], []byte(code)),
		CreatedAt: at, ExpiresAt: timestamp(result.ExpiresAt), ResendAfter: timestamp(result.ResendAfter),
	})
	return result, err
}

// VerifyDeletionInTx locks the current account and consumes exactly one bound proof.
// The caller commits denials that recorded an attempt and rolls back downstream failures.
func (s *Service) VerifyDeletionInTx(c *gin.Context, tx pgx.Tx, mobile bool, id pgtype.UUID, code string) (pgtype.UUID, error) {
	ctx := c.Request.Context()
	q := s.q.WithTx(tx)
	device, ok := optionalUUIDHeader(c.Request.Header.Values("X-Device-ID"))
	if !ok {
		return pgtype.UUID{}, errInvalidInput
	}
	var token string
	if mobile {
		token, ok = bearerToken(c.Request)
		if !ok {
			return pgtype.UUID{}, errAuthRequired
		}
		installation, err := q.ReadDeletionRateDevice(ctx, tokenDigest(token))
		if isMissing(err) {
			return pgtype.UUID{}, errAuthRequired
		}
		if err != nil {
			return pgtype.UUID{}, err
		}
		if installation.Valid {
			device = installation
		}
	}
	// Reserve shared verification scopes before the account lock, like sign-in.
	scopes := []rateScope{{key: s.keyedDigest("verify-ip", []byte(c.ClientIP())), limit: s.cfg.IPVerificationsPerHour}}
	if device.Valid {
		scopes = append(scopes, rateScope{key: s.keyedDigest("verify-device", device.Bytes[:]), limit: s.cfg.DeviceVerificationsPerHour})
	}
	if _, err := reserveRateEvents(ctx, q, scopes); err != nil {
		return pgtype.UUID{}, err
	}
	purpose := deletionWeb
	var expected pgtype.UUID
	if mobile {
		var err error
		expected, _, err = activeAccess(ctx, q, token)
		if err != nil {
			return pgtype.UUID{}, err
		}
		purpose = deletionMobile
	}
	account, err := q.LockDeletionProofOwner(ctx, sqlc.LockDeletionProofOwnerParams{
		ChallengeID: id, Purpose: purpose, ExpectedAccount: expected,
	})
	if isMissing(err) {
		return pgtype.UUID{}, errChallengeInvalid
	}
	if err != nil {
		return pgtype.UUID{}, err
	}
	if _, err := s.lockEmailProof(ctx, q, id, code, purpose); err != nil {
		return pgtype.UUID{}, err
	}
	err = q.ConsumeIdentityChallenge(ctx, sqlc.ConsumeIdentityChallengeParams{ID: id, ConsumedAt: now()})
	return account, err
}

// WriteProblem uses the same wire envelope and retry metadata as sign-in.
func WriteProblem(c *gin.Context, err error) { writeError(c, err) }

// DenyDeletionProof conceals missing and ineligible accounts after verification.
func DenyDeletionProof(c *gin.Context) { writeError(c, errChallengeInvalid) }
