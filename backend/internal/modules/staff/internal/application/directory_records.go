package application

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type RecordRequestParams struct {
	ActorID       value.ID
	Operation     string
	KeyDigest     []byte
	CommandDigest []byte
	ResultID      value.ID
}

type ReadRequestResult struct {
	Digest []byte
	ID     value.ID
}
