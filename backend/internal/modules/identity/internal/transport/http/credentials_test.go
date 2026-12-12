package transport

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCredentialPresenceIsIndependentOfValidity(t *testing.T) {
	token := strings.Repeat("a", 43)
	for _, test := range []struct {
		headers []string
		valid   bool
	}{
		{nil, false}, {[]string{""}, false}, {[]string{"Bearer bad"}, false},
		{[]string{"Bearer " + token, "Bearer " + token}, false}, {[]string{"bearer " + token}, true},
	} {
		req := httptest.NewRequest("GET", "/", nil)
		for _, h := range test.headers {
			req.Header.Add("Authorization", h)
		}
		current := CredentialsFrom(req)
		if current.Supplied() != (len(test.headers) > 0) || (current.Token() != "") != test.valid {
			t.Error("unexpected credential state")
		}
	}
}
