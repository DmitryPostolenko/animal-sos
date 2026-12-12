package application

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	verification "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type caseDesk struct {
	desk
	cases.CaseAccess
	cases.StaffOperations
	candidateLocks
	transitions []string
	handoffs    int
}

func (d *caseDesk) Cases() cases.CaseAccess                   { return d }
func (d *caseDesk) Applicants() verification.Applicants       { return d }
func (d *caseDesk) Lifecycle() cases.StaffOperations          { return d }
func (d *caseDesk) Reader(bool, []value.ID) cases.StaffReader { return d }
func (d *caseDesk) CheckCaseScope(context.Context, value.ID, bool, []value.ID) (bool, error) {
	return true, nil
}

func (d *caseDesk) LockCandidateAccount(context.Context, value.ID, bool, []value.ID) (value.ID, error) {
	return testID(5), nil
}

func (d *caseDesk) LockCandidateProfile(context.Context, value.ID, bool, []value.ID) (value.ID, error) {
	return testID(5), nil
}

func (d *caseDesk) LockPair(context.Context, value.ID, value.ID) error { return nil }
func (d *caseDesk) Lock(_ context.Context, _ bool, ids ...value.ID) (map[value.ID]cases.StaffLockedCase, error) {
	out := map[value.ID]cases.StaffLockedCase{}
	for _, id := range ids {
		out[id] = cases.StaffLockedCase{ID: id, RegionID: testID(2), Status: "open", Version: 1}
	}
	return out, nil
}

func (d *caseDesk) Queue(context.Context, cases.StaffQueueFilter, value.ID, int) ([]cases.StaffQueueItem, error) {
	return []cases.StaffQueueItem{{ID: testID(4)}}, nil
}

func (d *caseDesk) History(context.Context, value.ID, value.ID, int) ([]cases.StaffHistoryEntry, error) {
	return []cases.StaffHistoryEntry{}, nil
}

func (d *caseDesk) Candidates(context.Context, value.ID, value.ID, int) ([]cases.StaffCandidate, error) {
	return []cases.StaffCandidate{{ResponderID: testID(5)}}, nil
}

func (d *caseDesk) Detail(context.Context, value.ID) (json.RawMessage, error) {
	return json.RawMessage("{}"), nil
}

func (d *caseDesk) Messages() messaging.StaffHistory {
	return func(_ context.Context, _ string, _ value.ID, cursor string, _ int) (messaging.Page, error) {
		if cursor != "" {
			return messaging.Page{}, messaging.ErrInvalidCursor
		}
		return messaging.Page{}, nil
	}
}

func (d *caseDesk) Appoint(_ context.Context, a cases.StaffAssignment) error {
	if a.ResponderID != testID(5) {
		return cases.ErrAssignmentDenied
	}
	d.transitions = append(d.transitions, "assign")
	return nil
}

func (d *caseDesk) Transition(_ context.Context, a cases.StaffLifecycle) error {
	d.transitions = append(d.transitions, a.Action)
	return nil
}

func TestStaffCases(t *testing.T) {
	d := &caseDesk{}
	s := Casework{Access: testAccess(), Work: inMemory[CaseworkStore](d)}
	ctx, c, id := t.Context(), signedIn(), testID(4)
	if page, err := s.ListCases(ctx, c, ""); err != nil || len(page.Items) != 1 {
		t.Fatal(err)
	}
	for _, read := range []CaseReader{StaffCaseDetail, s.ReadStaffHistory, s.ReadAssignmentCandidates} {
		if _, err := s.InspectCase(ctx, c, CaseQuery{Versions: []string{`"1"`}}, id, read, "reason"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.CaseMessages(ctx, c, id, "reason", "", StaffCaseMessagesRequest{Limit: 5}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CaseMessages(ctx, c, id, "reason", "bad", StaffCaseMessagesRequest{}); err != ErrInvalidInput {
		t.Fatal(err)
	}
	for _, op := range []string{"assign", "release", "progress", "complete", "cancel", "reopen", "compare", "merge"} {
		cmd := StaffCaseCommand{ResponderID: testID(5).String(), Version: 1}
		want := 1
		if op == "compare" || op == "merge" {
			cmd.TargetID = testID(6).String()
			want = 2
		}
		for range 2 {
			if results, err := s.ApplyCaseAction(ctx, c, cmd, op, id, request(op)); err != nil || len(results) != want {
				t.Fatal(op, err)
			}
		}
	}
	if strings.Join(d.transitions, ",") != "assign,release,progress,complete,cancel,reopen,merge" {
		t.Fatal(d.transitions)
	}
	d.stale = true
	if _, err := s.ApplyCaseAction(ctx, c, StaffCaseCommand{}, "cancel", id, request("cancel")); err != errStepUpRequired {
		t.Fatal(err)
	}
}
