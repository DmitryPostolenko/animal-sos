package deletion

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// FlushJournal mirrors committed revocations without changing access. A retry
// can safely adopt the same file after a crash before the acknowledgement.
func (s *Service) FlushJournal(ctx context.Context) (int, error) {
	const batchSize = 50
	var count int
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id,kind,target_id,job_id,recorded_at FROM public.privacy_journal_entries
			WHERE mirrored_at IS NULL ORDER BY recorded_at,id LIMIT $1 FOR UPDATE SKIP LOCKED`, batchSize)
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
			if _, err = tx.Exec(ctx, "UPDATE public.privacy_journal_entries SET mirrored_at=clock_timestamp() WHERE id=$1", item.ID); err != nil {
				return err
			}
		}
		count = len(records)
		return nil
	})
	return count, err
}
