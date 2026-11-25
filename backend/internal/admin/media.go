package admin

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/media"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var errStaffMediaRate = &staffProblem{status: http.StatusTooManyRequests, code: "RATE_LIMITED", retryAfter: 60}

type staffMediaTarget struct {
	regionID    pgtype.UUID
	objectKey   string
	contentType string
	byteLimit   int64
	expiresAt   time.Time
}

func (s *Service) registerMedia(routes *gin.RouterGroup, store media.ObjectStore) {
	routes.POST("/media/:id/access", s.requestMediaAccess)
	routes.GET("/media/:id/stream", func(c *gin.Context) { s.streamMedia(c, store) })
}

func (s *Service) requestMediaAccess(c *gin.Context) {
	id := readUUID(c.Param("id"))
	var body struct {
		Rendition    string `json:"rendition"`
		Reason       string `json:"reason"`
		Acknowledged *bool  `json:"acknowledge_warning"`
	}
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 4096, []string{"rendition", "reason"}, []string{"acknowledge_warning"}, nil, &body) {
		writeStaffError(c, errInvalidInput)
		return
	}
	switch body.Rendition {
	case "processed":
		if body.Acknowledged != nil {
			writeStaffError(c, errInvalidInput)
			return
		}
	case "original":
		if body.Acknowledged == nil || !*body.Acknowledged {
			writeStaffError(c, errInvalidInput)
			return
		}
	default:
		writeStaffError(c, errInvalidInput)
		return
	}
	reason, valid := cleanDirectoryText(body.Reason, 500)
	if !valid {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	token := newStaffToken()
	var target staffMediaTarget
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(c, tx, true)
		if err != nil {
			return err
		}
		if err = requireDirectoryStepUp(ctx, tx, actor, "media"); err != nil {
			return err
		}
		target, err = readStaffMediaTarget(ctx, tx, actor, id, body.Rendition)
		if err != nil {
			return staffMediaDenial(ctx, tx, actor, id, err)
		}
		var recent int
		err = tx.QueryRow(ctx, `SELECT count(*) FROM public.staff_media_grants
			WHERE staff_session_id=$1 AND expires_at>clock_timestamp()`, actor.ID).Scan(&recent)
		if err != nil {
			return err
		}
		if recent >= 20 {
			return errStaffMediaRate
		}
		_, err = tx.Exec(ctx, `INSERT INTO public.staff_media_grants
			(token_digest,staff_session_id,media_id,rendition,reason,expires_at)
			VALUES($1,$2,$3,$4,$5,$6)`,
			s.staffDigest("staff-media-grant", []byte(token)), actor.ID, id, body.Rendition, reason, target.expiresAt)
		if err != nil {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: target.regionID,
			Action: "grant_media_access", TargetType: "media", Reason: reason})
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"media_id": id, "rendition": body.Rendition, "stream_grant": token,
		"expires_at": target.expiresAt.UTC(), "content_type": target.contentType})
}

func readStaffMediaTarget(ctx context.Context, tx pgx.Tx, actor staffPrincipal, id pgtype.UUID, rendition string) (staffMediaTarget, error) {
	scope := scopeDirectory(actor.Roles)
	var target staffMediaTarget
	err := tx.QueryRow(ctx, `SELECT c.region_id,
			CASE WHEN $2::text='original' THEN m.source_key ELSE m.processed_key END,
			CASE WHEN $2::text='original' THEN u.content_type ELSE 'image/jpeg' END,
			CASE WHEN $2::text='original' THEN u.byte_size ELSE 2097152::bigint END,
			least(clock_timestamp()+interval '60 seconds', $5::timestamptz,
				coalesce(c.closed_at+interval '90 days','infinity'::timestamptz),
				CASE WHEN $2::text='original' THEN raw.delete_after ELSE 'infinity'::timestamptz END)
		FROM public.case_media m
		JOIN public.cases c ON c.id=m.case_id
		JOIN public.media_upload_sessions u ON u.id=m.upload_id AND u.attached_id=m.id
		LEFT JOIN public.media_object_cleanup raw ON raw.object_key=m.source_key
		WHERE m.id=$1 AND ($3::boolean OR c.region_id=ANY($4::uuid[]))
			AND m.processing_state='ready' AND (c.closed_at IS NULL OR c.closed_at>clock_timestamp()-interval '90 days')
			AND c.visibility<>'hidden' AND m.moderation_state<>'blocked' AND m.sensitivity<>'prohibited'
			AND ($2::text='processed' OR raw.delete_after>clock_timestamp())
		FOR SHARE OF c,m,u`,
		id, rendition, scope.global, scope.regions, actor.ExpiresAt).Scan(
		&target.regionID, &target.objectKey, &target.contentType, &target.byteLimit, &target.expiresAt)
	return target, err
}

