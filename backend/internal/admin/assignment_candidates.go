package admin

import (
	"encoding/json"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

func (s *Service) readAssignmentCandidates(c *gin.Context, tx pgx.Tx, actor staffPrincipal, item lockedStaffCase) (any, error) {
	version, err := cases.ExpectedCaseVersion(c.Request.Header.Values("If-Match"))
	if err != nil {
		return nil, err
	}
	if version != item.Version {
		return nil, staffCaseVersionConflict
	}
	if item.Version == maxStaffCaseVersion || (item.Status != "open" && item.Status != "accepted" && item.Status != "in_progress") {
		return nil, staffTransitionDenied
	}
	_, limit, cursor, err := parseDirectoryQuery(c.Request.URL.RawQuery, "assignment_candidates")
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

	items, err := caseReader(tx, scopeDirectory(actor.Roles)).Candidates(c.Request.Context(), item.ID, after, limit+1)
	if err != nil {
		return nil, err
	}
	page := directoryPage[postgres.Candidate]{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		next := s.encodeDirectoryCursor(items[limit-1].ResponderID, binding)
		page.NextCursor = &next
	}
	return page, nil
}
