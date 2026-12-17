// Package checkpoint defines the authenticated v1 cutoff record. It is not
// an HTTP model. Names, order and time encoding are part of the signed format.
package checkpoint

import "time"

type Cut struct {
	Version int       `json:"version"`
	At      time.Time `json:"sealed_at"`
	Count   int       `json:"records"`
	Digest  string    `json:"journal_sha256"`
}

type Signed struct {
	Checkpoint Cut    `json:"checkpoint"`
	MAC        string `json:"mac"`
}
