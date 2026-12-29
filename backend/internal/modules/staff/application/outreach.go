package application

import (
	"context"
	"errors"
	"time"

	notices "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Outreach struct {
	TaskID     value.ID
	Version    int64
	Recipients []string
	Messages   []OutreachMessage
}

type OutreachMessage struct {
	Recipient string
	Type      string
	CreatedAt time.Time
	Reply     *string
}

func ReadOutreach(ctx context.Context, query CaseQuery, tx CaseworkStore, _ Principal, item lockedStaffCase) (Outreach, error) {
	if query.Raw != "" {
		return Outreach{}, ErrInvalidInput
	}
	result := Outreach{Version: item.Version, Recipients: []string{}, Messages: []OutreachMessage{}}
	channels, err := tx.Outreach().Current(ctx, item.ID)
	if err != nil {
		return Outreach{}, err
	}
	for _, ch := range channels {
		result.TaskID = ch.TaskID
		result.Recipients = append(result.Recipients, ch.Recipient)
		if ch.NoticeID.Valid {
			result.Messages = append(result.Messages, OutreachMessage{
				Recipient: ch.Recipient, Type: ch.Kind, CreatedAt: ch.CreatedAt, Reply: ch.Reply,
			})
		}
	}
	return result, nil
}

type Prompt struct {
	TaskID    value.ID
	Version   int64
	Recipient string
	Reason    string
	Contact   bool
}

func (s Casework) PostPrompt(ctx context.Context, credentials Credentials, id value.ID, cmd Prompt, request Request) (notices.PromptReceipt, error) {
	var result notices.PromptReceipt
	err := s.Work(ctx, func(ctx context.Context, tx CaseworkStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, true)
		if err != nil {
			return err
		}
		kind, action := "operator_reminder", "send_reminder"
		if cmd.Contact {
			if err := requireDirectoryStepUp(ctx, tx, actor, "case"); err != nil {
				return err
			}
			kind, action = "operator_contact", "send_reply"
		}
		rows, err := lockStaffCases(ctx, tx, actor, true, id)
		if err != nil {
			return err
		}
		if rows[id].Version != cmd.Version {
			return staffCaseVersionConflict
		}
		replay, err := request.replay(ctx, tx, actor.AccountID)
		if err != nil {
			return err
		}
		result, err = tx.Outreach().Post(ctx, notices.CasePrompt{CaseID: id, TaskID: cmd.TaskID, Recipient: cmd.Recipient, Kind: kind, ReplayID: replay})
		if errors.Is(err, value.ErrMissing) {
			return ErrStaffNotFound
		}
		if err != nil {
			return err
		}
		if !result.ID.Valid {
			return staffTransitionDenied
		}
		if replay.Valid {
			return nil
		}
		return request.record(ctx, tx, result.ID, auditEntry{
			ActorID: actor.AccountID, Action: action, TargetType: "case", TargetID: id, RegionID: rows[id].RegionID, Reason: cmd.Reason,
		})
	})
	if err != nil {
		return notices.PromptReceipt{}, err
	}
	return result, nil
}
