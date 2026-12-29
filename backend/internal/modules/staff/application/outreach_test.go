package application

import (
	"context"
	"testing"

	notices "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func (d *caseDesk) Outreach() notices.CaseOutreach { return d }
func (d *caseDesk) Current(context.Context, value.ID) ([]notices.ParticipantChannel, error) {
	return []notices.ParticipantChannel{{TaskID: testID(9), Recipient: "reporter"}}, nil
}
func (d *caseDesk) Post(_ context.Context, p notices.CasePrompt) (notices.PromptReceipt, error) {
	if p.TaskID != testID(9) || p.CaseID != testID(4) || p.Recipient != "reporter" {
		return notices.PromptReceipt{}, value.ErrMissing
	}
	if p.ReplayID.Valid {
		return notices.PromptReceipt{ID: p.ReplayID}, nil
	}
	if p.Kind != "operator_contact" && p.Kind != "operator_reminder" {
		return notices.PromptReceipt{}, ErrInvalidInput
	}
	return notices.PromptReceipt{ID: testID(7)}, nil
}

func TestStaffOutreach(t *testing.T) {
	d := &caseDesk{}
	s := Casework{Access: testAccess(), Work: inMemory[CaseworkStore](d)}
	ctx, c, id := t.Context(), signedIn(), testID(4)
	current, err := InspectCase(ctx, s, c, CaseQuery{}, id, ReadOutreach, "reason")
	if err != nil || current.TaskID != testID(9) || len(current.Recipients) != 1 || current.Messages == nil {
		t.Fatal("missing channel", err)
	}
	p := Prompt{TaskID: testID(9), Recipient: "reporter", Version: 1, Contact: true, Reason: "DEMO safety check"}
	key := request("case_contact")
	for range 2 {
		receipt, err := s.PostPrompt(ctx, c, id, p, key)
		if err != nil || receipt.ID != testID(7) {
			t.Fatal("missing contact receipt", err)
		}
	}
	if d.actions() != "read_private,send_reply" {
		t.Fatal("audit repeated on replay")
	}
	d.stale = true
	if _, err := s.PostPrompt(ctx, c, id, p, key); err != errStepUpRequired {
		t.Fatal("stale MFA replay", err)
	}
	p.Contact = false
	p.Version++
	if _, err := s.PostPrompt(ctx, c, id, p, request("case_remind")); err != staffCaseVersionConflict {
		t.Fatal("stale case", err)
	}
	p.Version--
	p.TaskID = testID(10)
	if _, err := s.PostPrompt(ctx, c, id, p, request("case_remind")); err != ErrStaffNotFound {
		t.Fatal("stale task", err)
	}
	p.TaskID = testID(9)
	if _, err := s.PostPrompt(ctx, c, id, p, request("case_remind")); err != nil {
		t.Fatal("reminder requires no contact access", err)
	}
}
