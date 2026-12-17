package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Expiry struct{ Pool *pgxpool.Pool }

func (s Expiry) PrunePending(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, "DELETE FROM public.staff_pending WHERE expires_at <= statement_timestamp()")
	return err
}

func (s Expiry) PruneSessions(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, "DELETE FROM public.staff_sessions WHERE expires_at <= statement_timestamp()")
	return err
}

func (s Expiry) PruneRoleRequests(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, "DELETE FROM public.staff_role_requests WHERE expires_at <= statement_timestamp()")
	return err
}

func (s Expiry) PruneDirectoryRequests(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, "DELETE FROM public.staff_directory_requests WHERE expires_at <= statement_timestamp()")
	return err
}

func (s Expiry) PruneMediaGrants(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, "DELETE FROM public.staff_media_grants WHERE expires_at <= statement_timestamp()")
	return err
}
