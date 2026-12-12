package application

import (
	verification "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/contract"
)

type ProfilesStore interface {
	ChangeStore
	Applicants() verification.Applicants
	Verification() verification.Verification
}

type Profiles struct {
	Access
	Work Work[ProfilesStore]
}
