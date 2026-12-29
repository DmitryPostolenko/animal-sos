package app

import (
	"context"
	"errors"

	casecontract "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	deletion "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/wiring/postgres"
	geomodule "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/wiring/postgres"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/wiring/postgres"
	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/wiring/postgres"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/wiring/postgres"
	moderationpolicy "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	participants "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/participants/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/publicconfig"
	rescue "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/rescue/wiring/postgres"
	responders "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/wiring/postgres"
	staff "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/config"
	"github.com/jackc/pgx/v5"
)

func RunAPI(args []string) int { return run(config.API, args, configureAPI) }

func configureAPI(_ context.Context, p *process) error {
	pool, cfg, router := p.pool, p.cfg, p.router

	journal, err := openDeletionJournal(cfg.Journal)
	if err != nil {
		return err
	}
	erasure := deletion.New(pool, journal, cases.Revocations, cases.ErasureJobs, notifications.CaseErasureInbox, staff.ErasureGrants, media.Erasure, identity.ErasureStatus, cases.ErasureAccess, messaging.ErasureHistory, media.ErasureCleanupTracking(), cases.ErasureObservationDelete(), cases.ErasureOutboxDelete(), cases.ErasureSenderOutboxDelete())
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
	volunteers, registerResponderProfiles := participants.NewResponderProfiles(pool, identity.ActiveAccount, geo.AreaCheck,
		cases.Bind, notifications.ResponderDecisionNotices, access.CaseKey)
	chat, err := rescue.NewConversations(pool, identity.ActiveAccount, cfg.ReportsEnabled, access.CaseKey, access.StaffKey)
	if err != nil {
		return err
	}
	thresholds := casecontract.ResponseThresholds(cfg.ResponseThresholds)
	staffRoutes, err := staff.New(pool, staff.Bindings{
		Proofs: auth.Staff, Lifecycle: cases.Bind, Verification: volunteers.Bind, Messages: chat.Staff,
		Visibility: func(tx pgx.Tx) casecontract.CaseVisibility {
			return cases.StaffVisibility(tx, moderationpolicy.CaseVisibility, geo.Bind)
		},
		Cases: func(tx pgx.Tx) casecontract.CaseAccess {
			return cases.StaffCases(tx, thresholds)
		},
		Geo: geo.StaffGeo, Applicants: responders.StaffApplicants, Review: moderation.StaffReview,
		Requests: deletion.StaffRequests, Erase: erasure.Bind, Jobs: notifications.StaffJobs,

		MediaGrantTarget:   media.StaffGrantTarget,
		MediaModeration:    media.StaffModeration,
		ReportMessage:      chat.ReportMessage,
		MessageModeration:  messaging.StaffModeration,
		MessageJobs:        cases.CaseMessageJobs,
		MessageInbox:       notifications.CaseMessageInbox,
		Outreach:           notifications.StaffOutreach,
		AccountStatus:      identity.StaffAccountStatus,
		Suspension:         cases.StaffSuspension,
		TaskResolver:       cases.StaffTaskResolution,
		CaseOutbox:         cases.StaffOutboxRequeue,
		RegionCoordination: cases.RegionCoordination,
	}, staff.Config{
		Origin: access.StaffOrigin, Key: access.StaffKey, Start: auth.StartStaff, Rules: cases.Rules(), Media: mediaStore,
	})
	if err != nil {
		return errors.New("failed to initialize staff identity")
	}
	staffRoutes.Register(routes)
	erasure.Register(routes, deletion.Proofs{Start: auth.StartDeletion, Bind: auth.Deletion})
	// Read-only mode turns off provider traffic even with configured credentials.
	key := ""
	if cfg.ReportsEnabled {
		key = cfg.MapTilerGeocodingKey
	}
	geocoder := geomodule.MapTilerGeocoder(key)
	geo.New(pool, auth.Authenticate, access.StaffKey, geocoder).Register(routes)
	registerResponderProfiles(routes)
	moderation.New(pool, identity.Access, access.CaseKey).Register(routes)
	if err := rescue.RegisterMobileCases(routes, pool, identity.ActiveAccount, geo.Bind, participants.LockResponderProfile, cases.Config{
		ReportsEnabled: cfg.ReportsEnabled, TermsVersion: identityCfg.TermsVersion,
		PrivacyVersion: identityCfg.PrivacyVersion, UGCRulesVersion: access.UGCRulesVersion, CreateKey: access.CaseKey,
	}); err != nil {
		return err
	}
	inbox, err := notifications.New(pool, identity.Access, access.CaseKey, deviceCodec)
	if err != nil {
		return err
	}
	chat.Register(routes)
	inbox.Register(routes)
	if mediaStore != nil {
		rescue.RegisterMobileMedia(routes, pool, identity.Access, mediaStore, access.MediaKey, cfg.ReportsEnabled)
	}
	publicconfig.Register(routes, geo.Regions(pool), publicconfig.Config{
		TermsVersion: identityCfg.TermsVersion, PrivacyVersion: identityCfg.PrivacyVersion, UGCRulesVersion: access.UGCRulesVersion,
		AllowReports: cfg.ReportsEnabled, AllowMedia: mediaStore != nil, AllowGeocoding: geocoder != nil,
	})
	return nil
}
