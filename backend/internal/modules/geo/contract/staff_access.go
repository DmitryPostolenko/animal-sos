package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// Directory is bound to the caller transaction after staff authorization.
type Directory interface {
	ContactPage(ctx context.Context, p StaffContactPageParams) ([]StaffContact, error)
	CheckContactRegion(ctx context.Context, region value.ID) (value.ID, error)
	LockContact(ctx context.Context, id value.ID, globalScope bool, regions []value.ID) (ContactRecord, error)
	ContactTime(ctx context.Context) (time.Time, error)
	InsertContact(ctx context.Context, p StaffInsertContactParams) (ContactRecord, error)
	UpdateContact(ctx context.Context, p StaffUpdateContactParams) (ContactRecord, error)
	RemoveContact(ctx context.Context, id value.ID) error
	RegionPage(ctx context.Context, globalScope bool, regions []value.ID, after value.ID, limit int) ([]StaffRegion, error)
	LockRegion(ctx context.Context, id value.ID) (StaffRegion, error)
	Region(ctx context.Context, replayID value.ID) (StaffRegion, error)
	SaveRegion(ctx context.Context, change RegionChange) (StaffRegion, error)
}
