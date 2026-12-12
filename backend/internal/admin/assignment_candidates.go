package admin

import (
	"encoding/json"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type assignmentCandidate struct {
	ResponderID pgtype.UUID `json:"responder_id"`
	DisplayName *string     `json:"display_name"`
}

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

	// Use the same view as MayClaimCase. The assignment command rechecks the
	// selected responder under lock even when the case version has not changed.
	rows, err := tx.Query(c.Request.Context(), `
		SELECT m.responder_id, p.display_name
		FROM public.responder_case_matches m
		JOIN public.responder_profiles p ON p.user_id = m.responder_id
		JOIN public.cases c ON c.id = m.case_id
		WHERE m.case_id = $1 AND m.available AND ($2::uuid IS NULL OR m.responder_id > $2)
		  AND c.deletion_requested_at IS NULL AND c.private_data_erased_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM public.case_assignments a
		                  WHERE a.case_id = m.case_id AND a.responder_id = m.responder_id AND a.ended_at IS NULL)
		ORDER BY m.responder_id LIMIT $3`, item.ID, after, limit+1)
	if err != nil {
		return nil, err
	}
	items, err := pgx.AppendRows([]assignmentCandidate{}, rows, pgx.RowToStructByPos[assignmentCandidate])
	if err != nil {
		return nil, err
	}
	page := directoryPage[assignmentCandidate]{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		next := s.encodeDirectoryCursor(items[limit-1].ResponderID, binding)
		page.NextCursor = &next
	}
	return page, nil
}
