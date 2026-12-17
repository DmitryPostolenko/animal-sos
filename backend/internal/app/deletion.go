package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	deletion "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/wiring/postgres"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/wiring/postgres"
	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/wiring/postgres"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	staff "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/config"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/database"
)

func openDeletionJournal(cfg config.Journal) (*deletion.Journal, error) {
	journal, err := deletion.OpenJournal(cfg.Directory, cfg.Key)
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
	cfg, err := config.LoadRecovery()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	journal, err := openDeletionJournal(cfg.Journal)
	if err != nil {
		return err
	}
	pool, err := database.MaintenancePool(ctx, cfg.DatabaseURL)
	if err != nil {
		return errors.New("failed to initialize the recovery database pool")
	}
	defer pool.Close()
	service := deletion.New(pool, journal, cases.Revocations, cases.ErasureJobs, notifications.CaseErasureInbox, staff.ErasureGrants, media.Erasure, identity.ErasureStatus, cases.ErasureAccess, messaging.ErasureHistory, media.ErasureCleanupTracking(), cases.ErasureObservationDelete(), cases.ErasureOutboxDelete(), cases.ErasureSenderOutboxDelete())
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
	cutoff, err := readCheckpoint(cfg.CheckpointFile)
	if err != nil {
		return err
	}
	if err := service.ReplayCheckpoint(ctx, cutoff, cfg.CheckpointSHA256); err != nil {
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
