package domain

// ValidRadius bounds pilot coverage checks. A region may impose a lower cap.
func ValidRadius(meters int) bool { return meters >= 1000 && meters <= 50000 }
