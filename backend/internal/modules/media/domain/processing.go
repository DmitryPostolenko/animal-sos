package domain

import (
	"errors"
)

const (
	ProcessedLimit = 2 << 20
	PreviewLimit   = 256 << 10
	MaxAttempts    = 4
)

var ErrInvalidImage = errors.New("invalid or unsupported image")

type Derivatives struct {
	Processed, Preview []byte
	ContentType        string
}

func (d Derivatives) Valid() bool {
	return d.ContentType == "image/jpeg" && len(d.Processed) > 0 && len(d.Processed) <= ProcessedLimit && len(d.Preview) > 0 && len(d.Preview) <= PreviewLimit
}

type Completion struct {
	OwnerActive, CaseActive, Allowed bool
	Success, Permanent               bool
	Attempts                         int
}

func (c Completion) State() string {
	switch {
	case !c.OwnerActive || !c.CaseActive || !c.Allowed:
		return "failed"
	case c.Success:
		return "ready"
	case c.Permanent || c.Attempts >= MaxAttempts:
		return "failed"
	default:
		return "queued"
	}
}
