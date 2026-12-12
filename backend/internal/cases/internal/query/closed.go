package query

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
)

type ClosedCase struct {
	ID           pgtype.UUID `json:"id"`
	Status       string      `json:"status"`
	ClosedAt     time.Time   `json:"closed_at"`
	Outcome      *string     `json:"outcome"`
	CancelReason *string     `json:"cancel_reason"`
}

func ProjectClosed(row sqlc.ReadClosedAssigneeCasesRow) ClosedCase {
	return ClosedCase{
		ID: row.ID, Status: row.Status, ClosedAt: row.ClosedAt.Time.UTC(),
		Outcome: textPointer(row.Outcome), CancelReason: textPointer(row.CancelReason),
	}
}
