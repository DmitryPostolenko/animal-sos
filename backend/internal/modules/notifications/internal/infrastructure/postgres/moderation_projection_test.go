package postgres

import (
	"crypto/sha256"
	"fmt"
	"testing"

	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/moderationprojection"
)

func TestModerationProjectionUsesExactOriginalSQL(t *testing.T) {
	const original = "22dea1f28effba287d1c5f8ae1cb958dc08798958ebc7a3086ea95d07ed41b9e"
	statement, err := moderationStatement(moderation.ProjectionDeliveredMarker())
	if err != nil || fmt.Sprintf("%x", sha256.Sum256([]byte(statement))) != original {
		t.Fatalf("assembled moderation projection differs from the original SQL: %v", err)
	}
	for _, invalid := range []moderationprojection.DeliveredUpdate{{}, moderationprojection.NewDeliveredUpdate("SELECT 1")} {
		if got, err := moderationStatement(invalid); err == nil || got != "" {
			t.Fatal("missing or wrong contribution assembled SQL")
		}
		q := NewProjectionQueue(nil, invalid)
		if count, err := q.Moderation(t.Context(), 16); err == nil || count != 0 {
			t.Fatal("missing or wrong contribution did not fail before executing")
		}
	}
}
