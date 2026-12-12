package app

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/media"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/moderation"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/publicconfig"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/responders"
)

func RunAPI(args []string) int { return run(API, args, configureAPI) }

func configureAPI(_ context.Context, p *process) error {
	pool, cfg, router := p.pool, p.cfg, p.router
	queries := sqlc.New(pool)
	journal, err := openDeletionJournal()
	if err != nil {
		return err
	}
	erasure := deletion.New(pool, journal)
	mediaStore, err := loadMediaStorage(cfg.mediaMode)
	if err != nil {
		return err
	}
	deviceKey, deviceCodec, err := loadDeviceCodec()
	if err != nil {
		return err
	}
	identityCfg, err := loadIdentityConfig()
	if err != nil {
		return err
	}
	identityCfg.Mailer = cfg.mailer
	auth, err := identity.New(pool, identityCfg)
	if err != nil {
		return errors.New("failed to initialize mobile identity")
	}
	routes := router.Group("/api/v1")
	auth.Register(routes)
	staffKey, err := readIdentityKey("STAFF_AUTH_KEY")
	if err != nil {
		return err
	}
	if staffKey == identityCfg.OTPKey || staffKey == identityCfg.ReplayKey {
		return errors.New("staff auth key must be distinct")
	}
	origin := os.Getenv("STAFF_ADMIN_ORIGIN")
	if !validStaffOrigin(origin) || (cfg.environment != "dev" && !strings.HasPrefix(origin, "https://")) {
		return errors.New("STAFF_ADMIN_ORIGIN must be a valid admin origin")
	}
	staff, err := admin.New(pool, auth, origin, staffKey)
	if err != nil {
		return errors.New("failed to initialize staff identity")
	}
	staff.Register(routes, mediaStore, erasure)
	erasure.Register(routes, auth)
	geo.New(pool, auth.RequireActiveAccount, staffKey, nil).Register(routes)
	caseKey, err := readIdentityKey("CASE_CREATE_KEY")
	if err != nil {
		return err
	}
	if caseKey == identityCfg.OTPKey || caseKey == identityCfg.ReplayKey || caseKey == staffKey {
		return errors.New("case creation key must be distinct")
	}
	if deviceKey == caseKey || deviceKey == staffKey || deviceKey == identityCfg.OTPKey || deviceKey == identityCfg.ReplayKey {
		return errors.New("device token key must be distinct")
	}
	ugcRules, err := readIdentityVersion("CASE_UGC_RULES_VERSION")
	if err != nil {
		return err
	}
	responders.New(pool, auth, caseKey).Register(routes)
	moderation.New(pool, auth, caseKey).Register(routes)
	handler, err := cases.NewHandler(pool, auth, cases.Config{
		ReportsEnabled: cfg.reportsEnabled, TermsVersion: identityCfg.TermsVersion,
		PrivacyVersion: identityCfg.PrivacyVersion, UGCRulesVersion: ugcRules, CreateKey: caseKey,
	})
	if err != nil {
		return err
	}
	handler.RegisterCases(routes)
	handler.RegisterMessages(routes)
	handler.RegisterBlocks(routes)
	handler.RegisterInbox(routes)
	cases.NewDeviceHandler(pool, auth, deviceCodec).RegisterDevices(routes)
	if mediaStore != nil {
		mediaKey, err := readIdentityKey("MEDIA_REQUEST_KEY")
		if err != nil {
			return err
		}
		if mediaKey == caseKey || mediaKey == staffKey || mediaKey == identityCfg.OTPKey || mediaKey == identityCfg.ReplayKey || mediaKey == deviceKey {
			return errors.New("media request key must be distinct")
		}
		media.New(pool, auth, mediaStore, mediaKey, cfg.reportsEnabled).Register(routes)
	}
	publicconfig.Register(routes, queries, identityCfg.TermsVersion, identityCfg.PrivacyVersion, ugcRules, cfg.reportsEnabled, mediaStore != nil)
	return nil
}

func validStaffOrigin(value string) bool {
	origin, err := url.Parse(value)
	if err != nil || origin.Hostname() == "" || origin.User != nil || origin.Opaque != "" ||
		origin.Path != "" || origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" || origin.String() != value {
		return false
	}
	return origin.Scheme == "https" || (origin.Scheme == "http" && origin.Hostname() == "localhost")
}
