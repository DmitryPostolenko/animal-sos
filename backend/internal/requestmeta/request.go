// Package requestmeta supplies server-generated technical request identifiers.
package requestmeta

import (
	"crypto/rand"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

// ID returns the same opaque ID to the HTTP response and operational log.
func ID(c *gin.Context) string {
	const key = "animalsos.request_id"
	if existing := c.GetString(key); existing != "" {
		return existing
	}
	id := pgtype.UUID{Valid: true}
	rand.Read(id.Bytes[:])
	id.Bytes[6] = id.Bytes[6]&0x0f | 0x40
	id.Bytes[8] = id.Bytes[8]&0x3f | 0x80
	value := id.String()
	c.Set(key, value)
	c.Header("X-Request-ID", value)
	return value
}
