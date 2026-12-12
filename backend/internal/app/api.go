package app

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin"
	channels "github.com/DmitryPostolenko/animal-sos/backend/internal/cases"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/media"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/moderation"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/config"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/publicconfig"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/responders"
)

func RunAPI(args []string) int { return run(config.API, args, configureAPI) }

func configureAPI(_ context.Context, p *process) error {
	pool, cfg, router := p.pool, p.cfg, p.router
	queries := sqlc.New(pool)
	journal, err := openDeletionJournal(cfg.Journal)
	if err != nil {
		return err
	}
	erasure := deletion.New(pool, journal, cases.Revocations)
	mediaStore, err := mediaStorage(cfg.Storage)
	if err != nil {
		return err
	}
	access := cfg.Access
	deviceCodec, err := newDeviceCodec(cfg.DeviceKey)
	if err != nil {
		return err
	}
	identityCfg, err := identityConfig(cfg)
	if err != nil {
		return err
	}
	auth, err := identity.New(pool, identityCfg)
	if err != nil {
		return errors.New("failed to initialize mobile identity")
	}
	routes := router.Group("/api/v1")
	auth.Register(routes)
	staff, err := admin.New(pool, admin.EmailProofs{Start: auth.StartStaff, Bind: auth.Staff}, access.StaffOrigin, access.StaffKey, cases.Bind, cases.Rules())
	if err != nil {
		return errors.New("failed to initialize staff identity")
	}
	staff.Register(routes, mediaStore, erasure)
	erasure.Register(routes, deletion.Proofs{Start: auth.StartDeletion, Bind: auth.Deletion})
	geo.New(pool, auth.Authenticate, access.StaffKey, nil).Register(routes)
	responders.New(pool, identity.Access, access.CaseKey).Register(routes)
	moderation.New(pool, identity.Access, access.CaseKey).Register(routes)
	caseModule, err := cases.New(pool, caseDependencies(), cases.Config{
		ReportsEnabled: cfg.ReportsEnabled, TermsVersion: identityCfg.TermsVersion,
		PrivacyVersion: identityCfg.PrivacyVersion, UGCRulesVersion: access.UGCRulesVersion, CreateKey: access.CaseKey,
	})
	if err != nil {
		return err
	}
	caseModule.Register(routes)
	handler, err := channels.NewHandler(pool, identity.Access, channels.Config{LockForMessage: cases.LockForMessage, ReportsEnabled: cfg.ReportsEnabled, CreateKey: access.CaseKey})
	if err != nil {
		return err
	}
	handler.RegisterMessages(routes)
	handler.RegisterInbox(routes)
	channels.NewDeviceHandler(pool, identity.Access, deviceCodec).RegisterDevices(routes)
	if mediaStore != nil {
		media.New(pool, identity.Access, mediaStore, access.MediaKey, cfg.ReportsEnabled).Register(routes)
	}
	publicconfig.Register(routes, queries, identityCfg.TermsVersion, identityCfg.PrivacyVersion, access.UGCRulesVersion, cfg.ReportsEnabled, mediaStore != nil)
	return nil
}
