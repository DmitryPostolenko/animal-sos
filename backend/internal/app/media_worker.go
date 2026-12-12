package app

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/media"
)

func RunMediaWorker(args []string) int { return run(MediaWorker, args, configureMediaWorker) }

func configureMediaWorker(_ context.Context, p *process) error {
	store, err := loadMediaStorage(p.cfg.mediaMode)
	if err != nil {
		return err
	}
	p.jobs = append(p.jobs, func(ctx context.Context) {
		media.RunWorker(ctx, p.pool, p.logger, store, media.NewVipsProcessor())
	})
	return nil
}
