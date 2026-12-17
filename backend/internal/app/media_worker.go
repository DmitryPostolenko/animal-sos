package app

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media"
	mediaPG "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/config"
)

func RunMediaWorker(args []string) int { return run(config.MediaWorker, args, configureMediaWorker) }

func configureMediaWorker(_ context.Context, p *process) error {
	store, err := mediaStorage(p.cfg.Storage)
	if err != nil {
		return err
	}
	p.jobs = append(p.jobs, func(ctx context.Context) {
		mediaPG.NewWorker(p.pool, store, media.NewVipsProcessor()).Run(ctx, p.logger)
	})
	return nil
}
