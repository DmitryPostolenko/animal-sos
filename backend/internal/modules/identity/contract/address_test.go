package contract

import (
	"testing"
)

func TestNormalizeEmail(t *testing.T) {
	if email, ok := NormalizeEmail("  DEMO@Example.Invalid "); !ok || email != "demo@example.invalid" {
		t.Fatal("expected a normalized mailbox")
	}
	for _, address := range []string{
		"DEMO <demo@example.invalid>",
		"demo@example.invalid, other@example.invalid",
		"demo@example.invalid\r\n",
	} {
		if _, ok := NormalizeEmail(address); ok {
			t.Fatal("unexpectedly accepted an address with extra mail syntax")
		}
	}
}
