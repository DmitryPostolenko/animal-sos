package httpapi

import (
	json "encoding/json/v2"
	"errors"
)

// PointInput requires exactly two named numbers. Each transport converts the
// result to the geo contract value for the shared WGS84 bounds check.
type PointInput struct {
	Lat float64
	Lon float64
}

func (p *PointInput) UnmarshalJSON(raw []byte) error {
	// v2 rejects duplicate names and matches case exactly. Pointers distinguish
	// zero from a missing or null coordinate.
	var fields struct {
		Lat *float64 `json:"lat"`
		Lon *float64 `json:"lon"`
	}
	if json.Unmarshal(raw, &fields, json.RejectUnknownMembers(true)) != nil || fields.Lat == nil || fields.Lon == nil {
		return errors.New("invalid point")
	}
	*p = PointInput{Lat: *fields.Lat, Lon: *fields.Lon}
	return nil
}
