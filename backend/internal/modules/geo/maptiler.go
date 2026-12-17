package geo

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/infrastructure/maptiler"
)

// MapTilerGeocoder constructs the configured provider without making a request.
// An empty key keeps optional address lookup disabled.
func MapTilerGeocoder(key string) contract.Geocoder {
	if key == "" {
		return nil
	}
	return maptiler.New(key)
}