func staffMediaDenial(ctx context.Context, tx pgx.Tx, actor staffPrincipal, id pgtype.UUID, err error) error {
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err := insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, Action: "deny_access",
		TargetType: "media", Reason: "Staff media access unavailable in current scope"}); err != nil {
		return err
	}
	return errStaffNotFound
}

func (s *Service) streamMedia(c *gin.Context, store media.ObjectStore) {
	id := readUUID(c.Param("id"))
	tokens := c.Request.Header.Values("X-Staff-Media-Grant")
	if !id.Valid || c.Request.URL.RawQuery != "" || c.Request.ContentLength != 0 ||
		len(tokens) != 1 || !tokenPattern.MatchString(tokens[0]) {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	digest := s.staffDigest("staff-media-grant", []byte(tokens[0]))
	var target staffMediaTarget
	var rendition, reason string
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(c, tx, false)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `SELECT rendition,reason FROM public.staff_media_grants
			WHERE token_digest=$1 AND staff_session_id=$2 AND media_id=$3
			AND consumed_at IS NULL AND expires_at>clock_timestamp()`, digest, actor.ID, id).Scan(&rendition, &reason)
		if err != nil {
			return staffMediaDenial(ctx, tx, actor, id, err)
		}
		target, err = readStaffMediaTarget(ctx, tx, actor, id, rendition)
		if err != nil {
			return staffMediaDenial(ctx, tx, actor, id, err)
		}
		if rendition == "original" {
			if err = requireDirectoryStepUp(ctx, tx, actor, "media"); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, "UPDATE public.staff_media_grants SET consumed_at=clock_timestamp() WHERE token_digest=$1", digest)
		return err
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	data, err := store.Read(ctx, target.objectKey, target.byteLimit)
	if errors.Is(err, media.ErrObjectMissing) || (err == nil && (len(data) == 0 || (rendition == "original" && int64(len(data)) != target.byteLimit))) {
		writeStaffError(c, errStaffNotFound)
		return
	}
	if err != nil {
		writeStaffError(c, err)
		return
	}
	err = s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(c, tx, false)
		if err != nil {
			return err
		}
		current, err := readStaffMediaTarget(ctx, tx, actor, id, rendition)
		if err != nil {
			return staffMediaDenial(ctx, tx, actor, id, err)
		}
		if rendition == "original" {
			if err = requireDirectoryStepUp(ctx, tx, actor, "media"); err != nil {
				return err
			}
		}
		var live bool
		err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.staff_media_grants
			WHERE token_digest=$1 AND staff_session_id=$2 AND media_id=$3
			AND consumed_at IS NOT NULL AND expires_at>clock_timestamp())`, digest, actor.ID, id).Scan(&live)
		if err != nil {
			return err
		}
		if current.objectKey != target.objectKey || !live {
			return staffMediaDenial(ctx, tx, actor, id, pgx.ErrNoRows)
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: current.regionID,
			Action: "read_private", TargetType: "media", Reason: reason})
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", "inline")
	c.Data(http.StatusOK, target.contentType, data)
}
