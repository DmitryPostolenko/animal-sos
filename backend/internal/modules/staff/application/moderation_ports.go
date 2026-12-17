package application

import (
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	notices "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
)

type ModerationStore interface {
	ChangeStore
	RoleLockStore
	Cases() cases.CaseAccess
	Visibility() cases.CaseVisibility
	Suspension() cases.SuspensionCoordination
	Accounts() moderation.Accounts
	AccountStatus() identity.AccountModerationTarget
	Content() moderation.Content
	MediaModeration() media.ModerationTarget
	MessageModeration() messaging.ModerationTarget
	MessageJobs() cases.MessageJobs
	MessageInbox() notices.MessageInbox
}

type Moderation struct {
	Access
	Work Work[ModerationStore]
}
