package application

import (
	"context"
	"errors"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type appealDecisionFixture struct {
	t                     *testing.T
	p                     contract.DecideAppealParams
	receipt               contract.AppealDecision
	calls                 string
	resolveErr, reopenErr error
}

func (f *appealDecisionFixture) ResolvePendingAppeal(_ context.Context, p contract.DecideAppealParams) (contract.AppealDecision, error) {
	f.t.Helper()
	if p != f.p {
		f.t.Fatalf("unexpected appeal decision arguments: %+v", p)
	}
	f.calls += "resolve "
	return f.receipt, f.resolveErr
}

func (f *appealDecisionFixture) ReopenReport(_ context.Context, report value.ID) error {
	f.t.Helper()
	if report != f.p.Report {
		f.t.Fatal("attempted to reopen the wrong report")
	}
	f.calls += "reopen "
	return f.reopenErr
}

func TestDecideAppeal(t *testing.T) {
	id := func(n byte) value.ID { return value.ID{Bytes: [16]byte{n}, Valid: true} }
	failed := errors.New("test storage failure")
	for _, tc := range []struct {
		name, action, status, calls string
		resolveErr, reopenErr, want error
	}{
		{name: "affirm", action: "affirm", status: "dismissed", calls: "resolve "},
		{name: "reopen", action: "reopen_review", status: "resolved", calls: "resolve reopen "},
		{name: "invalid action", action: "uphold", want: contract.ErrDecisionNotAllowed},
		{name: "no pending appeal", action: "reopen_review", calls: "resolve ", resolveErr: value.ErrMissing, want: contract.ErrDecisionNotAllowed},
		{name: "resolve fails", action: "reopen_review", calls: "resolve ", resolveErr: failed, want: failed},
		{name: "reopen fails", action: "reopen_review", calls: "resolve reopen ", reopenErr: failed, want: failed},
		{name: "late missing remains a storage failure", action: "reopen_review", calls: "resolve reopen ", reopenErr: value.ErrMissing, want: value.ErrMissing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := contract.DecideAppealParams{Report: id(1), Decision: id(2), Actor: id(3), Action: tc.action, Reason: "DEMO review appeal"}
			result := contract.AppealDecision{ID: id(4), Status: tc.status}
			f := &appealDecisionFixture{t: t, p: p, receipt: result, resolveErr: tc.resolveErr, reopenErr: tc.reopenErr}
			if tc.want != nil {
				result = contract.AppealDecision{}
			}
			got, err := DecideAppeal(t.Context(), f, p)
			if err != tc.want || got != result || f.calls != tc.calls {
				t.Fatalf("got %+v, err %v, calls %q; want %+v, err %v, calls %q", got, err, f.calls, result, tc.want, tc.calls)
			}
		})
	}
}
