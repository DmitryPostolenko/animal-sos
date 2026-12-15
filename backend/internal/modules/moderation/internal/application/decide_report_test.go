package application

import (
	"context"
	"errors"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type decisionFixture struct {
	t      *testing.T
	p      contract.DecideReportParams
	id     value.ID
	calls  string
	failAt string
	err    error
}

func (f *decisionFixture) call(step string, correct bool) error {
	f.t.Helper()
	if !correct {
		f.t.Fatalf("%s received the wrong decision arguments", step)
	}
	f.calls += step + " "
	if f.failAt == step {
		return f.err
	}
	return nil
}

func (f *decisionFixture) InsertDecision(_ context.Context, report value.ID, action string, actor value.ID, reason string) (value.ID, error) {
	return f.id, f.call("insert", report == f.p.Report && action == f.p.Action && actor == f.p.Actor && reason == f.p.Reason)
}

func (f *decisionFixture) SetDecision(_ context.Context, report value.ID, action string, id value.ID) error {
	return f.call("set", report == f.p.Report && action == f.p.Action && id == f.id)
}

func (f *decisionFixture) QueueDecisionNotice(_ context.Context, reporter, report value.ID) error {
	return f.call("notice", reporter == f.p.Reporter && report == f.p.Report)
}

func (f *decisionFixture) ReadDecision(_ context.Context, id, report value.ID) (contract.ReportDecision, error) {
	if err := f.call("read", id == f.id && report == f.p.Report); err != nil {
		return contract.ReportDecision{}, err
	}
	return contract.ReportDecision{ID: f.id, Report: report, Actor: f.p.Actor, Action: f.p.Action}, nil
}

func TestDecideReport(t *testing.T) {
	id := func(n byte) value.ID { return value.ID{Bytes: [16]byte{n}, Valid: true} }
	base := contract.DecideReportParams{
		Report: id(1), Reporter: id(2), Actor: id(3), Reason: "DEMO review",
		Status: "pending_review", Action: "uphold",
	}
	for _, action := range []string{"uphold", "dismiss"} {
		t.Run(action, func(t *testing.T) {
			p := base
			p.Action = action
			f := &decisionFixture{t: t, p: p, id: id(4)}
			got, err := DecideReport(t.Context(), f, p)
			if err != nil || got.ID != f.id || got.Report != p.Report || got.Actor != p.Actor || got.Action != action ||
				f.calls != "insert set notice read " {
				t.Fatalf("got %+v, err %v, calls %q", got, err, f.calls)
			}
		})
	}
	for _, tc := range []struct{ status, action string }{
		{"resolved", "dismiss"}, {"dismissed", "uphold"}, {"pending_review", "affirm"},
	} {
		t.Run("denied/"+tc.status+"/"+tc.action, func(t *testing.T) {
			p := base
			p.Status, p.Action = tc.status, tc.action
			f := &decisionFixture{t: t}
			got, err := DecideReport(t.Context(), f, p)
			if err != contract.ErrDecisionNotAllowed || got.ID.Valid || f.calls != "" {
				t.Fatalf("got %+v, err %v, calls %q", got, err, f.calls)
			}
		})
	}
	for _, tc := range []struct{ step, calls string }{
		{"insert", "insert "}, {"set", "insert set "}, {"notice", "insert set notice "}, {"read", "insert set notice read "},
	} {
		t.Run("storage_failure/"+tc.step, func(t *testing.T) {
			f := &decisionFixture{t: t, p: base, id: id(4), failAt: tc.step, err: errors.New("test storage failure")}
			got, err := DecideReport(t.Context(), f, base)
			if err != f.err || got.ID.Valid || f.calls != tc.calls {
				t.Fatalf("got %+v, err %v, calls %q", got, err, f.calls)
			}
		})
	}
}
