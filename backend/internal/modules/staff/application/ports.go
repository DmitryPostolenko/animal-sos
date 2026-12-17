package application

import (
	"context"
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type AuditorStore interface {
	RecordAudit(ctx context.Context, p RecordAuditParams) error
}

type AccessStore interface {
	AuditorStore
	ActiveRoles(ctx context.Context, accountID value.ID) ([]RoleScope, error)
	CheckStepUp(ctx context.Context, stepUpUntil *time.Time) (bool, error)
	LockSession(ctx context.Context, digest []byte, accountID value.ID) (LockSessionResult, error)
	LockStaffAccount(ctx context.Context, accountID value.ID) (string, error)
	SessionAccount(ctx context.Context, digest []byte) (value.ID, error)
}

type RoleLockStore interface {
	LockRoleChanges(ctx context.Context) error
}

type ChangeStore interface {
	AccessStore
	ExpireRequest(ctx context.Context, actorID value.ID, operation string, keyDigest []byte) error
	ReadRequest(ctx context.Context, actorID value.ID, operation string, keyDigest []byte) (ReadRequestResult, error)
	RecordRequest(ctx context.Context, p RecordRequestParams) error
}

type CaseScopeStore interface {
	AuditorStore
	Cases() cases.CaseAccess
}

type FactorKeys interface {
	Token() string
	Random([]byte)
	TOTP([]byte, int64) string
	Open(value.ID, []byte) ([]byte, error)
	Seal(value.ID, []byte) []byte
}
