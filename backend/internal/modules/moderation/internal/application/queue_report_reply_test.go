package application

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type reportReplyFixture struct {
	t       *testing.T
	want    contract.QueueReportReplyParams
	receipt contract.ReportReply
	err     error
	inserts int
}

func (f *reportReplyFixture) InsertReportReply(_ context.Context, reporter, report value.ID, messageKey string) (contract.ReportReply, error) {
	f.t.Helper()
	if reporter != f.want.Reporter || report != f.want.Report || messageKey != f.want.MessageKey {
		f.t.Fatal("notice addressed to the wrong reporter, report or template")
	}
	f.inserts++
	return f.receipt, f.err
}

func TestQueueReportReply(t *testing.T) {
	id := func(n byte) value.ID { return value.ID{Bytes: [16]byte{n}, Valid: true} }
	for _, tc := range []struct {
		status string
		keys   []string
	}{
		{"pending_review", []string{"reports.received"}},
		{"resolved", []string{"reports.review_complete", "reports.action_taken"}},
		{"dismissed", []string{"reports.review_complete", "reports.dismissed"}},
		{"invalid", nil},
	} {
		for _, key := range []string{"reports.received", "reports.review_complete", "reports.action_taken", "reports.dismissed", "invalid"} {
			t.Run(tc.status+"/"+key, func(t *testing.T) {
				p := contract.QueueReportReplyParams{Report: id(1), Reporter: id(2), Status: tc.status, MessageKey: key}
				f := &reportReplyFixture{t: t, want: p, receipt: contract.ReportReply{ID: id(3), State: "queued", Created: time.Unix(100, 0)}}
				got, err := QueueReportReply(t.Context(), f, p)
				if slices.Contains(tc.keys, key) {
					if err != nil || got != f.receipt || f.inserts != 1 {
						t.Fatalf("approved reply: got %+v, err %v, inserts %d", got, err, f.inserts)
					}
				} else if err != contract.ErrReplyNotAllowed || got.ID.Valid || f.inserts != 0 {
					t.Fatalf("incompatible reply reached storage: got %+v, err %v, inserts %d", got, err, f.inserts)
				}
			})
		}
	}
	t.Run("storage failure is not a template denial", func(t *testing.T) {
		p := contract.QueueReportReplyParams{Report: id(1), Reporter: id(2), Status: "pending_review", MessageKey: "reports.received"}
		f := &reportReplyFixture{t: t, want: p, err: errors.New("test storage failure")}
		got, err := QueueReportReply(t.Context(), f, p)
		if err != f.err || got.ID.Valid || f.inserts != 1 {
			t.Fatalf("got %+v, err %v, inserts %d", got, err, f.inserts)
		}
	})
}
