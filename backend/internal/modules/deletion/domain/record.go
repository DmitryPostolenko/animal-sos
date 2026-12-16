package domain

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

const Version = 1

type Record struct {
	Version int       `json:"version"`
	ID      value.ID  `json:"id"`
	Kind    string    `json:"kind"`
	Target  value.ID  `json:"target_id"`
	Job     value.ID  `json:"job_id"`
	At      time.Time `json:"recorded_at"`
}

func (r Record) Valid() bool {
	if r.Version != Version || !r.ID.Valid || !r.Target.Valid || r.At.IsZero() {
		return false
	}
	switch r.Kind {
	case "delete_account", "delete_case":
		return r.Job.Valid
	case "revoke_mobile_family", "revoke_staff_session", "revoke_staff_grant", "disable_push_device", "remove_regional_contact":
		return !r.Job.Valid
	default:
		return false
	}
}
