package application

import (
	"context"
	"encoding/json"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
)

func (s Casework) ReadAssignmentCandidates(ctx context.Context, query CaseQuery, tx CaseworkStore, actor Principal, item lockedStaffCase) (any, error) {
	version, err := cases.ExpectedCaseVersion(query.Versions)
	if err != nil {
		return nil, err
	}
	if version != item.Version {
		return nil, staffCaseVersionConflict
	}
	if item.Version == MaxStaffCaseVersion || (item.Status != "open" && item.Status != "accepted" && item.Status != "in_progress") {
		return nil, staffTransitionDenied
	}
	_, limit, cursor, err := ParseDirectoryQuery(query.Raw, "assignment_candidates")
	if err != nil {
		return nil, err
	}
	binding, err := json.Marshal([]any{"assignment_candidates", item.ID, item.Version, actor.AccountID, actor.Roles})
	if err != nil {
		return nil, err
	}
	after, err := s.decodeDirectoryCursor(cursor, binding)
	if err != nil {
		return nil, err
	}

	items, err := caseReader(tx, scopeDirectory(actor.Roles)).Candidates(ctx, item.ID, after, limit+1)
	if err != nil {
		return nil, err
	}
	page := directoryPage[cases.StaffCandidate]{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		next := s.encodeDirectoryCursor(items[limit-1].ResponderID, binding)
		page.NextCursor = &next
	}
	return page, nil
}
