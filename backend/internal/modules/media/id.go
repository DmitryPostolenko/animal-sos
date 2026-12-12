package media

import (
	"crypto/rand"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func newID() value.ID {
	var id value.ID
	rand.Read(id.Bytes[:])
	id.Bytes[6] = id.Bytes[6]&0x0f | 0x40
	id.Bytes[8] = id.Bytes[8]&0x3f | 0x80
	id.Valid = true
	return id
}
