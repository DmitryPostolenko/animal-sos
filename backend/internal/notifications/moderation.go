package notifications

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/notifications/internal/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ProcessModerationNotices projects a bounded batch into the private inbox.
// The write and acknowledgement share one transaction and never send push.
func ProcessModerationNotices(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	tag, err := postgres.DeliverNotices(ctx, pool, workerBatchSize)
	return int(tag.RowsAffected()), err
}
