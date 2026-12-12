package command

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

const (
	mobile         = "mobile"
	staff          = "staff"
	deletionWeb    = "deletion_web"
	deletionMobile = "deletion_mobile"
	challengeTTL   = 10 * time.Minute
	resendDelay    = time.Minute
)

type ChallengeStore interface {
	RateStore
	query.AccessReader
	WebRecipient(context.Context, string) (value.ID, error)
	Address(context.Context, value.ID) (string, string, error)
	Invalidate(context.Context, []byte, string, time.Time) error
	SaveChallenge(context.Context, Challenge) error
}

type Mailer interface {
	Enabled() bool
	Send(context.Context, string, string, string) error
}

type Challenge struct {
	ID, Account                       value.ID
	Email, Locale, Purpose            string
	EmailKey, CodeDigest              []byte
	CreatedAt, ExpiresAt, ResendAfter time.Time
}

type source struct {
	Credentials contract.Credentials
	IP          string
	Device      value.ID
}

type Send struct {
	Work    application.Work[ChallengeStore]
	Proofs  Proofs
	Mailer  Mailer
	NewCode func() (string, error)
	NewID   func() value.ID
}

func (s Send) Mobile(ctx context.Context, email, locale, ip string, device value.ID) (contract.EmailChallenge, error) {
	return s.send(ctx, source{Device: device, IP: ip}, Challenge{Email: email, Locale: locale, Purpose: mobile})
}

func (s Send) Staff(ctx context.Context, email, locale, ip string) (contract.EmailChallenge, error) {
	return s.send(ctx, source{IP: ip}, Challenge{Email: email, Locale: locale, Purpose: staff})
}

func (s Send) Deletion(ctx context.Context, in contract.Erasure, email, locale string) (contract.EmailChallenge, error) {
	purpose := deletionWeb
	if in.Mobile {
		purpose = deletionMobile
	}
	return s.send(ctx, source{Credentials: in.Credentials, IP: in.IP, Device: in.Device}, Challenge{Email: email, Locale: locale, Purpose: purpose})
}

func (s Send) send(ctx context.Context, in source, c Challenge) (contract.EmailChallenge, error) {
	var empty contract.EmailChallenge
	if c.Purpose != deletionMobile {
		email, ok := contract.NormalizeEmail(c.Email)
		if !ok || !contract.ValidLocale(c.Locale) {
			return empty, contract.ErrInvalid
		}
		c.Email = email
	}
	code, err := s.NewCode()
	if err != nil {
		return empty, err
	}
	c.ID = s.NewID()
	action := "sign-in"
	err = s.Work(ctx, func(ctx context.Context, r ChallengeStore) error {
		scope := "send-email"
		switch c.Purpose {
		case staff:
			scope = "staff-send-email"
		case deletionMobile, deletionWeb:
			scope, action = "deletion-send-email", "account deletion"
			if err := s.recipient(ctx, r, &in, &c); err != nil {
				return err
			}
		}
		if !s.Mailer.Enabled() {
			return contract.ErrUnavailable
		}
		c.EmailKey = s.Proofs.Digest(scope, []byte(c.Email))
		at, err := s.Proofs.sending(ctx, r, c.EmailKey, in.IP, in.Device)
		if err != nil {
			return err
		}
		if err = r.Invalidate(ctx, c.EmailKey, c.Purpose, at); err != nil {
			return err
		}
		c.CodeDigest = s.Proofs.Digest("otp", c.ID.Bytes[:], []byte(code))
		c.CreatedAt, c.ExpiresAt, c.ResendAfter = at, at.Add(challengeTTL), at.Add(resendDelay)
		return r.SaveChallenge(ctx, c)
	})
	if err != nil {
		return empty, err
	}
	// SMTP may lose its reply after delivery. The send reservation stays committed.
	if err := s.Mailer.Send(ctx, c.Email, code, action); err != nil {
		return empty, err
	}
	return contract.EmailChallenge{ID: c.ID.String(), ExpiresAt: c.ExpiresAt, ResendAfter: c.ResendAfter}, nil
}

func (s Send) recipient(ctx context.Context, r ChallengeStore, in *source, c *Challenge) error {
	if c.Purpose == deletionWeb {
		// A missing account still receives the message, but a later registration cannot claim the proof.
		id, err := r.WebRecipient(ctx, c.Email)
		c.Account = id
		return err
	}
	grant, err := (query.Access{Reader: r, Now: s.Proofs.Now}).Installation(ctx, in.Credentials)
	if err != nil {
		return err
	}
	c.Account = grant.Account
	c.Email, c.Locale, err = r.Address(ctx, grant.Account)
	if grant.Device.Valid {
		in.Device = grant.Device
	}
	return err
}
