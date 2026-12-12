package deletion

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion/internal/postgres"
	"github.com/jackc/pgx/v5"
)

// FlushJournal mirrors committed revocations without changing access. A retry
// can safely adopt the same file after a crash before the acknowledgement.
func (s *Service) FlushJournal(ctx context.Context) (int, error) {
	const batchSize = 50
	var count int
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		rows, err := postgres.PendingEntries(ctx, tx, batchSize)
		if err != nil {
			return err
		}
		var records []JournalRecord
		for rows.Next() {
			item := JournalRecord{Version: journalVersion}
			if err = rows.Scan(&item.ID, &item.Kind, &item.Target, &item.Job, &item.At); err != nil {
				rows.Close()
				return err
			}
			item.At = item.At.UTC()
			records = append(records, item)
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return err
		}
		for _, item := range records {
			if err = s.journal.Write(item); err != nil {
				return err
			}
			if _, err = postgres.MarkMirrored(ctx, tx, item.ID); err != nil {
				return err
			}
		}
		count = len(records)
		return nil
	})
	return count, err
}
