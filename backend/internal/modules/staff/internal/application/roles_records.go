package application

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type SaveRoleRequestParams struct {
	ActorID       value.ID
	Action        string
	KeyDigest     []byte
	CommandDigest []byte
	ID            value.ID
}

type RoleRequestResult struct {
	RecordedDigest []byte
	ResultID       value.ID
}
