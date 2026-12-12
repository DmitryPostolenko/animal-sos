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

type MediaTargetParams struct {
	ID          value.ID
	Rendition   string
	GlobalScope bool
	Regions     []value.ID
	ExpiresAt   time.Time
}

type MediaTargetResult struct {
	RegionID    value.ID
	ObjectKey   string
	ContentType string
	ByteLimit   int64
	ExpiresAt   time.Time
}

type MediaGrantResult struct {
	Rendition string
	Reason    string
}
