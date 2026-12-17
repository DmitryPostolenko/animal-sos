// Package postgres assembles the Rescue context over the existing database.
// A sub-capability keeps ownership of its use cases and SQL.
package postgres

import (
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/wiring/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewConversations binds the existing Case lock into the Messaging write unit.
// Staff still owns access, scope and audit for its history surface.
func NewConversations(pool *pgxpool.Pool, account func(pgx.Tx) identity.ActiveAccount, enabled bool, key, staffKey [32]byte) (*messaging.Module, error) {
	return messaging.New(pool, messaging.Dependencies{Account: account, Lock: cases.LockForMessage}, messaging.Config{
		Enabled: enabled, Key: key, StaffKey: staffKey,
	})
}
