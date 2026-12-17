package transport

import (
	"encoding/json"
	"testing"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
)

func TestEmptyStaffHistoryWire(t *testing.T) {
	view := presentStaffHistory(application.StaffHistoryPage{
		View:          "private",
		DirectoryPage: application.DirectoryPage[cases.StaffHistoryEntry]{Items: []cases.StaffHistoryEntry{}},
	})
	encoded, err := json.Marshal(view)
	const want = `{"view":"private","items":[],"next_cursor":null}`
	if err != nil || string(encoded) != want {
		t.Fatal("empty private history lost its view, item array or null cursor")
	}
}
