package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/config"
)

func RunAdminBootstrap(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("admin-bootstrap", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	email := flags.String("email", "", "owner's existing account email")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *email == "" {
		fmt.Fprintln(stderr, "Usage: admin-bootstrap --email <owner-address>")
		return 1
	}
	databaseURL, err := config.DatabaseURLFromEnv()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := platform.MaintenancePool(ctx, databaseURL)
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
