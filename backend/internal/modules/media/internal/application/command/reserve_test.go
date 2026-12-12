package command

import (
	"context"
	"errors"
	"testing"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func id(n byte) value.ID { return value.ID{Valid: true, Bytes: [16]byte{n}} }

type records struct {
	owner        value.ID
	tx           bool
	calls        int
	used, events int
	input        ReserveInput
	live, active bool
}

func (s *records) Session(context.Context, identity.Credentials) (identity.Session, error) {
	return identity.Session{Account: s.owner, Family: id(7)}, nil
}

func (s *records) Count(context.Context, []byte) (int, error)                 { return s.events, nil }
func (s *records) Reserve(context.Context, []byte) error                      { s.events++; return nil }
func (s *records) Reporter(context.Context, value.ID, value.ID) (bool, error) { return s.active, nil }
func (s *records) Quota(context.Context, value.ID) (int, int64, error)        { return s.used, 0, nil }
func (s *records) Previous(context.Context, value.ID, []byte) (Reservation, []byte, bool, error) {
	if s.input.Raw == "" {
		return Reservation{}, nil, false, nil
	}
	return Reservation{ID: id(3), Raw: s.input.Raw}, s.input.Digest, s.live, nil
}

func (s *records) Create(_ context.Context, in ReserveInput) (Reservation, error) {
	s.input = in
	return Reservation{ID: id(3), Raw: in.Raw}, nil
}

func (s *records) Schedule(context.Context, Reservation, value.ID, value.ID) error {
	s.calls++
	return nil
}

func TestReserve(t *testing.T) {
	r := &records{owner: id(1), live: true, active: true, used: 3}
	signed := 0
	s := Reserve{Enabled: true, NewID: func() value.ID { return id(8) },
		Work: func(ctx context.Context, fn func(context.Context, Uploads) error) error {
			r.tx = true
			defer func() { r.tx = false }()
			return fn(ctx, r)
		},
		Sign: func(_ context.Context, key, _ string, _ int64, _ time.Time) (string, error) {
			if r.tx || key != "quarantine/"+id(8).String() {
				t.Fatal("signed before commit or outside quarantine")
			}
			signed++
			return "ticket", nil
		}}
	run := func(n int64) error {
		_, err := s.Execute(t.Context(), identity.Credentials{}, id(2), "key", Input{ByteSize: n, ContentType: "image/jpeg"})
		return err
	}
	if err := run(1); !errors.Is(err, application.ErrQuota) {
		t.Fatal("quota bypass")
	}
	r.used = 0
	r.events = 12
	if err := run(1); !errors.Is(err, application.ErrSlowDown) || signed != 0 {
		t.Fatal("rate exceeded")
	}
	r.events = 0
	if err := run(1); err != nil || signed != 1 || r.calls != 1 || r.events != 1 {
		t.Fatal("reservation did not stage cleanup")
	}
	if err := run(1); err != nil || signed != 2 || r.calls != 1 || r.events != 1 {
		t.Fatal("replay repeated reservation")
	}
	if err := run(2); !errors.Is(err, application.ErrReused) {
		t.Fatal("different size replayed")
	}
	r.live = false
	if err := run(1); !errors.Is(err, application.ErrExpired) {
		t.Fatal("expired ticket")
	}
	r.active = false
	if err := run(1); !errors.Is(err, application.ErrMissing) || signed != 2 {
		t.Fatal("closed case got another upload")
	}
}
