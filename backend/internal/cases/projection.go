package cases

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
)

type exactLocation struct {
	geo.Point
	Source    string   `json:"source"`
	AccuracyM *float64 `json:"accuracy_m"`
}

func omitsPublicPoint(visibility, animalType string) bool {
	return visibility != "listed" || animalType == "bird" || animalType == "wild_mammal" || animalType == "reptile"
}
