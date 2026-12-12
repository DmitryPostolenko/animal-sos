package admin

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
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

func readMediaReviewPage(ctx context.Context, tx pgx.Tx, scope directoryScope, filters directoryFilters, after pgtype.UUID, limit int) ([]staffMediaReviewItem, error) {
	rows, err := postgres.MediaReviewPage(ctx, tx, postgres.MediaReviewPageParams{
		GlobalScope: scope.global,
		Regions:     scope.regions,
		RegionID:    filters.RegionID,
		State:       filters.State,
		After:       after,
		Limit:       limit,
	})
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

// Lock the case first like message delivery, access checks and lifecycle actions.
func lockModeratedContent(ctx context.Context, tx pgx.Tx, actor staffPrincipal, kind string, id pgtype.UUID) (lockedStaffCase, error) {
	var caseID pgtype.UUID
	err := postgres.ContentCase(ctx, tx, id, kind).Scan(&caseID)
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
	if _, err := postgres.CancelMessageJobs(ctx, tx, eventID); err != nil {
		return err
	}
	_, err := postgres.RemoveMessageNotifications(ctx, tx, eventID)
	return err
}

type decideMediaInput struct {
	Moderation  string `json:"moderation_state"`
	Sensitivity string `json:"sensitivity"`
	Reason      string `json:"reason"`
}

func (s *Service) reviewMedia(
	ctx context.Context,
	credentials staffCredentials,
	id pgtype.UUID,
	request directoryRequest,
	command decideMediaInput,
	reason string,
) (staffMediaState, error) {
	var result staffMediaState
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(ctx, credentials, tx, true)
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
		err = postgres.LockReviewMedia(ctx, tx, id, record.ID).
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
		err = postgres.ApplyMediaDecision(ctx, tx, id, command.Moderation, command.Sensitivity).
			Scan(&result.Processing, &result.Moderation, &result.Sensitivity)
		if err != nil {
			return err
		}
		return request.record(ctx, tx, id, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: record.RegionID,
			TargetType: "media", Action: "moderate", Reason: reason})
	})
	return result, err
}

type moderateMessageResult struct {
	ID        pgtype.UUID        `json:"id"`
	State     string             `json:"state"`
	UpdatedAt pgtype.Timestamptz `json:"updated_at"`
}

type moderateMessageInput struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}

func (s *Service) reviewMessage(
	ctx context.Context,
	credentials staffCredentials,
	id pgtype.UUID,
	request directoryRequest,
	command moderateMessageInput,
	reason string,
) (moderateMessageResult, error) {
	var result moderateMessageResult
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(ctx, credentials, tx, true)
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
		err = postgres.LockMessage(ctx, tx, id, record.ID).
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
		err = postgres.ModerateMessage(ctx, tx, id, next).Scan(&result.State, &result.UpdatedAt)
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
	return result, err
}
