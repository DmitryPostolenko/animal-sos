package erasurebatch

import "testing"

func TestSenderOutboxDeletionFailsClosed(t *testing.T) {
	for _, invalid := range []SenderOutboxDeletion{
		{},
		NewSenderOutboxDeletion("SELECT 1"),
		NewSenderOutboxDeletion(""),
	} {
		if statement, err := invalid.SenderOutboxSQL(); err == nil || statement != "" {
			t.Fatal("invalid contribution was returned as SQL")
		}
	}
}
