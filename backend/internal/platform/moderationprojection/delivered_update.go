// Package moderationprojection seals the original Moderation marker write.
// It supplies no batch, transaction or arbitrary statement builder.
package moderationprojection

import (
	"crypto/sha256"
	"errors"
	"fmt"
)

const deliveredUpdateDigest = "8d4d69160ce2d2b75ded38eaedf9d4c1db966bf685ff9cdd2d45d6662820703d"

// DeliveredUpdate is the immutable marker leg of the joint projection.
type DeliveredUpdate struct{ sql string }

// NewDeliveredUpdate accepts only the original Moderation UPDATE.
func NewDeliveredUpdate(sql string) DeliveredUpdate {
	if fmt.Sprintf("%x", sha256.Sum256([]byte(sql))) != deliveredUpdateDigest {
		return DeliveredUpdate{}
	}
	return DeliveredUpdate{sql: sql}
}

// DeliveredUpdateSQL exposes the sealed leg only to trusted infrastructure.
func (u DeliveredUpdate) DeliveredUpdateSQL() (string, error) {
	if u.sql == "" {
		return "", errors.New("moderation delivered marker contribution is unavailable")
	}
	return u.sql, nil
}
