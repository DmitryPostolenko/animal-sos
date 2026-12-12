package command

import (
	"context"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/domain"
)

type milestones struct {
	recorded bool
	reads    int
	changes  []domain.Milestone
}

func (m *milestones) Recorded(context.Context, string) (bool, error) {
	m.reads++
	return m.recorded, nil
}

func (m *milestones) Append(_ context.Context, change domain.Milestone) error {
	m.changes = append(m.changes, change)
	return nil
}

func TestProgressOrdering(t *testing.T) {
	state := domain.Case{Status: "accepted", Version: 3}
	store := &milestones{recorded: true}
	if err := RecordProgress(t.Context(), store, state, 2, "arrived"); err != nil || store.reads != 1 || len(store.changes) != 0 {
		t.Fatal("mobile replay attempted a new revision")
	}
	if err := state.CheckStaffAction("progress", true, 2, domain.Case{}, 0); err != domain.ErrVersion {
		t.Fatal("stale staff version accepted")
	}
	store.recorded = false
	if err := RecordProgress(t.Context(), store, state, 2, "arrived"); err != domain.ErrVersion || len(store.changes) != 0 {
		t.Fatal("new stale progress accepted")
	}
	for _, want := range []domain.Milestone{
		{Event: "arrived", Status: "in_progress", Visibility: "public"},
		{Event: "handover_recorded", Status: "accepted", Visibility: "participant"},
	} {
		store = &milestones{}
		if err := RecordProgress(t.Context(), store, state, 3, want.Event); err != nil || store.reads != 1 || len(store.changes) != 1 || store.changes[0] != want {
			t.Errorf("wrong milestone for %s", want.Event)
		}
	}
}
