package application

import (
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	notices "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	verification "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/contract"
)

type CaseworkStore interface {
	ChangeStore
	Applicants() verification.Applicants
	Cases() cases.CaseAccess
	Lifecycle() cases.StaffOperations
	Messages() messaging.StaffHistory
	Outreach() notices.CaseOutreach
}

type Casework struct {
	Access
	Work Work[CaseworkStore]
}
