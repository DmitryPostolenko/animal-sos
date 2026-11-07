package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("admin-bootstrap", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	email := flags.String("email", "", "owner's existing account email")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *email == "" {
		fmt.Fprintln(stderr, "Usage: admin-bootstrap --email <owner-address>")
		return 1
	}
	if os.Getenv("APP_ENV") != "dev" {
		fmt.Fprintln(stderr, "APP_ENV must be dev.")
		return 1
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if strings.TrimSpace(databaseURL) == "" {
		fmt.Fprintln(stderr, "DATABASE_URL is required.")
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, databaseURL)
	if err == nil {
		defer db.Close()
		err = admin.Bootstrap(ctx, db, *email)
	}
	switch {
	case err == nil:
		fmt.Fprintln(stdout, "Initial administrator grant created.")
		return 0
	case errors.Is(err, admin.ErrBootstrapEmail), errors.Is(err, admin.ErrBootstrapAccount), errors.Is(err, admin.ErrBootstrapAlreadyRun):
		fmt.Fprintln(stderr, err)
	default:
		fmt.Fprintln(stderr, "Staff bootstrap could not reach or update the database.")
	}
	return 1
}
