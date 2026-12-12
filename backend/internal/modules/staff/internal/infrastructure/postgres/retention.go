package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func prunePending(ctx context.Context, pool *pgxpool.Pool) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, "DELETE FROM public.staff_pending WHERE expires_at <= statement_timestamp()")
}

func pruneSessions(ctx context.Context, pool *pgxpool.Pool) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, "DELETE FROM public.staff_sessions WHERE expires_at <= statement_timestamp()")
}

func pruneRoleRequests(ctx context.Context, pool *pgxpool.Pool) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, "DELETE FROM public.staff_role_requests WHERE expires_at <= statement_timestamp()")
}

func pruneDirectoryRequests(ctx context.Context, pool *pgxpool.Pool) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, "DELETE FROM public.staff_directory_requests WHERE expires_at <= statement_timestamp()")
}

func pruneMediaGrants(ctx context.Context, pool *pgxpool.Pool) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, "DELETE FROM public.staff_media_grants WHERE expires_at <= statement_timestamp()")
}

// Prune removes only expired temporary staff credentials and replay records.
func Prune(ctx context.Context, db *pgxpool.Pool) error {
	_, err := prunePending(ctx, db)
	if err != nil {
		return err
	}
	_, err = pruneSessions(ctx, db)
	if err != nil {
		return err
	}
	_, err = pruneRoleRequests(ctx, db)
	if err != nil {
		return err
	}
	_, err = pruneDirectoryRequests(ctx, db)
	if err != nil {
		return err
	}
	_, err = pruneMediaGrants(ctx, db)
	return err
}
