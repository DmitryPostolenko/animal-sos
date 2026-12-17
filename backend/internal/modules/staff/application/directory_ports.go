package application

import (
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
)

type DirectoryStore interface {
	ChangeStore
	Geo() geo.Directory
}

type Directory struct {
	Access
	Work Work[DirectoryStore]
}
