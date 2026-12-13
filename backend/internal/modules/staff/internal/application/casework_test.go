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
	history     []cases.StaffHistoryEntry
	after       value.ID
	reads       int64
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

func (d *caseDesk) History(_ context.Context, _ value.ID, after value.ID, _ int) ([]cases.StaffHistoryEntry, error) {
	d.after = after
	return d.history, nil
}

func (d *caseDesk) Candidates(context.Context, value.ID, value.ID, int) ([]cases.StaffCandidate, error) {
	return []cases.StaffCandidate{{ResponderID: testID(5)}}, nil
}

func (d *caseDesk) Detail(_ context.Context, id value.ID) (cases.StaffCaseDetail, error) {
	d.reads++
	return cases.StaffCaseDetail{ID: id, Version: d.reads}, nil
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
	if detail, err := InspectCase(ctx, s, c, CaseQuery{}, id, StaffCaseDetail, "reason"); err != nil || detail.ID != id {
		t.Fatal("case detail", err)
	}
	page, err := InspectCase(ctx, s, c, CaseQuery{}, id, s.ReadStaffHistory, "reason")
	if err != nil {
		t.Fatal(err)
	}
	if data, err := json.Marshal(page); err != nil || string(data) != `{"view":"private","items":[],"next_cursor":null}` {
		t.Fatal("empty private history must include items and a null cursor", err)
	}
	query := CaseQuery{Versions: []string{`"1"`}}
	if candidates, err := InspectCase(ctx, s, c, query, id, s.ReadAssignmentCandidates, "reason"); err != nil || len(candidates.Items) != 1 {
		t.Fatal("assignment candidates", err)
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
			before := d.reads
			results, err := s.ApplyCaseAction(ctx, c, cmd, op, id, request(op))
			if err != nil || len(results) != want || results[0].ID != id || results[0].Version != before+1 {
				t.Fatal(op, err)
			}
			if want == 2 && (results[1].ID != testID(6) || results[1].Version != before+2) {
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

func TestStaffHistoryCursor(t *testing.T) {
	d := &caseDesk{history: []cases.StaffHistoryEntry{{ID: testID(7), Type: "created"}, {ID: testID(8), Type: "assigned"}}}
	s := Casework{Access: testAccess(), Work: inMemory[CaseworkStore](d)}
	ctx, c, id := t.Context(), signedIn(), testID(4)
	page, err := InspectCase(ctx, s, c, CaseQuery{Raw: "limit=1"}, id, s.ReadStaffHistory, "reason")
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != testID(7) || page.NextCursor == nil {
		t.Fatal("history must exclude the lookahead row", err)
	}
	query := CaseQuery{Raw: "cursor=" + *page.NextCursor}
	d.history = d.history[1:]
	next, err := InspectCase(ctx, s, c, query, id, s.ReadStaffHistory, "reason")
	if err != nil || d.after != testID(7) || len(next.Items) != 1 || next.Items[0].ID != testID(8) || next.NextCursor != nil {
		t.Fatal("cursor must point to the last returned event", err)
	}
	if _, err := InspectCase(ctx, s, c, query, testID(5), s.ReadStaffHistory, "reason"); err == nil {
		t.Fatal("cursor accepted for another case")
	}
	d.regional = true
	if _, err := InspectCase(ctx, s, c, query, id, s.ReadStaffHistory, "reason"); err == nil {
		t.Fatal("cursor accepted after role change")
	}
}
