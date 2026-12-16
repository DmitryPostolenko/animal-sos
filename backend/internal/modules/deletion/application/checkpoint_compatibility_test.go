package application

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type syntheticSigner struct{ *archiveFixture }

func (s syntheticSigner) Sign(body []byte) []byte {
	h := hmac.New(sha256.New, []byte("DEMO Erasure checkpoint fixture key"))
	h.Write(body)
	return h.Sum(nil)
}

func legacyCheckpointFixture() (Maintenance, *archiveFixture) {
	f := &archiveFixture{record: domain.Record{
		Version: 1, ID: value.ParseID("11111111-1111-4111-8111-111111111111"),
		Kind: "revoke_mobile_family", Target: value.ParseID("22222222-2222-4222-8222-222222222222"),
		At: time.Unix(1, 654321000).UTC(),
	}}
	return Maintenance{Journal: syntheticSigner{f},
		Mirror:  func(ctx context.Context, apply func(context.Context, MirrorStore) error) error { return apply(ctx, f) },
		Recover: func(ctx context.Context, apply func(context.Context, ReplayStore) error) error { return apply(ctx, f) },
	}, f
}

// The fixture is the exact authenticated checkpoint produced by the baseline
// on synthetic records and a test key, not an expected value computed here.
func TestLegacyCheckpoint(t *testing.T) {
	golden, err := os.ReadFile("testdata/v1-checkpoint.json")
	if err != nil {
		t.Fatal(err)
	}
	golden = bytes.TrimSuffix(golden, []byte{'\n'})
	s, f := legacyCheckpointFixture()
	checkpoint, err := s.SealCheckpoint(t.Context())
	if err != nil || !bytes.Equal(checkpoint, golden) {
		t.Fatal("checkpoint bytes, journal digest or signature changed")
	}
	digest := sha256.Sum256(golden)
	f.calls = ""
	if err := s.ReplayCheckpoint(t.Context(), golden, hex.EncodeToString(digest[:])); err != nil || f.calls != "prepare revoke " {
		t.Fatal("original checkpoint did not replay through the same operations")
	}
}
