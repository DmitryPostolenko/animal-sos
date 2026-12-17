package contract

const (
	minPublicGridM          = 250
	maxPublicGridM          = 5000
	defaultPublicGridM      = 500
	minResponderRadiusM     = 1000
	maxResponderRadiusM     = 50000
	defaultResponderRadiusM = maxResponderRadiusM
)

// RegionPolicyInput is the Geo-owned input for a region's public precision and
// responder radius. Nil means omitted, not a request to overwrite a stored value.
type RegionPolicyInput struct {
	PublicGridM         *int
	ResponderRadiusMaxM *int
}

// Normalize checks supplied values and fills only absent create fields. The
// normalized value can be used for request identity before the authorized write.
func (p RegionPolicyInput) Normalize(create bool) (RegionPolicyInput, bool) {
	if p.PublicGridM != nil && (*p.PublicGridM < minPublicGridM || *p.PublicGridM > maxPublicGridM) {
		return p, false
	}
	if p.ResponderRadiusMaxM != nil && !ValidResponderRadius(*p.ResponderRadiusMaxM) {
		return p, false
	}
	if create {
		if p.PublicGridM == nil {
			p.PublicGridM = new(defaultPublicGridM)
		}
		if p.ResponderRadiusMaxM == nil {
			p.ResponderRadiusMaxM = new(defaultResponderRadiusM)
		}
	}
	return p, true
}

// ValidResponderRadius checks the absolute bounds. The live region can impose
// a lower limit in its spatial policy.
func ValidResponderRadius(meters int) bool {
	return meters >= minResponderRadiusM && meters <= maxResponderRadiusM
}
