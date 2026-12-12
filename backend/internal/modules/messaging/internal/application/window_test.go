package application

import (
	"testing"
)

func TestReadWindowKeepsCursorAndExcludesLookahead(t *testing.T) {
	if w := ReadWindow(0, 20, true, true); !w.KeepCursor || w.More {
		t.Error("empty poll lost cursor")
	}
	if w := ReadWindow(21, 20, true, true); w.Count != 20 || w.Latest != 19 || !w.More {
		t.Error("poll included lookahead")
	}
	if w := ReadWindow(20, 20, false, false); w.More || w.Latest != 0 {
		t.Error("incorrect latest message for history")
	}
}
