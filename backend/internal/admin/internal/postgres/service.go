package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func PrunePending(ctx context.Context, pool *pgxpool.Pool) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, "DELETE FROM public.staff_pending WHERE expires_at <= statement_timestamp()")
}

func PruneSessions(ctx context.Context, pool *pgxpool.Pool) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, "DELETE FROM public.staff_sessions WHERE expires_at <= statement_timestamp()")
}

func PruneRoleRequests(ctx context.Context, pool *pgxpool.Pool) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, "DELETE FROM public.staff_role_requests WHERE expires_at <= statement_timestamp()")
}

func PruneDirectoryRequests(ctx context.Context, pool *pgxpool.Pool) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, "DELETE FROM public.staff_directory_requests WHERE expires_at <= statement_timestamp()")
}

func PruneMediaGrants(ctx context.Context, pool *pgxpool.Pool) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, "DELETE FROM public.staff_media_grants WHERE expires_at <= statement_timestamp()")
}
