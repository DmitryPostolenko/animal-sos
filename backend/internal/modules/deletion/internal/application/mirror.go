package application

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Entry struct {
	Record   domain.Record
	Mirrored bool
}

type MirrorStore interface {
	Pending(context.Context, int) ([]domain.Record, error)
	Acknowledge(context.Context, value.ID) error
	Lock(context.Context) error
	Time(context.Context) (time.Time, error)
	MissingJob(context.Context) (bool, error)
	Entries(context.Context) ([]Entry, error)
}

type Archive interface {
	Journal
	Records() ([]domain.Record, error)
	Sign([]byte) []byte
}

type Maintenance struct {
	Journal Archive
	Mirror  func(context.Context, func(context.Context, MirrorStore) error) error
	Recover func(context.Context, func(context.Context, ReplayStore) error) error
}

func (s Maintenance) FlushJournal(ctx context.Context) (int, error) {
	var count int
	err := s.Mirror(ctx, func(ctx context.Context, tx MirrorStore) error {
		records, err := tx.Pending(ctx, 50)
		if err != nil {
			return err
		}
		for _, item := range records {
			if err = s.Journal.Write(item); err != nil {
				return err
			}
			if err = tx.Acknowledge(ctx, item.ID); err != nil {
				return err
			}
		}
		count = len(records)
		return nil
	})
	return count, err
}
