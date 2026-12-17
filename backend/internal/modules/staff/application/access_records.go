package application

import (
	cursorfmt "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application/cursor"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type RoleScope struct {
	Role     string
	RegionID value.ID
}

func cursorRoles(roles []RoleScope) []cursorfmt.Role {
	if roles == nil {
		return nil
	}
	out := make([]cursorfmt.Role, len(roles))
	for i, role := range roles {
		out[i] = cursorfmt.Role(role)
	}
	return out
}
