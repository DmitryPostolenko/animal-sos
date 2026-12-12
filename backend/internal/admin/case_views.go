package admin

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type staffQueueItem = postgres.QueueItem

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

func staffCaseDetail(ctx context.Context, query staffCaseQuery, tx pgx.Tx, actor staffPrincipal, item lockedStaffCase) (any, error) {
	if query.raw != "" {
		return nil, errInvalidInput
	}
	return readStaffCase(ctx, tx, item.ID, scopeDirectory(actor.Roles))
}

type staffCaseQuery struct {
	raw      string
	versions []string
}

type staffCaseReader func(context.Context, staffCaseQuery, pgx.Tx, staffPrincipal, lockedStaffCase) (any, error)

func (s *Service) readStaffHistory(ctx context.Context, query staffCaseQuery, tx pgx.Tx, actor staffPrincipal, item lockedStaffCase) (any, error) {
	id := item.ID
	_, limit, cursor, err := parseDirectoryQuery(query.raw, "events")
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
	entries, err := caseReader(tx, scopeDirectory(actor.Roles)).History(ctx, id, after, limit+1)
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

func (s *Service) inspectCase(
	ctx context.Context,
	credentials staffCredentials,
	query staffCaseQuery,
	id pgtype.UUID,
	read staffCaseReader,
	reason string,
) (any, error) {
	var result any
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(ctx, credentials, tx, false)
		if err != nil {
			return err
		}
		records, err := lockStaffCases(ctx, tx, actor, false, id)
		if err != nil {
			return err
		}
		result, err = read(ctx, query, tx, actor, records[id])
		if err != nil {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: records[id].RegionID, Action: "read_private", TargetType: "case", Reason: reason})
	})
	return result, err
}
