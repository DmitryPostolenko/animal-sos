// Package erasuretracking seals the one Media contribution to Erasure tracking.
// It does not provide a batch, transaction or arbitrary SQL builder.
package erasuretracking

import (
	"crypto/sha256"
	"errors"
	"fmt"
)

const cleanupUpdateDigest = "269f37fa1646473a53ff0bef3ebe3a1aaeb8b992c30edd95da2c2e254e152f9e"

// CleanupUpdate is the immutable registry UPDATE leg of the shared statement.
type CleanupUpdate struct{ sql string }

// NewCleanupUpdate accepts only the original Media UPDATE.
func NewCleanupUpdate(sql string) CleanupUpdate {
	if fmt.Sprintf("%x", sha256.Sum256([]byte(sql))) != cleanupUpdateDigest {
		return CleanupUpdate{}
	}
	return CleanupUpdate{sql: sql}
}

// CleanupUpdateSQL supplies the validated leg to the Erasure adapter only.
func (u CleanupUpdate) CleanupUpdateSQL() (string, error) {
	if u.sql == "" {
		return "", errors.New("media cleanup tracking contribution is unavailable")
	}
	return u.sql, nil
}
