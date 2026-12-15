package application

import (
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
)

type ModerationStore interface {
	ChangeStore
	RoleLockStore
	Cases() cases.CaseAccess
	Visibility() cases.CaseVisibility
	Lifecycle() cases.StaffOperations
	Accounts() moderation.Accounts
	Content() moderation.Content
	MediaModeration() media.ModerationWriter
}

type Moderation struct {
	Access
	Work Work[ModerationStore]
}
