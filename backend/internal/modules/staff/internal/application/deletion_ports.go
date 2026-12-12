package application

import (
	erasure "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
)

type DeletionStore interface {
	ChangeStore
	Erase() erasure.Erasure
	Requests() erasure.Requests
}

type Deletion struct {
	Access
	Work Work[DeletionStore]
}
