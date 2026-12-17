package application

import (
	"bytes"
	"context"
	"crypto/sha256"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func inMemory[P any](p P) Work[P] {
	return func(ctx context.Context, apply func(context.Context, P) error) error { return apply(ctx, p) }
}

func testID(n byte) value.ID { return value.ID{Valid: true, Bytes: [16]byte{n}} }
func testAccess() Access {
	return Access{Digest: func(purpose string, data []byte) []byte {
		sum := sha256.Sum256(append([]byte(purpose), data...))
		return sum[:]
	}}
}

func signedIn() Credentials {
	return Credentials{Session: "test", Pending: "test", SameOrigin: true, CSRF: []string{testAccess().CSRF("test")}}
}

type desk struct {
	audit     []RecordAuditParams
	receipt   *RecordRequestParams
	stale     bool
	regional  bool
	failAudit error
}

func (d *desk) SessionAccount(context.Context, []byte) (value.ID, error)   { return testID(1), nil }
func (d *desk) LockStaffAccount(context.Context, value.ID) (string, error) { return "active", nil }
func (d *desk) ActiveRoles(context.Context, value.ID) ([]RoleScope, error) {
	if d.regional {
		return []RoleScope{{Role: "moderator", RegionID: testID(2)}}, nil
	}
	return []RoleScope{{Role: "admin"}}, nil
}

func (d *desk) LockSession(context.Context, []byte, value.ID) (LockSessionResult, error) {
	until := time.Unix(999, 0)
	return LockSessionResult{ID: testID(3), ExpiresAt: time.Unix(500, 0), StepUpUntil: &until}, nil
}

func (d *desk) CheckStepUp(context.Context, *time.Time) (bool, error) { return !d.stale, nil }
func (d *desk) RecordAudit(_ context.Context, event RecordAuditParams) error {
	d.audit = append(d.audit, event)
	return d.failAudit
}

func (d *desk) LockRoleChanges(context.Context) error                         { return nil }
func (d *desk) ExpireRequest(context.Context, value.ID, string, []byte) error { return nil }
func (d *desk) ReadRequest(_ context.Context, _ value.ID, op string, key []byte) (ReadRequestResult, error) {
	if d.receipt == nil || op != d.receipt.Operation || !bytes.Equal(key, d.receipt.KeyDigest) {
		return ReadRequestResult{}, value.ErrMissing
	}
	return ReadRequestResult{ID: d.receipt.ResultID, Digest: d.receipt.CommandDigest}, nil
}

func (d *desk) RecordRequest(_ context.Context, r RecordRequestParams) error {
	d.receipt = &r
	return nil
}

func request(op string) Request {
	return Request{Operation: op, KeyDigest: []byte(op), CommandDigest: []byte("payload")}
}

func (d *desk) actions() string {
	list := make([]string, len(d.audit))
	for i, event := range d.audit {
		list[i] = event.Action
	}
	return strings.Join(list, ",")
}
