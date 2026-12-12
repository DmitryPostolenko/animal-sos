package admin

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) registerCases(routes *gin.RouterGroup) {
	routes.GET("/cases", s.listCases)
	routes.GET("/cases/:id", s.caseRead("Staff case detail read", staffCaseDetail))
	routes.GET("/cases/:id/events", s.caseRead("Staff case history read", s.readStaffHistory))
	routes.GET("/cases/:id/assignment-candidates", s.caseRead("Staff assignment candidates read", s.readAssignmentCandidates))
	routes.POST("/cases/:id/messages/access", s.readStaffCaseMessages)
	for _, action := range []string{"assign", "release", "progress", "complete", "cancel", "reopen", "compare", "merge"} {
		routes.POST("/cases/:id/"+action, s.staffCaseAction(action))
	}
}

func (s *Service) listCases(c *gin.Context) {
	listDirectory(s, c, "case", readStaffCaseQueue, func(item postgres.QueueItem) pgtype.UUID { return item.ID })
}

func caseReader(tx pgx.Tx, scope directoryScope) postgres.CaseReader {
	return postgres.NewCaseReader(tx, scope.global, scope.regions)
}

func readStaffCaseQueue(ctx context.Context, tx pgx.Tx, scope directoryScope, f directoryFilters, after pgtype.UUID, limit int) ([]postgres.QueueItem, error) {
	return caseReader(tx, scope).Queue(ctx, postgres.QueueFilter{
		RegionID: f.RegionID, Status: f.Status, Unassigned: f.Unassigned, Stale: f.Stale, Urgent: f.Urgent,
	}, after, limit)
}

type lockedStaffCase = postgres.LockedCase

func lockStaffCases(ctx context.Context, tx pgx.Tx, actor staffPrincipal, write bool, ids ...pgtype.UUID) (map[pgtype.UUID]lockedStaffCase, error) {
	records, err := caseReader(tx, scopeDirectory(actor.Roles)).Lock(ctx, write, ids...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, denyDirectory(ctx, tx, actor, "case", "Case unavailable in current staff scope", errStaffNotFound)
	}
	return records, err
}

func readStaffCase(ctx context.Context, tx pgx.Tx, id pgtype.UUID, scope directoryScope) (json.RawMessage, error) {
	return caseReader(tx, scope).Detail(ctx, id)
}

func staffCaseDetail(c *gin.Context, tx pgx.Tx, actor staffPrincipal, item lockedStaffCase) (any, error) {
	if c.Request.URL.RawQuery != "" {
		return nil, errInvalidInput
	}
	return readStaffCase(c.Request.Context(), tx, item.ID, scopeDirectory(actor.Roles))
}

type staffCaseReader func(*gin.Context, pgx.Tx, staffPrincipal, lockedStaffCase) (any, error)

func (s *Service) caseRead(reason string, read staffCaseReader) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := readUUID(c.Param("id"))
		if !id.Valid {
			writeStaffError(c, errInvalidInput)
			return
		}
		var result any
		ctx := c.Request.Context()
		err := s.tx(ctx, func(tx pgx.Tx) error {
			actor, err := s.fullStaff(c, tx, false)
			if err != nil {
				return err
			}
			records, err := lockStaffCases(ctx, tx, actor, false, id)
			if err != nil {
				return err
			}
			result, err = read(c, tx, actor, records[id])
			if err != nil {
				return err
			}
			return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: records[id].RegionID, Action: "read_private", TargetType: "case", Reason: reason})
		})
		if err != nil {
			writeStaffCaseError(c, err)
			return
		}
		c.JSON(200, result)
	}
}

func (s *Service) readStaffHistory(c *gin.Context, tx pgx.Tx, actor staffPrincipal, item lockedStaffCase) (any, error) {
	id := item.ID
	_, limit, cursor, err := parseDirectoryQuery(c.Request.URL.RawQuery, "events")
	if err != nil {
		return nil, err
	}
	binding, err := json.Marshal([]any{"staff_case_events", id, actor.AccountID, actor.Roles})
	if err != nil {
		return nil, err
	}
	after, err := s.decodeDirectoryCursor(cursor, binding)
	if err != nil {
		return nil, err
	}
	entries, err := caseReader(tx, scopeDirectory(actor.Roles)).History(c.Request.Context(), id, after, limit+1)
	if err != nil {
		return nil, err
	}
	page := directoryPage[json.RawMessage]{Items: make([]json.RawMessage, 0, min(limit, len(entries)))}
	if len(entries) > limit {
		next := s.encodeDirectoryCursor(entries[limit-1].ID, binding)
		page.NextCursor = &next
		entries = entries[:limit]
	}
	for _, entry := range entries {
		page.Items = append(page.Items, entry.Event)
	}
	return struct {
		View string `json:"view"`
		directoryPage[json.RawMessage]
	}{"private", page}, nil
}
