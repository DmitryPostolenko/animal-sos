package erasurebatch

import "testing"

func TestCaseObservationDeletionFailsClosed(t *testing.T) {
	for _, invalid := range []CaseObservationDeletion{
		{},
		NewCaseObservationDeletion("SELECT 1"),
		NewCaseObservationDeletion(""),
	} {
		if statement, err := invalid.CaseObservationSQL(); err == nil || statement != "" {
			t.Fatal("invalid contribution was returned as SQL")
		}
	}
}
