package authkey

import (
	"testing"
)

func TestTOTPMatchesRFC6238(t *testing.T) {
	seed := []byte("12345678901234567890")
	// The six-digit variant retains the final six digits of the SHA-1 vectors.
	for _, tt := range []struct {
		seconds int64
		code    string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
		{20000000000, "353130"},
	} {
		if new(Keys).TOTP(seed, tt.seconds/30) != tt.code {
			t.Errorf("TOTP differs from RFC 6238 at time %d", tt.seconds)
		}
	}
}
