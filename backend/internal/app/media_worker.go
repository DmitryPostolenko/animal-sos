package app

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/media"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/config"
)

func RunMediaWorker(args []string) int { return run(config.MediaWorker, args, configureMediaWorker) }

func configureMediaWorker(_ context.Context, p *process) error {
	store, err := mediaStorage(p.cfg.Storage)
	if err != nil {
		return err
	}
	p.jobs = append(p.jobs, func(ctx context.Context) {
		media.RunWorker(ctx, p.pool, p.logger, store, media.NewVipsProcessor())
	})
	return nil
}
