package application

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type InsertMediaGrantParams struct {
	GrantDigest []byte
	ID          value.ID
	MediaID     value.ID
	Rendition   string
	Reason      string
	ExpiresAt   time.Time
}

type MediaGrantResult struct {
	Rendition string
	Reason    string
}
