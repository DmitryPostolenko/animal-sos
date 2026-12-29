package application

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func TestStaffReportMessage(t *testing.T) {
	const reason = "DEMO complaint review"
	reportID := testID(4)
	message := messaging.ReportedMessage{ID: testID(8), PlainText: "DEMO private fixture", SentAt: time.Unix(42, 0).UTC()}
	d := &reportDesk{messageID: message.ID}
	d.regional = true
	d.readMessage = func(_ context.Context, caseID, messageID value.ID) (messaging.ReportedMessage, error) {
		if caseID != testID(6) || messageID != message.ID || !slices.Equal(d.scopeTrace, []string{"report lock", "case region lock"}) {
			t.Fatal("only the exact target of the currently locked report and case may be read")
		}
		return message, nil
	}
	s := Reviews{Access: testAccess(), Work: inMemory[ReviewsStore](d)}
	wantAudit := RecordAuditParams{ActorID: testID(1), RegionID: testID(2), TargetID: message.ID,
		TargetType: "message", Action: "read_private", Reason: reason}
	for i := range 2 {
		d.scopeTrace = nil
		got, err := s.ReportMessage(t.Context(), signedIn(), reportID, " "+reason+" ")
		if err != nil || got != message || len(d.audit) != i+1 || d.audit[i] != wantAudit {
			t.Fatal("every active review must read and audit only the exact target", err)
		}
		d.reportStatus, d.appealStatus = "dismissed", "pending_review"
	}
	d.scopeTrace = nil
	d.failAudit = errors.New("audit unavailable")
	if got, err := s.ReportMessage(t.Context(), signedIn(), reportID, reason); err != d.failAudit || got != (messaging.ReportedMessage{}) {
		t.Fatal("failed audit exposed the message or lost the storage error")
	}
}

func TestStaffReportMessageDenials(t *testing.T) {
	for _, tc := range []struct {
		name string
		desk reportDesk
	}{
		{"non-message report", reportDesk{}},
		{"stale region", reportDesk{messageID: testID(8), caseRegionError: value.ErrMissing}},
		{"final decision", reportDesk{messageID: testID(8), reportStatus: "resolved"}},
		{"decided appeal", reportDesk{messageID: testID(8), reportStatus: "dismissed", appealStatus: "dismissed"}},
		{"erased", reportDesk{messageID: testID(8), readMessage: func(context.Context, value.ID, value.ID) (messaging.ReportedMessage, error) {
			return messaging.ReportedMessage{}, value.ErrMissing
		}}},
		{"different target", reportDesk{messageID: testID(8), readMessage: func(context.Context, value.ID, value.ID) (messaging.ReportedMessage, error) {
			return messaging.ReportedMessage{ID: testID(9), PlainText: "DEMO different target"}, nil
		}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &tc.desk
			s := Reviews{Access: testAccess(), Work: inMemory[ReviewsStore](d)}
			got, err := s.ReportMessage(t.Context(), signedIn(), testID(4), "DEMO complaint review")
			if err != ErrStaffNotFound || got != (messaging.ReportedMessage{}) || d.actions() != "deny_access" ||
				d.audit[0].TargetType != "report" || d.audit[0].TargetID != testID(4) {
				t.Fatal("an unavailable target must result in one generic audited denial")
			}
		})
	}
}

func TestStaffReportMessageRequiresSessionCSRFAndReason(t *testing.T) {
	d := &reportDesk{}
	s := Reviews{Access: testAccess(), Work: inMemory[ReviewsStore](d)}
	missingCSRF := signedIn()
	missingCSRF.CSRF = nil
	for _, tc := range []struct {
		credentials Credentials
		reason      string
		want        error
	}{
		{Credentials{}, "DEMO review", errAuthRequired},
		{missingCSRF, "DEMO review", ErrCSRFInvalid},
		{signedIn(), "   ", ErrInvalidInput},
		{signedIn(), strings.Repeat("x", 501), ErrInvalidInput},
	} {
		got, err := s.ReportMessage(t.Context(), tc.credentials, testID(4), tc.reason)
		if err != tc.want || got != (messaging.ReportedMessage{}) || len(d.scopeTrace) != 0 {
			t.Fatal("invalid credentials or reason must fail before report lookup")
		}
	}
}
