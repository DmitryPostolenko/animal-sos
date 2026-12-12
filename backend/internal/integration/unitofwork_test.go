package integration

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Use one physical connection so the temporary table cannot survive the test.
// A nested attempt to acquire a second connection fails at the deadline.
func TestUnitOfWorkIntegration(t *testing.T) {
	if os.Getenv("MOBILE_AUTH_INTEGRATION") != "1" {
		t.Skip("requires the isolated Compose database")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	cfg.MinConns, cfg.MinIdleConns, cfg.MaxConns = 0, 0, 1
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("could not open test pool")
	}
	defer db.Close()
	if _, err = db.Exec(ctx, "CREATE TEMP TABLE attempts (source text NOT NULL)"); err != nil {
		t.Fatal("temporary table unavailable")
	}

	rejected := errors.New("rejected")
	for _, tc := range []struct {
		name                string
		nested, outer, want error
		total               int
	}{
		{"outer failure", nil, rejected, rejected, 0},
		{"nested failure", rejected, nil, rejected, 0},
		{"denial", unitofwork.CommitDenial(rejected), nil, rejected, 2},
		{"success", nil, nil, nil, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := unitofwork.Run(ctx, db, func(ctx context.Context, tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, "INSERT INTO attempts VALUES ('outer')"); err != nil {
					return err
				}
				err := unitofwork.Run(ctx, db, func(ctx context.Context, inner pgx.Tx) error {
					if _, err := inner.Exec(ctx, "INSERT INTO attempts VALUES ('inner')"); err != nil {
						return err
					}
					return tc.nested
				})
				if err != nil {
					return err
				}
				return tc.outer
			})
			if err != tc.want {
				t.Fatal("unexpected transaction outcome")
			}
			var count int
			if err := db.QueryRow(ctx, "SELECT count(*) FROM attempts").Scan(&count); err != nil || count != tc.total {
				t.Fatalf("expected %d durable writes, got %d", tc.total, count)
			}
		})
	}
}
