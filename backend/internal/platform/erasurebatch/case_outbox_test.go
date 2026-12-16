package erasurebatch

import "testing"

func TestCaseOutboxDeletionFailsClosed(t *testing.T) {
	for _, invalid := range []CaseOutboxDeletion{
		{},
		NewCaseOutboxDeletion("SELECT 1"),
		NewCaseOutboxDeletion(""),
	} {
		if statement, err := invalid.CaseOutboxSQL(); err == nil || statement != "" {
			t.Fatal("invalid contribution was returned as SQL")
		}
	}
}
