package application

import (
	"context"
	"encoding/json"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
)

func (s Casework) ReadAssignmentCandidates(ctx context.Context, query CaseQuery, tx CaseworkStore, actor Principal, item lockedStaffCase) (DirectoryPage[cases.StaffCandidate], error) {
	version, err := cases.ExpectedCaseVersion(query.Versions)
	if err != nil {
		return DirectoryPage[cases.StaffCandidate]{}, err
	}
	if version != item.Version {
		return DirectoryPage[cases.StaffCandidate]{}, staffCaseVersionConflict
	}
	if item.Version == MaxStaffCaseVersion || (item.Status != "open" && item.Status != "accepted" && item.Status != "in_progress") {
		return DirectoryPage[cases.StaffCandidate]{}, staffTransitionDenied
	}
	_, limit, cursor, err := ParseDirectoryQuery(query.Raw, "assignment_candidates")
	if err != nil {
		return DirectoryPage[cases.StaffCandidate]{}, err
	}
	binding, err := json.Marshal([]any{"assignment_candidates", item.ID, item.Version, actor.AccountID, cursorRoles(actor.Roles)})
	if err != nil {
		return DirectoryPage[cases.StaffCandidate]{}, err
	}
	after, err := s.decodeDirectoryCursor(cursor, binding)
	if err != nil {
		return DirectoryPage[cases.StaffCandidate]{}, err
	}

	items, err := caseReader(tx, scopeDirectory(actor.Roles)).Candidates(ctx, item.ID, after, limit+1)
	if err != nil {
		return DirectoryPage[cases.StaffCandidate]{}, err
	}
	page := DirectoryPage[cases.StaffCandidate]{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		next := s.encodeDirectoryCursor(items[limit-1].ResponderID, binding)
		page.NextCursor = &next
	}
	return page, nil
}
