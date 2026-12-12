package postgres

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func ProjectClosed(row sqlc.ReadClosedAssigneeCasesRow) model.ClosedCase {
	return model.ClosedCase{
		ID: value.ID(row.ID), Status: row.Status, ClosedAt: row.ClosedAt.Time.UTC(),
		Outcome: textPointer(row.Outcome), CancelReason: textPointer(row.CancelReason),
	}
}
