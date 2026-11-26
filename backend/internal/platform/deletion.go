package platform

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openDeletionJournal() (*deletion.Journal, error) {
	key, err := readIdentityKey("DELETION_JOURNAL_KEY")
	if err != nil {
		return nil, err
	}
	journal, err := deletion.OpenJournal(os.Getenv("DELETION_JOURNAL_DIR"), key)
	if err != nil {
		return nil, errors.New("failed to open the deletion journal")
	}
	return journal, nil
}

func runDeletionWorker(ctx context.Context, service *deletion.Service, cleanupEnabled bool, logger *slog.Logger) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	nextRetention := time.Now()
	for ctx.Err() == nil {
		batch, cancel := context.WithTimeout(ctx, 8*time.Second)
		_, err := service.FlushJournal(batch)
		cancel()
		if err != nil && ctx.Err() == nil {
			logger.Error("deletion journal synchronization failed")
		}
		if cleanupEnabled {
			batch, cancel = context.WithTimeout(ctx, 25*time.Second)
			_, err := service.ProcessCleanup(batch)
			cancel()
			if err != nil && ctx.Err() == nil {
				logger.Error("deletion job cleanup failed")
			}
			if time.Now().After(nextRetention) {
				batch, cancel = context.WithTimeout(ctx, 25*time.Second)
				err := service.PruneRetention(batch)
				cancel()
				if err != nil && ctx.Err() == nil {
					logger.Error("privacy retention cleanup failed")
				}
				nextRetention = time.Now().Add(time.Minute)
			}
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

func runJournalRecovery(action string) error {
	if os.Getenv("DELETION_RECOVERY_MODE") != "true" ||
		os.Getenv("WORKER_DELIVERY_ENABLED") != "false" || os.Getenv("PUSH_MODE") != "off" ||
		os.Getenv("SMTP_MODE") != "off" {
		return errors.New("journal recovery requires explicit recovery mode and disabled delivery")
	}
	cfg, err := loadConfig(Worker)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	journal, err := openDeletionJournal()
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, cfg.databaseURL)
	if err != nil {
		return errors.New("failed to initialize the recovery database pool")
	}
	defer pool.Close()
	service := deletion.New(pool, journal)
	if action == "seal-deletion-journal" {
		cutoff, err := service.SealCheckpoint(ctx)
		if err != nil {
			return errors.New("deletion journal checkpoint failed")
		}
		if _, err := os.Stdout.Write(cutoff); err != nil {
			return errors.New("deletion journal checkpoint could not be written")
		}
		return nil
	}
	cutoff, err := readCheckpoint(os.Getenv("DELETION_JOURNAL_CHECKPOINT_FILE"))
	if err != nil {
		return err
	}
	if err := service.ReplayCheckpoint(ctx, cutoff, os.Getenv("DELETION_JOURNAL_CHECKPOINT_SHA256")); err != nil {
		return errors.New("deletion journal replay failed checkpoint or database validation")
	}
	return nil
}

func readCheckpoint(path string) ([]byte, error) {
	const maxCheckpointSize = 4096
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxCheckpointSize {
		return nil, errors.New("deletion journal checkpoint file is unavailable or invalid")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("deletion journal checkpoint file is unavailable")
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, maxCheckpointSize+1))
	if err != nil || len(body) == 0 || len(body) > maxCheckpointSize {
		return nil, errors.New("deletion journal checkpoint file is invalid")
	}
	return body, nil
}
