package application

import (
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
)

type DirectoryStore interface {
	ChangeStore
	Geo() geo.Directory
	RegionCoordination() cases.RegionCoordination
}

type Directory struct {
	Access
	Work Work[DirectoryStore]
}
