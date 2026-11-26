package platform

import (
	"context"
	"errors"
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

func replayDeletionJournal() error {
	if os.Getenv("DELETION_RECOVERY_MODE") != "true" ||
		os.Getenv("WORKER_DELIVERY_ENABLED") != "false" || os.Getenv("PUSH_MODE") != "off" {
		return errors.New("journal replay requires explicit recovery mode and disabled delivery")
	}
	cfg, err := loadConfig(Worker)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	journal, err := openDeletionJournal()
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, cfg.databaseURL)
	if err != nil {
		return errors.New("failed to initialize the recovery database pool")
	}
	defer pool.Close()
	if err := deletion.New(pool, journal).ReplayJournal(ctx); err != nil {
		return errors.New("deletion journal replay failed")
	}
	return nil
}
