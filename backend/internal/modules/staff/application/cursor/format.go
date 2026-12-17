// Package cursor contains the original signed Staff cursor binding shapes.
// Field names, tags, omission and order are part of the signature.
package cursor

import "github.com/DmitryPostolenko/animal-sos/backend/internal/value"

type Role struct {
	Role     string   `json:"role"`
	RegionID value.ID `json:"region_id"`
}

type DirectoryFilters struct {
	RegionID          value.ID
	Kind              string `json:",omitempty"`
	State             string `json:",omitempty"`
	Category          string
	Status            string
	Unassigned        bool  `json:",omitempty"`
	Stale             bool  `json:",omitempty"`
	Urgent            bool  `json:",omitempty"`
	AreaReviewPending *bool `json:",omitempty"`
}
