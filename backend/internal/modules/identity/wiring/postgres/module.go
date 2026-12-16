// Package postgres binds Identity operations to PostgreSQL work units.
package postgres

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/infrastructure/delivery"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/infrastructure/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/infrastructure/secrets"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CodeMailer = delivery.CodeMailer

func MailpitCodeMailer() CodeMailer { return delivery.MailpitCodeMailer() }

func TLSCodeMailer(address, from, user, password string) (CodeMailer, error) {
	return delivery.TLSCodeMailer(address, from, user, password)
}

type Config struct {
	Mailer                     CodeMailer
	OTPKey                     [32]byte
	ReplayKey                  [32]byte
	TermsVersion               string
	PrivacyVersion             string
	IPSendsPerHour             int32
	DeviceSendsPerHour         int32
	IPVerificationsPerHour     int32
	DeviceVerificationsPerHour int32
}

type Module struct {
	mobile        *identity.Module
	proofs        command.Proofs
	StartStaff    contract.StartStaff
	StartDeletion contract.StartDeletion
	Authenticate  contract.ActiveAccount
}

func now() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

func New(pool *pgxpool.Pool, cfg Config) (*Module, error) {
	replay, err := secrets.NewReplay(cfg.ReplayKey)
	if err != nil {
		return nil, err
	}
	versions := application.Versions{Terms: cfg.TermsVersion, Privacy: cfg.PrivacyVersion}
	proofs := command.Proofs{
		Now: now, Digest: secrets.Key(cfg.OTPKey).Digest,
		Limits: command.Limits{
			IPSendsPerHour: cfg.IPSendsPerHour, DeviceSendsPerHour: cfg.DeviceSendsPerHour,
			IPVerificationsPerHour: cfg.IPVerificationsPerHour, DeviceVerificationsPerHour: cfg.DeviceVerificationsPerHour,
		},
	}
	send := command.Send{
		Work:   postgres.Work(pool, func(r postgres.Store) command.ChallengeStore { return r }),
		Mailer: cfg.Mailer, Proofs: proofs, NewCode: secrets.NewCode, NewID: secrets.NewID,
	}
	verify := command.Verify{
		Work:   postgres.Work(pool, func(r postgres.Store) command.LoginStore { return r }),
		Proofs: proofs, Versions: versions, Token: secrets.Token,
	}
	refresh := command.Refresh{
		Work: postgres.Work(pool, func(r postgres.Store) command.RotationStore { return r }),
		Now:  now, Token: secrets.Token, Digest: proofs.Digest, Cipher: replay,
	}
	account := command.Account{
		Work: postgres.Work(pool, func(r postgres.Store) command.AccountStore { return r }),
		Now:  now, Versions: versions,
	}
	authenticate := query.Authenticate{
		Work: postgres.Work(pool, func(r postgres.Store) query.AccessReader { return r }), Now: now,
	}
	profile := query.Profile{Reader: postgres.New(pool), Now: now}
	mobile := identity.New(identity.Dependencies{
		Send: send, Verify: verify, Refresh: refresh, Account: account, Profile: profile,
	})
	return &Module{
		mobile: mobile,
		proofs: proofs, StartStaff: send.Staff, StartDeletion: send.Deletion, Authenticate: authenticate.Execute,
	}, nil
}

func (m *Module) Register(routes *gin.RouterGroup) { m.mobile.Register(routes) }

func Access(tx pgx.Tx) contract.Access {
	return query.Access{Reader: postgres.New(tx), Now: now}
}

func ActiveAccount(tx pgx.Tx) contract.ActiveAccount { return Access(tx).Account }

func (m *Module) Staff(tx pgx.Tx) contract.StaffProofs {
	return command.Staff{Proofs: m.proofs, Store: postgres.New(tx)}
}

func (m *Module) Deletion(tx pgx.Tx) contract.VerifyDeletion {
	return (command.Deletion{Proofs: m.proofs, Store: postgres.New(tx)}).Verify
}

func Prune(ctx context.Context, pool *pgxpool.Pool) error {
	return command.Prune(ctx, postgres.New(pool))
}
