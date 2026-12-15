package application

import (
	"context"
	"errors"
	"time"

	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func readMediaReviewPage(ctx context.Context, tx ModerationStore, scope directoryScope, filters directoryFilters, after value.ID, limit int) ([]moderation.StaffMediaReviewItem, error) {
	return tx.Content().MediaReviewPage(ctx, moderation.StaffMediaReviewPageParams{
		GlobalScope: scope.global,
		Regions:     scope.regions,
		RegionID:    filters.RegionID,
		State:       filters.State,
		After:       after,
		Limit:       limit,
	})
}

// Lock the case first like message delivery, access checks and lifecycle actions.
func lockModeratedContent(ctx context.Context, tx ModerationStore, actor Principal, kind string, id value.ID) (lockedStaffCase, error) {
	caseID, err := tx.Content().ContentCase(ctx, id, kind)
	if errors.Is(err, value.ErrMissing) {
		return lockedStaffCase{}, denyDirectory(ctx, tx, actor, kind, "Content unavailable in current staff scope", ErrStaffNotFound)
	}
	if err != nil {
		return lockedStaffCase{}, err
	}
	records, err := lockStaffCases(ctx, tx, actor, true, caseID)
	return records[caseID], err
}

func dropModeratedMessageDelivery(ctx context.Context, tx ModerationStore, eventID value.ID) error {
	if err := tx.MessageJobs().SupersedeCaseMessage(ctx, eventID); err != nil {
		return err
	}
	return tx.MessageInbox().RemoveCaseMessageNotice(ctx, eventID)
}

type DecideMediaInput struct {
	Moderation  string `json:"moderation_state"`
	Sensitivity string `json:"sensitivity"`
	Reason      string `json:"reason"`
}

func (s Moderation) ReviewMedia(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
	request Request,
	command DecideMediaInput,
	reason string,
) (moderation.StaffMediaState, error) {
	var result moderation.StaffMediaState
	err := s.Work(ctx, func(ctx context.Context, tx ModerationStore) error {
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
		lockReviewMediaRow, err := tx.Content().LockReviewMedia(ctx, id, record.ID)
		result.ID = lockReviewMediaRow.ID
		result.Processing = lockReviewMediaRow.Processing
		result.Moderation = lockReviewMediaRow.Moderation
		result.Sensitivity = lockReviewMediaRow.Sensitivity
		if err != nil {
			return staffMediaDenial(ctx, tx, actor, id, err)
		}
		replay, err := request.replay(ctx, tx, actor.AccountID)
		if err != nil || replay.Valid {
			return err
		}
		if !result.Allows(command.Moderation, command.Sensitivity) {
			return staffTransitionDenied
		}
		stored, err := tx.MediaModeration().ApplyDecision(ctx, media.ModerationDecision{
			MediaID: id, Moderation: command.Moderation, Sensitivity: command.Sensitivity,
		})
		result.Processing = stored.Processing
		result.Moderation = stored.Moderation
		result.Sensitivity = stored.Sensitivity
		if err != nil {
			return err
		}
		return request.record(ctx, tx, id, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: record.RegionID,
			TargetType: "media", Action: "moderate", Reason: reason})
	})
	return result, err
}

type moderateMessageResult struct {
	ID        value.ID   `json:"id"`
	State     string     `json:"state"`
	UpdatedAt *time.Time `json:"updated_at"`
}

type ModerateMessageInput struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}

func (s Moderation) ReviewMessage(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
	request Request,
	command ModerateMessageInput,
	reason string,
) (moderateMessageResult, error) {
	var result moderateMessageResult
	err := s.Work(ctx, func(ctx context.Context, tx ModerationStore) error {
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
		var eventID value.ID
		lockMessageRow, err := tx.Content().LockMessage(ctx, id, record.ID)
		result.ID = lockMessageRow.ID
		eventID = lockMessageRow.EventID
		result.State = lockMessageRow.State
		result.UpdatedAt = lockMessageRow.UpdatedAt
		if errors.Is(err, value.ErrMissing) {
			return ErrStaffNotFound
		}
		if err != nil {
			return err
		}
		replay, err := request.replay(ctx, tx, actor.AccountID)
		if err != nil || replay.Valid {
			return err
		}
		next, ok := moderation.MessageState(result.State, command.Action)
		if !ok {
			return staffTransitionDenied
		}
		moderateMessageRow, err := tx.MessageModeration().ApplyMessageDecision(ctx, id, next)
		result.State = moderateMessageRow.State
		result.UpdatedAt = moderateMessageRow.UpdatedAt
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

func (s Moderation) ListMedia(ctx context.Context, c Credentials, query string) (directoryPage[moderation.StaffMediaReviewItem], error) {
	filters, limit, cursor, err := ParseDirectoryQuery(query, "media")
	if err != nil {
		return directoryPage[moderation.StaffMediaReviewItem]{}, err
	}
	return loadDirectory(ctx, s.Access, s.Work, c, filters, "media", cursor, readMediaReviewPage, limit, func(v moderation.StaffMediaReviewItem) value.ID { return v.ID })
}
