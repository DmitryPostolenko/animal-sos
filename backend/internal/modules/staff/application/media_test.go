package application

import (
	"bytes"
	"context"
	"testing"

	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type mediaDesk struct {
	desk
	grant         InsertMediaGrantParams
	used, revoked bool
}

func (d *mediaDesk) CountMediaGrants(context.Context, value.ID) (int, error) { return 1, nil }
func (d *mediaDesk) InsertMediaGrant(_ context.Context, grant InsertMediaGrantParams) error {
	d.grant = grant
	d.used = false
	return nil
}

func (d *mediaDesk) MediaGrant(_ context.Context, digest []byte, _, _ value.ID) (MediaGrantResult, error) {
	if !bytes.Equal(digest, d.grant.GrantDigest) || d.used {
		return MediaGrantResult{}, value.ErrMissing
	}
	return MediaGrantResult{Rendition: d.grant.Rendition}, nil
}

func (d *mediaDesk) MediaTarget(context.Context, media.StaffGrantTargetParams) (media.StaffGrantTargetResult, error) {
	return media.StaffGrantTargetResult{ObjectKey: "version", ByteLimit: 1}, nil
}

func (d *mediaDesk) ConsumeGrant(context.Context, []byte) error          { d.used = true; return nil }
func (d *mediaDesk) Read(context.Context, string, int64) ([]byte, error) { return []byte{1}, nil }
func (d *mediaDesk) VerifyGrant(context.Context, []byte, value.ID, value.ID) (bool, error) {
	return !d.revoked, nil
}

func TestStaffMedia(t *testing.T) {
	d := &mediaDesk{}
	s := Media{Access: testAccess(), Reader: d, Work: inMemory[MediaStore](d)}
	ctx, c, id := t.Context(), signedIn(), testID(4)
	for _, revoked := range []bool{false, true} {
		if _, err := s.GrantMediaAccess(ctx, c, id, RequestMediaAccessInput{Rendition: "original"}, "token", "reason"); err != nil {
			t.Fatal(err)
		}
		d.revoked = revoked
		data, _, err := s.Stream(ctx, c, id, "token")
		if revoked {
			if err != ErrStaffNotFound || data != nil {
				t.Fatal("returned revoked content", err)
			}
		} else if err != nil || len(data) != 1 {
			t.Fatal(err)
		}
		if _, _, err = s.Stream(ctx, c, id, "token"); err != ErrStaffNotFound {
			t.Fatal("grant reused", err)
		}
	}
}
