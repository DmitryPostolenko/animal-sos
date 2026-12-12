package application

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type ReplayStore interface {
	IntakeStore
	Prepare(context.Context, []domain.Record) error
	Exists(context.Context, value.ID, string) (bool, error)
	RevokeFamily(context.Context, value.ID, time.Time) error
	RevokeSessions(context.Context, value.ID, time.Time) error
	RevokeGrants(context.Context, value.ID, time.Time) error
	DisableDevices(context.Context, value.ID, time.Time) error
	RemoveContacts(context.Context, value.ID, time.Time) error
}

// ReplayJournal applies the authenticated privacy journal to an isolated, migrated
// snapshot. The caller keeps inbound traffic and delivery workers offline until
// cleanup and recovery checks finish. Absent targets are never recreated.
func (s Maintenance) ReplayJournal(ctx context.Context) error {
	records, err := s.Journal.Records()
	if err != nil {
		return err
	}
	return s.replayRecords(ctx, records)
}

func (s Maintenance) replayRecords(ctx context.Context, records []domain.Record) error {
	return s.Recover(ctx, func(ctx context.Context, tx ReplayStore) error {
		if err := tx.Prepare(ctx, records); err != nil {
			return err
		}
		for _, record := range records {
			if err := s.replayRecord(ctx, tx, record); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s Maintenance) replayRecord(ctx context.Context, tx ReplayStore, r domain.Record) error {
	switch r.Kind {
	case "delete_account", "delete_case":
		exists, err := tx.Exists(ctx, r.Target, r.Kind)
		if err != nil || !exists {
			return err
		}
		intake := Intake{Store: tx, Journal: s.Journal}
		if r.Kind == "delete_account" {
			_, err = intake.startAccount(ctx, r.Target, r)
			return err
		}
		return intake.startCase(ctx, r.Target, value.ID{}, r)
	case "revoke_mobile_family":
		return tx.RevokeFamily(ctx, r.Target, r.At)
	case "revoke_staff_session":
		return tx.RevokeSessions(ctx, r.Target, r.At)
	case "revoke_staff_grant":
		return tx.RevokeGrants(ctx, r.Target, r.At)
	case "disable_push_device":
		return tx.DisableDevices(ctx, r.Target, r.At)
	case "remove_regional_contact":
		return tx.RemoveContacts(ctx, r.Target, r.At)
	default:
		return errors.New("unsupported recovery record")
	}
}
