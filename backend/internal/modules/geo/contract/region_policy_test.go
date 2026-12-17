package contract

import "testing"

func TestRegionPolicyNormalization(t *testing.T) {
	empty := RegionPolicyInput{}
	patch, ok := empty.Normalize(false)
	if !ok || patch != empty {
		t.Fatal("a patch must leave absent policy values absent")
	}
	create, ok := empty.Normalize(true)
	if !ok || create.PublicGridM == nil || *create.PublicGridM != 500 ||
		create.ResponderRadiusMaxM == nil || *create.ResponderRadiusMaxM != 50000 {
		t.Fatal("wrong create policy defaults")
	}
	again, ok := create.Normalize(true)
	if !ok || again != create || empty != (RegionPolicyInput{}) {
		t.Fatal("normalization must preserve explicit values and not mutate the input")
	}

	policy := RegionPolicyInput{PublicGridM: new(250)}
	normalized, ok := policy.Normalize(true)
	if !ok || normalized.PublicGridM != policy.PublicGridM ||
		normalized.ResponderRadiusMaxM == nil || *normalized.ResponderRadiusMaxM != 50000 {
		t.Fatal("normalize only the missing field on create")
	}
	invalid := RegionPolicyInput{PublicGridM: new(5001)}
	if got, ok := invalid.Normalize(true); ok || got != invalid {
		t.Fatal("invalid policy must not be normalized")
	}
}
