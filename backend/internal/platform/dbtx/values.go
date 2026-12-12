package dbtx

import (
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func Result(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return value.ErrMissing
	}
	return err
}

func UUIDs(ids []value.ID) []pgtype.UUID {
	if ids == nil {
		return nil
	}
	out := make([]pgtype.UUID, len(ids))
	for i, id := range ids {
		out[i] = pgtype.UUID(id)
	}
	return out
}
