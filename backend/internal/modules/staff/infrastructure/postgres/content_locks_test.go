package postgres

import (
	"testing"

	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/jackc/pgx/v5"
)

type contentLockTx struct{ pgx.Tx }
type mediaModerationTarget struct{ media.ModerationTarget }
type messageModerationTarget struct{ messaging.ModerationTarget }

func TestContentModerationBindsOwnersOnTheExistingStaffTransaction(t *testing.T) {
	tx := &contentLockTx{}
	photo, message := &mediaModerationTarget{}, &messageModerationTarget{}
	store := Store{tx: tx, bind: Bindings{
		MediaModeration: func(bound pgx.Tx) media.ModerationTarget {
			if bound != tx {
				t.Fatal("Media must receive the current Staff transaction")
			}
			return photo
		},
		MessageModeration: func(bound pgx.Tx) messaging.ModerationTarget {
			if bound != tx {
				t.Fatal("Messaging must receive the current Staff transaction")
			}
			return message
		},
	}}
	if store.MediaModeration() != photo || store.MessageModeration() != message {
		t.Fatal("Staff must use the existing bound owner ports")
	}
}
