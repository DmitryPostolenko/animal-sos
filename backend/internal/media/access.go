package media

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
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
	err := tx.QueryRow(ctx, `SELECT c.id FROM public.cases c JOIN public.case_media m ON m.case_id=c.id
        WHERE m.id=$1 FOR SHARE OF c`, id).Scan(&caseID)
	if err != nil {
		return item, concealMissing(err)
	}
	err = tx.QueryRow(ctx, `SELECT coalesce(processed_key,''), coalesce(preview_key,'') FROM public.case_media
        WHERE id=$1 AND case_id=$2 FOR SHARE`, id, caseID).Scan(&item.processed, &item.preview)
	if err != nil {
		return item, concealMissing(err)
	}
	err = tx.QueryRow(ctx, `SELECT processing_state,assignment_id,warning_required,stream_required
        FROM public.mobile_case_media($1,$2) WHERE id=$3`, actor, caseID, id).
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

func (s *service) openMedia(c *gin.Context) {
	id, ok := mediaID(c)
	var acknowledged *bool
	rendition := "processed"
	if !ok || !readFields(c, map[string]any{"acknowledge_warning": &acknowledged, "rendition": &rendition}) ||
		acknowledged == nil || (rendition != "processed" && rendition != "preview") {
		fail(c, invalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	out := accessDescriptor{ContentType: "image/jpeg"}
	err := s.withSession(c.Request.WithContext(ctx), func(tx pgx.Tx, actor, family pgtype.UUID) error {
		item, err := resolveMedia(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if item.state != "ready" {
			return mediaNotReady
		}
		if item.warning && !*acknowledged {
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
		tag, err := tx.Exec(ctx, `INSERT INTO public.mobile_media_grants AS g
            (family_id,media_id,assignment_id,rendition,warning_acknowledged,expires_at) VALUES($1,$2,$3,$4,$5,$6)
            ON CONFLICT (family_id,media_id) DO UPDATE SET assignment_id=excluded.assignment_id,
            rendition=excluded.rendition,warning_acknowledged=excluded.warning_acknowledged,expires_at=excluded.expires_at
            WHERE g.expires_at<=clock_timestamp() OR (g.assignment_id IS NOT DISTINCT FROM excluded.assignment_id
            AND g.rendition=excluded.rendition)`, family, id, item.assignment, rendition, *acknowledged, out.Expires)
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
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func emptyBody(c *gin.Context) bool {
	data, err := io.ReadAll(io.LimitReader(c.Request.Body, 1))
	return err == nil && len(data) == 0
}

func (s *service) streamMedia(c *gin.Context) {
	id, ok := mediaID(c)
	if !ok || !emptyBody(c) {
		fail(c, invalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	r := c.Request.WithContext(ctx)
	key, err := s.streamKey(r, id)
	if err != nil {
		fail(c, err)
		return
	}
	data, err := s.store.Read(ctx, key, derivativeLimit(key))
	if err != nil {
		fail(c, concealMissing(err))
		return
	}
	// Storage can be slow. Recheck the current grant before returning bytes
	// without holding the account or case locks through the storage read.
	currentKey, err := s.streamKey(r, id)
	if err != nil {
		fail(c, err)
		return
	}
	if currentKey != key {
		fail(c, missing)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "image/jpeg", data)
}

func (s *service) streamKey(r *http.Request, id pgtype.UUID) (string, error) {
	ctx := r.Context()
	var key string
	err := s.withSession(r, func(tx pgx.Tx, actor, family pgtype.UUID) error {
		item, err := resolveMedia(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if item.state != "ready" || !item.stream {
			return missing
		}
		var rendition string
		err = tx.QueryRow(ctx, `SELECT rendition FROM public.mobile_media_grants WHERE family_id=$1 AND media_id=$2
            AND assignment_id IS NOT DISTINCT FROM $3::uuid AND warning_acknowledged AND expires_at>clock_timestamp()
            FOR SHARE`, family, id, item.assignment).Scan(&rendition)
		if err != nil {
			return concealMissing(err)
		}
		key, err = item.derivative(rendition)
		return err
	})
	return key, err
}

func (s *service) deleteMedia(c *gin.Context) {
	id, ok := mediaID(c)
	if !ok || !emptyBody(c) {
		fail(c, invalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	err := s.authorized(c.Request.WithContext(ctx), func(tx pgx.Tx, actor pgtype.UUID) error {
		var caseID pgtype.UUID
		err := tx.QueryRow(ctx, `SELECT case_id FROM public.case_media WHERE id=$1 AND owner_id=$2`, id, actor).Scan(&caseID)
		if err != nil {
			return concealMissing(err)
		}
		if _, err = reporterCase(ctx, tx, caseID, actor); err != nil {
			return err
		}
		var state string
		err = tx.QueryRow(ctx, `SELECT processing_state FROM public.case_media WHERE id=$1 AND case_id=$2 AND owner_id=$3 FOR UPDATE`, id, caseID, actor).Scan(&state)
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
		_, err = tx.Exec(ctx, `UPDATE public.case_media SET processing_state='deleted' WHERE id=$1`, id)
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
