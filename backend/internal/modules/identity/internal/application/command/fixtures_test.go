package command

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var (
	owner       = value.ID{Bytes: [16]byte{1}, Valid: true}
	family      = value.ID{Bytes: [16]byte{2}, Valid: true}
	device      = value.ID{Bytes: [16]byte{3}, Valid: true}
	challengeID = value.ID{Bytes: [16]byte{4}, Valid: true}
	at          = time.Unix(1780000000, 0).UTC()
	outage      = errors.New("store unavailable")
	credentials = contract.Bearer([]string{"Bearer " + strings.Repeat("z", 43)})
	versions    = application.Versions{Terms: "t1", Privacy: "p1"}
)

func clock() time.Time { return at }
func token() string    { return "synthetic" }
func digest(label string, parts ...[]byte) []byte {
	h := sha256.New()
	h.Write([]byte(label))
	for _, p := range parts {
		h.Write(p)
	}
	return h.Sum(nil)
}

func work[T any](store T) application.Work[T] {
	return func(ctx context.Context, run func(context.Context, T) error) error { return run(ctx, store) }
}

type accounts struct {
	status  string
	steps   []string
	revoked value.ID
	session Session
}

func (a *accounts) AccessOwner(context.Context, []byte) (value.ID, error) { return owner, nil }
func (a *accounts) CurrentFamily(context.Context, []byte, time.Time) (value.ID, error) {
	return family, nil
}
func (a *accounts) ActiveDevice(context.Context, value.ID, value.ID) (value.ID, error) {
	return device, nil
}

func (a *accounts) LockAccount(context.Context, value.ID) (application.Account, error) {
	a.steps = append(a.steps, "account")
	return application.Account{ID: owner, Status: a.status}, nil
}

func (a *accounts) Revoke(_ context.Context, id value.ID, _ time.Time) error {
	a.revoked = id
	return nil
}

func (a *accounts) StoreSession(_ context.Context, v Session) (value.ID, error) {
	a.session = v
	return device, nil
}

func (a *accounts) Accept(_ context.Context, id value.ID, v application.Versions, when time.Time) error {
	if id != owner || v != versions || when != at {
		return outage
	}
	a.steps = append(a.steps, "documents")
	return nil
}
