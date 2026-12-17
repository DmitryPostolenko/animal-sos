package transport

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/command"
	"reflect"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
)

func TestCasePatchNormalizesEquivalentRequests(t *testing.T) {
	canonical := func(body string) command.Patch {
		t.Helper()
		patch, ok := parseCasePatch([]byte(body))
		if !ok {
			t.Fatal("valid patch rejected")
		}
		return patch
	}
	first := canonical(`{"description":"DEMO","observations":["visible_injury","near_traffic"],"location":{"lat":0,"lon":0,"source":"manual"}}`)
	second := canonical(`{"location":{"lon":-0.0,"source":"manual","accuracy_m":null,"lat":0,"confirmed":true},"observations":["near_traffic","visible_injury"],"description":"D\u0045MO"}`)
	if !reflect.DeepEqual(first, second) {
		t.Fatal("equivalent patches normalized differently")
	}
	if reflect.DeepEqual(canonical(`{"observations":[]}`), canonical(`{"observations":[],"description":null}`)) {
		t.Fatal("omitting description and clearing it produced the same patch")
	}
}

func TestCasePatchRejectsInvalidProperties(t *testing.T) {
	tests := map[string]string{
		"empty object":            `{}`,
		"mutable version in body": `{"version":1,"description":"DEMO"}`,
		"duplicate nullable":      `{"description":null,"descripti\u006fn":"DEMO"}`,
		"null non-nullable":       `{"reporter_is_nearby":null}`,
		"unconfirmed GPS":         `{"location":{"lat":0,"lon":0,"source":"gps"}}`,
		"assignment without consent": `{"contact_sharing":{"phone":null,"share_with_assignee":false,
			"assignment_id":"53fa110a-0000-4000-8000-000000000001"}}`,
		"consent without phone or assignment": `{"contact_sharing":{"phone":null,"share_with_assignee":true}}`,
		"invalid phone":                       `{"contact_sharing":{"phone":"123","share_with_assignee":false}}`,
		"missing nullable phone":              `{"contact_sharing":{"share_with_assignee":false}}`,
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			if _, ok := parseCasePatch([]byte(body)); ok {
				t.Fatal("invalid patch accepted")
			}
		})
	}
}

func TestCasePatchVersionRequiresOneQuotedSafeInteger(t *testing.T) {
	for _, current := range []struct {
		values []string
		want   int64
		err    error
	}{
		{nil, 0, contract.ErrVersionRequired},
		{[]string{`"1"`}, 1, nil},
		{[]string{`"9007199254740991"`}, contract.MaxVersion, nil},
		{[]string{`"9007199254740992"`}, 0, contract.ErrInvalid},
		{[]string{`"1"`, `"1"`}, 0, contract.ErrInvalid},
		{[]string{`"1", "2"`}, 0, contract.ErrInvalid},
		{[]string{`W/"1"`}, 0, contract.ErrInvalid},
		{[]string{`*`}, 0, contract.ErrInvalid},
		{[]string{`"0"`}, 0, contract.ErrInvalid},
		{[]string{`"01"`}, 0, contract.ErrInvalid},
		{[]string{`"-1"`}, 0, contract.ErrInvalid},
		{[]string{""}, 0, contract.ErrInvalid},
	} {
		got, err := contract.ExpectedCaseVersion(current.values)
		if err != current.err || got != current.want {
			t.Fatalf("If-Match %q returned (%d, %v), want (%d, %v)", current.values, got, err, current.want, current.err)
		}
	}
}
