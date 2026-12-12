// Package requestmeta supplies server-generated technical request identifiers.
package requestmeta

import (
	"crypto/rand"
	"fmt"

	"github.com/gin-gonic/gin"
)

// ID returns the same opaque ID to the HTTP response and operational log.
func ID(c *gin.Context) string {
	const key = "animalsos.request_id"
	if existing := c.GetString(key); existing != "" {
		return existing
	}
	var id [16]byte
	rand.Read(id[:])
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	value := fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
	c.Set(key, value)
	c.Header("X-Request-ID", value)
	return value
}
