// Package deletion owns deletion requests, cleanup and recovery records.
package deletion

import (
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const cleanupWindow = 30 * 24 * time.Hour

type Service struct {
	caseOps func(pgx.Tx) cases.Revoker
	db      *pgxpool.Pool
	journal *Journal
}

func New(db *pgxpool.Pool, journal *Journal, bind func(pgx.Tx) cases.Revoker) *Service {
	return &Service{caseOps: bind, db: db, journal: journal}
}

type Receipt struct {
	ID             pgtype.UUID `json:"id"`
	Status         string      `json:"status"`
	RequestedAt    time.Time   `json:"requested_at"`
	CleanupDueAt   time.Time   `json:"cleanup_due_at"`
	ExceptionCodes []string    `json:"exception_codes"`
}

type Status struct {
	ID             pgtype.UUID        `json:"id"`
	State          string             `json:"status"`
	RequestedAt    pgtype.Timestamptz `json:"requested_at"`
	CleanupDueAt   pgtype.Timestamptz `json:"cleanup_due_at"`
	CompletedAt    pgtype.Timestamptz `json:"completed_at"`
	ExceptionCodes []string           `json:"exception_codes"`
}
