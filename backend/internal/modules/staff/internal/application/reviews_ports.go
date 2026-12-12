package application

import (
	"context"

	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
)

type ReviewsStore interface {
	ChangeStore
	LimitWait(context.Context) error
	Reports() moderation.Reports
}

type Reviews struct {
	Access
	Work Work[ReviewsStore]
}
