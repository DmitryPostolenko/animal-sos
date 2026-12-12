package app

import (
	"context"
	"errors"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin"
	channels "github.com/DmitryPostolenko/animal-sos/backend/internal/cases"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/moderation"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/publicconfig"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/config"
)

func RunAPI(args []string) int { return run(config.API, args, configureAPI) }

func configureAPI(_ context.Context, p *process) error {
	pool, cfg, router := p.pool, p.cfg, p.router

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
	volunteers := responders.New(pool, responders.Dependencies{Account: identity.ActiveAccount, Area: geo.AreaCheck, Cases: cases.Bind}, access.CaseKey)
	chat, err := messaging.New(pool, messaging.Dependencies{Account: identity.ActiveAccount, Lock: cases.LockForMessage}, messaging.Config{
		Enabled: cfg.ReportsEnabled, Key: access.CaseKey, StaffKey: access.StaffKey,
	})
	if err != nil {
		return err
	}
	staff, err := admin.New(pool, admin.EmailProofs{Start: auth.StartStaff, Bind: auth.Staff}, access.StaffOrigin, access.StaffKey, admin.Dependencies{
		Cases: cases.Bind, Rules: cases.Rules(), Coverage: geo.Bind, Verify: volunteers.Bind, Messages: chat.Staff,
	})
	if err != nil {
		return errors.New("failed to initialize staff identity")
	}
	staff.Register(routes, mediaStore, erasure)
	erasure.Register(routes, deletion.Proofs{Start: auth.StartDeletion, Bind: auth.Deletion})
	geo.New(pool, auth.Authenticate, access.StaffKey, nil).Register(routes)
	volunteers.Register(routes)
	moderation.New(pool, identity.Access, access.CaseKey).Register(routes)
	caseModule, err := cases.New(pool, cases.Dependencies{Account: identity.ActiveAccount, Coverage: geo.Bind}, cases.Config{
		ReportsEnabled: cfg.ReportsEnabled, TermsVersion: identityCfg.TermsVersion,
		PrivacyVersion: identityCfg.PrivacyVersion, UGCRulesVersion: access.UGCRulesVersion, CreateKey: access.CaseKey,
	})
	if err != nil {
		return err
	}
	caseModule.Register(routes)
	handler, err := channels.NewHandler(pool, identity.Access, access.CaseKey)
	if err != nil {
		return err
	}
	chat.Register(routes)
	handler.RegisterInbox(routes)
	channels.NewDeviceHandler(pool, identity.Access, deviceCodec).RegisterDevices(routes)
	if mediaStore != nil {
		media.New(pool, identity.Access, mediaStore, access.MediaKey, cfg.ReportsEnabled).Register(routes)
	}
	publicconfig.Register(routes, geo.Regions(pool), publicconfig.Config{
		TermsVersion: identityCfg.TermsVersion, PrivacyVersion: identityCfg.PrivacyVersion, UGCRulesVersion: access.UGCRulesVersion,
		AllowReports: cfg.ReportsEnabled, AllowMedia: mediaStore != nil,
	})
	return nil
}
