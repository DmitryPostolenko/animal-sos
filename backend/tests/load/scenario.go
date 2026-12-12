package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	clients = 50
	rounds  = 30
	region  = "30000000-0000-4000-8000-000000000001"
	api     = "http://api:8080/api/v1"
)

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if len(os.Args) != 2 || (os.Args[1] != "foreground" && os.Args[1] != "stress" && os.Args[1] != "claims") {
		return errors.New("expected foreground, stress or claims")
	}
	db, err := pgx.Connect(ctx, "postgres://animalsos:animalsos-local-dev@postgres:5432/asos_load?sslmode=disable")
	if err != nil {
		return err
	}
	defer db.Close(ctx)
	var total, open, profiles int
	err = db.QueryRow(ctx, `SELECT count(*),count(*) FILTER (WHERE status='open'),(SELECT count(*) FROM responder_profiles) FROM cases`).Scan(&total, &open, &profiles)
	if err != nil {
		return err
	}
	if os.Args[1] != "claims" && (total != 10000 || open != 1000 || profiles != 500) {
		return errors.New("unexpected initial case/responder counts")
	}
	tokens, err := sessions(ctx, db)
	if err != nil {
		return err
	}
	if os.Args[1] == "claims" {
		return raceClaims(ctx, db, tokens)
	}
	fmt.Printf("initial cases=%d open=%d responder_profiles=%d\n", total, open, profiles)
	return workload(ctx, db, tokens, os.Args[1])
}
