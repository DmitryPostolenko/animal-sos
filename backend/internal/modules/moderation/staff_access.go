package moderation

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/internal/infrastructure/postgres/staff"
	"github.com/jackc/pgx/v5"
)

func StaffReview(tx pgx.Tx) contract.Review { return staff.Bind(tx) }
