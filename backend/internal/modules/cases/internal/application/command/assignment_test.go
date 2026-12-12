package command

import (
	"context"
	"errors"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/domain"
)

type assignments struct {
	candidate domain.ID
	active    *domain.Assignment
	writes    []Award
	writeErr  error
}

func (s *assignments) Eligible(_ context.Context, who domain.ID) (bool, error) {
	return who == s.candidate, nil
}

func (s *assignments) Active(context.Context) (*domain.Assignment, error) {
	return s.active, nil
}

func (s *assignments) Award(_ context.Context, award Award) (domain.ID, error) {
	s.writes = append(s.writes, award)
	return domain.ID{9}, s.writeErr
}

func TestClaim(t *testing.T) {
	candidate := domain.ID{1}
	other := domain.ID{2}
	active := &domain.Assignment{ID: domain.ID{3}, Responder: other}
	open := domain.Case{Status: "open", Version: 2}
	taken := domain.Case{Status: "accepted", Version: 2}
	for _, test := range []struct {
		name      string
		state     domain.Case
		listed    bool
		responder domain.ID
		version   int64
		enabled   bool
		active    *domain.Assignment
		want      error
	}{
		{"responder claim", open, true, candidate, 2, true, nil, nil},
		{"hidden before eligibility", taken, false, other, 1, true, active, domain.ErrHidden},
		{"closed", domain.Case{Status: "cancelled"}, true, other, 1, true, nil, domain.ErrHidden},
		{"eligibility before conflict", taken, true, other, 1, true, active, domain.ErrIneligible},
		{"loss before version", taken, true, candidate, 1, true, active, domain.ErrAssigned},
		{"stale before read only", open, true, candidate, 1, false, nil, domain.ErrVersion},
		{"missing active grant", taken, true, candidate, 2, true, nil, domain.ErrTransition},
		{"read only", open, true, candidate, 2, false, nil, domain.ErrReadOnly},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &assignments{candidate: candidate, active: test.active}
			cmd := Claim{Case: test.state, Listed: test.listed, Responder: test.responder,
				ExpectedVersion: test.version, ReportsEnabled: test.enabled}
			id, err := cmd.Execute(t.Context(), store)
			if err != test.want {
				t.Fatalf("got %v, want %v", err, test.want)
			}
			if test.want != nil {
				if len(store.writes) != 0 || id != (domain.ID{}) {
					t.Fatal("rejected claim wrote or returned a grant")
				}
				return
			}
			if id != (domain.ID{9}) || len(store.writes) != 1 || store.writes[0] != (Award{Actor: candidate, Responder: candidate}) {
				t.Fatal("claim did not award exactly once to the authenticated responder")
			}
		})
	}
}

func TestReplacement(t *testing.T) {
	old := &domain.Assignment{ID: domain.ID{1}, Responder: domain.ID{2}}
	cmd := Appoint{Case: domain.Case{Status: "accepted", Version: 2}, ExpectedVersion: 2,
		Actor: domain.ID{3}, Responder: domain.ID{4}, Replace: true}
	store := &assignments{candidate: cmd.Actor, active: old}
	if err := cmd.Execute(t.Context(), store); err != domain.ErrIneligible || len(store.writes) != 0 {
		t.Fatal("operator eligibility must never qualify a candidate")
	}
	store.candidate = cmd.Responder
	store.writeErr = errors.New("notice failed")
	if err := cmd.Execute(t.Context(), store); err != store.writeErr {
		t.Fatal("failure did not reach the transaction owner")
	}
	want := Award{Actor: cmd.Actor, Responder: cmd.Responder, Previous: old}
	if len(store.writes) != 1 || store.writes[0] != want {
		t.Fatal("replacement lost the previous grant, actor or candidate")
	}
}
