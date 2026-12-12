package media

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/media/internal/postgres"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	mediaNotReady    = &problem{409, "MEDIA_NOT_READY", 0}
	warningRequired  = &problem{403, "ACCESS_DENIED", 0}
	conflictingGrant = &problem{409, "REQUEST_IN_PROGRESS", 1}
)

type accessDescriptor struct {
	Kind        string    `json:"kind"`
	GetURL      string    `json:"get_url,omitempty"`
	StreamPath  string    `json:"stream_path,omitempty"`
	Expires     time.Time `json:"expires_at"`
	ContentType string    `json:"content_type"`
}

type currentMedia struct {
	state, processed, preview string
	assignment                pgtype.UUID
	warning, stream           bool
}

// Lock the owning case before the media. Release, blocking, tombstones and worker
// finalization then serialize with the last policy check.
func resolveMedia(ctx context.Context, tx pgx.Tx, actor, id pgtype.UUID) (currentMedia, error) {
	var item currentMedia
	var caseID pgtype.UUID
	err := postgres.ReadCaseAccess(ctx, tx, id).Scan(&caseID)
	if err != nil {
		return item, concealMissing(err)
	}
	err = postgres.ReadMediaAccess(ctx, tx, id, caseID).Scan(&item.processed, &item.preview)
	if err != nil {
		return item, concealMissing(err)
	}
	err = postgres.ReadMobileMedia(ctx, tx, actor, caseID, id).
		Scan(&item.state, &item.assignment, &item.warning, &item.stream)
	return item, concealMissing(err)
}

func concealMissing(err error) error {
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, ErrObjectMissing) {
		return missing
	}
	return err
}

func (m currentMedia) derivative(rendition string) (string, error) {
	key := m.processed
	if rendition == "preview" {
		key = m.preview
	}
	if derivativeLimit(key) == 0 || !strings.HasPrefix(key, rendition+"/") {
		return "", missing
	}
	return key, nil
}

func (s *Service) streamKey(ctx context.Context, credentials identity.Credentials, id pgtype.UUID) (string, error) {
	var key string
	err := s.withSession(ctx, credentials, func(tx pgx.Tx, actor, family pgtype.UUID) error {
		item, err := resolveMedia(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if item.state != "ready" || !item.stream {
			return missing
		}
		var rendition string
		err = postgres.ReadGrant(ctx, tx, family, id, item.assignment).Scan(&rendition)
		if err != nil {
			return concealMissing(err)
		}
		key, err = item.derivative(rendition)
		return err
	})
	return key, err
}

func (s *Service) authorizeOpen(ctx context.Context, credentials identity.Credentials, id pgtype.UUID, rendition string, acknowledged bool) (accessDescriptor, error) {
	out := accessDescriptor{ContentType: "image/jpeg"}
	err := s.withSession(ctx, credentials, func(tx pgx.Tx, actor, family pgtype.UUID) error {
		item, err := resolveMedia(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if item.state != "ready" {
			return mediaNotReady
		}
		if item.warning && !acknowledged {
			return warningRequired
		}
		key, err := item.derivative(rendition)
		if err != nil {
			return err
		}
		if err = s.rate(ctx, tx, actor, "access", 30); err != nil {
			return err
		}
		out.Expires = time.Now().UTC().Truncate(time.Second).Add(readTTL)
		if !item.stream {
			out.Kind = "signed_get"
			out.GetURL, err = s.store.SignRead(ctx, key, out.Expires)
			return err
		}
		// A stream URL identifies exactly one session-held rendition. Concurrent
		// opens cannot silently replace a still-live choice with a different one.
		tag, err := postgres.GrantMedia(ctx, tx, postgres.GrantMediaParams{
			Family:       family,
			ID:           id,
			Assignment:   item.assignment,
			Rendition:    rendition,
			Acknowledged: acknowledged,
			Expires:      out.Expires,
		})
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return conflictingGrant
		}
		out.Kind = "authorized_stream"
		out.StreamPath = "/api/v1/media/" + id.String() + "/stream"
		return nil
	})
	return out, err
}

func (s *Service) remove(ctx context.Context, credentials identity.Credentials, id pgtype.UUID) error {
	return s.authorized(ctx, credentials, func(tx pgx.Tx, actor pgtype.UUID) error {
		var caseID pgtype.UUID
		err := postgres.LockDeletionCase(ctx, tx, id, actor).Scan(&caseID)
		if err != nil {
			return concealMissing(err)
		}
		if _, err = reporterCase(ctx, tx, caseID, actor); err != nil {
			return err
		}
		var state string
		err = postgres.LockDeletionMedia(ctx, tx, id, caseID, actor).Scan(&state)
		if err != nil {
			return concealMissing(err)
		}
		if state == "deleted" {
			return nil
		}
		if !s.writesEnabled {
			return readOnly
		}
		// The media fence clears the lease and derivative keys and schedules cleanup in this transaction.
		_, err = postgres.DeleteMedia(ctx, tx, id)
		return err
	})
}
