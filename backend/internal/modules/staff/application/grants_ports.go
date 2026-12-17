package application

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type GrantsStore interface {
	AccessStore
	RoleLockStore
	AuditPage(ctx context.Context, p AuditPageParams) ([]AuditEvent, error)
	CheckRoleRegion(ctx context.Context, regionID value.ID) (value.ID, error)
	ClearPendingSessions(ctx context.Context, userID value.ID) error
	CreateRole(ctx context.Context, userID value.ID, role string, regionID value.ID) (RoleGrant, error)
	ExpireRoleRequest(ctx context.Context, actorID value.ID, action string, keyDigest []byte) error
	LockOtherAdmins(ctx context.Context, userID value.ID) (value.ID, error)
	LockRoleAccount(ctx context.Context, userID value.ID) (string, error)
	ReadRole(ctx context.Context, grantID value.ID, userID value.ID) (RoleGrant, error)
	RevokeRole(ctx context.Context, id value.ID) error
	RevokeSessions(ctx context.Context, userID value.ID) error
	RoleRequest(ctx context.Context, actorID value.ID, action string, keyDigest []byte) (RoleRequestResult, error)
	SaveRoleRequest(ctx context.Context, p SaveRoleRequestParams) error
}

type Grants struct {
	Access
	Work Work[GrantsStore]
}
