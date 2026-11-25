package admin

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type staffMediaState struct {
	ID          pgtype.UUID `json:"id"`
	Processing  string      `json:"processing_state"`
	Moderation  string      `json:"moderation_state"`
	Sensitivity string      `json:"sensitivity"`
}

type staffMediaReviewItem struct {
	staffMediaState
	CaseID    pgtype.UUID        `json:"case_id"`
	RegionID  pgtype.UUID        `json:"region_id"`
	CreatedAt pgtype.Timestamptz `json:"created_at"`
}

func (s *Service) listMediaForReview(c *gin.Context) {
	listDirectory(s, c, "media", readMediaReviewPage, func(item staffMediaReviewItem) pgtype.UUID { return item.ID })
}

func readMediaReviewPage(ctx context.Context, tx pgx.Tx, scope directoryScope, filters directoryFilters, after pgtype.UUID, limit int) ([]staffMediaReviewItem, error) {
	rows, err := tx.Query(ctx, `SELECT m.id,m.processing_state,m.moderation_state,m.sensitivity,m.case_id,c.region_id,u.created_at
		FROM public.case_media m JOIN public.cases c ON c.id=m.case_id
		JOIN public.media_upload_sessions u ON u.id=m.upload_id
		WHERE ($1::boolean OR c.region_id=ANY($2::uuid[]))
			AND ($3::uuid IS NULL OR c.region_id=$3) AND ($4='' OR m.moderation_state=$4)
			AND m.processing_state<>'deleted' AND (c.closed_at IS NULL OR c.closed_at>clock_timestamp()-interval '90 days')
			AND ($5::uuid IS NULL OR m.id>$5) ORDER BY m.id LIMIT $6`, scope.global, scope.regions, filters.RegionID, filters.State, after, limit)
	if err != nil {
		return nil, err
	}
	result := make([]staffMediaReviewItem, 0, limit)
	defer rows.Close()
	for rows.Next() {
		var item staffMediaReviewItem
		if err = rows.Scan(&item.ID, &item.Processing, &item.Moderation, &item.Sensitivity,
			&item.CaseID, &item.RegionID, &item.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Service) decideMedia(c *gin.Context) {
	var command struct {
		Moderation  string `json:"moderation_state"`
		Sensitivity string `json:"sensitivity"`
		Reason      string `json:"reason"`
	}
	id := readUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 8192, []string{"moderation_state", "sensitivity", "reason"}, nil, nil, &command) ||
		!slices.Contains([]string{"allowed_restricted", "blocked"}, command.Moderation) ||
		!slices.Contains([]string{"unknown", "non_graphic", "sensitive", "extreme", "prohibited"}, command.Sensitivity) ||
		(command.Moderation == "allowed_restricted" && command.Sensitivity == "prohibited") {
		writeStaffError(c, errInvalidInput)
		return
	}
	reason, valid := cleanDirectoryText(command.Reason, 500)
	if !valid {
		writeStaffError(c, errInvalidInput)
		return
	}
	command.Reason = reason
	request, err := s.newDirectoryRequest(c, "moderate_media", id, command)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	var result staffMediaState
	err = s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(c, tx, true)
		if err != nil {
			return err
		}
		if err = requireDirectoryStepUp(ctx, tx, actor, "media"); err != nil {
			return err
		}
		record, err := lockModeratedContent(ctx, tx, actor, "media", id)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `SELECT id,processing_state,moderation_state,sensitivity FROM public.case_media
			WHERE id=$1 AND case_id=$2 AND processing_state<>'deleted' FOR UPDATE`, id, record.ID).
			Scan(&result.ID, &result.Processing, &result.Moderation, &result.Sensitivity)
		if err != nil {
			return staffMediaDenial(ctx, tx, actor, id, err)
		}
		replay, err := request.replay(ctx, tx, actor.AccountID)
		if err != nil || replay.Valid {
			return err
		}
		if (result.Sensitivity == "prohibited" && command.Sensitivity != "prohibited") ||
			(command.Moderation == "allowed_restricted" && result.Processing != "ready") {
			return staffTransitionDenied
		}
		err = tx.QueryRow(ctx, `UPDATE public.case_media SET moderation_state=$2,sensitivity=$3 WHERE id=$1
			RETURNING processing_state,moderation_state,sensitivity`, id, command.Moderation, command.Sensitivity).
			Scan(&result.Processing, &result.Moderation, &result.Sensitivity)
		if err != nil {
			return err
		}
		return request.record(ctx, tx, id, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: record.RegionID,
			TargetType: "media", Action: "moderate", Reason: reason})
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *Service) moderateMessage(c *gin.Context) {
	var command struct {
		Action string `json:"action"`
		Reason string `json:"reason"`
	}
	id := readUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 8192, []string{"action", "reason"}, nil, nil, &command) ||
		!slices.Contains([]string{"hide", "remove", "restore"}, command.Action) {
		writeStaffError(c, errInvalidInput)
		return
	}
	reason, valid := cleanDirectoryText(command.Reason, 500)
	if !valid {
		writeStaffError(c, errInvalidInput)
		return
	}
	command.Reason = reason
	request, err := s.newDirectoryRequest(c, "moderate_message", id, command)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	var result struct {
		ID        pgtype.UUID        `json:"id"`
		State     string             `json:"state"`
		UpdatedAt pgtype.Timestamptz `json:"updated_at"`
	}
	err = s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(c, tx, true)
		if err != nil {
			return err
		}
		if err = requireDirectoryStepUp(ctx, tx, actor, "message"); err != nil {
			return err
		}
		record, err := lockModeratedContent(ctx, tx, actor, "message", id)
		if err != nil {
			return err
		}
		var eventID pgtype.UUID
		err = tx.QueryRow(ctx, `SELECT id,event_id,moderation_state,coalesce(moderated_at,sent_at)
			FROM public.case_messages WHERE id=$1 AND case_id=$2 FOR UPDATE`, id, record.ID).
			Scan(&result.ID, &eventID, &result.State, &result.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStaffNotFound
		}
		if err != nil {
			return err
		}
		replay, err := request.replay(ctx, tx, actor.AccountID)
		if err != nil || replay.Valid {
			return err
		}
		next := map[string]string{"hide": "hidden", "remove": "removed", "restore": "visible"}[command.Action]
		if result.State == "removed" && next != "removed" {
			return staffTransitionDenied
		}
		err = tx.QueryRow(ctx, `UPDATE public.case_messages SET moderation_state=$2,moderated_at=clock_timestamp()
			WHERE id=$1 RETURNING moderation_state,moderated_at`, id, next).Scan(&result.State, &result.UpdatedAt)
		if err != nil {
			return err
		}
		if next != "visible" {
			if err = dropModeratedMessageDelivery(ctx, tx, eventID); err != nil {
				return err
			}
		}
		return request.record(ctx, tx, id, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: record.RegionID,
			TargetType: "message", Action: "moderate", Reason: reason})
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// Lock the case first like message delivery, access checks and lifecycle actions.
func lockModeratedContent(ctx context.Context, tx pgx.Tx, actor staffPrincipal, kind string, id pgtype.UUID) (lockedStaffCase, error) {
	query := `SELECT m.case_id FROM public.case_messages m JOIN public.cases c ON c.id=m.case_id
		WHERE m.id=$1 AND (c.closed_at IS NULL OR c.closed_at>clock_timestamp()-interval '90 days')`
	if kind == "media" {
		query = `SELECT m.case_id FROM public.case_media m JOIN public.cases c ON c.id=m.case_id
			WHERE m.id=$1 AND m.processing_state<>'deleted'
			AND (c.closed_at IS NULL OR c.closed_at>clock_timestamp()-interval '90 days')`
	}
	var caseID pgtype.UUID
	err := tx.QueryRow(ctx, query, id).Scan(&caseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return lockedStaffCase{}, denyDirectory(ctx, tx, actor, kind, "Content unavailable in current staff scope", errStaffNotFound)
	}
	if err != nil {
		return lockedStaffCase{}, err
	}
	records, err := lockStaffCases(ctx, tx, actor, true, caseID)
	return records[caseID], err
}

func dropModeratedMessageDelivery(ctx context.Context, tx pgx.Tx, eventID pgtype.UUID) error {
	if _, err := tx.Exec(ctx, `UPDATE public.outbox_jobs
		SET status='superseded',lease_until=NULL,lease_token=NULL,last_error_code='GRANT_OR_EVENT_STALE'
		WHERE event_id=$1 AND kind='case_message' AND status IN ('pending','leased','failed')`, eventID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "DELETE FROM public.in_app_notifications WHERE event_id=$1 AND type='case_message_received'", eventID)
	return err
}
