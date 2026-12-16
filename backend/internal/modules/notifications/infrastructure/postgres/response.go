package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Delivery) Dispatch(ctx context.Context, event, id value.ID, kind string) (bool, error) {
	ok, err := s.q.DeliverDispatchNotifications(ctx, sqlc.DeliverDispatchNotificationsParams{EventID: pgtype.UUID(event), CaseID: pgtype.UUID(id), NoticeType: kind})
	return ok, fence(err)
}
