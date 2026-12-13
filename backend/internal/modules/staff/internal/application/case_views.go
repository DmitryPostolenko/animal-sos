package application

import (
	"context"
	"encoding/json"
	"errors"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type StaffQueueItem = cases.StaffQueueItem

func caseReader(tx CaseScopeStore, scope directoryScope) cases.StaffReader {
	return tx.Cases().Reader(scope.global, scope.regions)
}

func readStaffCaseQueue(ctx context.Context, tx CaseworkStore, scope directoryScope, f directoryFilters, after value.ID, limit int) ([]cases.StaffQueueItem, error) {
	return caseReader(tx, scope).Queue(ctx, cases.StaffQueueFilter{
		RegionID: f.RegionID, Status: f.Status, Unassigned: f.Unassigned, Stale: f.Stale, Urgent: f.Urgent,
	}, after, limit)
}

type lockedStaffCase = cases.StaffLockedCase

func lockStaffCases(ctx context.Context, tx CaseScopeStore, actor Principal, write bool, ids ...value.ID) (map[value.ID]lockedStaffCase, error) {
	records, err := caseReader(tx, scopeDirectory(actor.Roles)).Lock(ctx, write, ids...)
	if errors.Is(err, value.ErrMissing) {
		return nil, denyDirectory(ctx, tx, actor, "case", "Case unavailable in current staff scope", ErrStaffNotFound)
	}
	return records, err
}

func readStaffCase(ctx context.Context, tx CaseScopeStore, id value.ID, scope directoryScope) (cases.StaffCaseDetail, error) {
	return caseReader(tx, scope).Detail(ctx, id)
}

func StaffCaseDetail(ctx context.Context, query CaseQuery, tx CaseworkStore, actor Principal, item lockedStaffCase) (cases.StaffCaseDetail, error) {
	if query.Raw != "" {
		return cases.StaffCaseDetail{}, ErrInvalidInput
	}
	return readStaffCase(ctx, tx, item.ID, scopeDirectory(actor.Roles))
}

type CaseQuery struct {
	Raw      string
	Versions []string
}

type CaseReader[T any] func(context.Context, CaseQuery, CaseworkStore, Principal, lockedStaffCase) (T, error)

type StaffHistoryPage struct {
	View string `json:"view"`
	directoryPage[cases.StaffHistoryEntry]
}

func (s Casework) ReadStaffHistory(ctx context.Context, query CaseQuery, tx CaseworkStore, actor Principal, item lockedStaffCase) (StaffHistoryPage, error) {
	id := item.ID
	_, limit, cursor, err := ParseDirectoryQuery(query.Raw, "events")
	if err != nil {
		return StaffHistoryPage{}, err
	}
	binding, err := json.Marshal([]any{"staff_case_events", id, actor.AccountID, actor.Roles})
	if err != nil {
		return StaffHistoryPage{}, err
	}
	after, err := s.decodeDirectoryCursor(cursor, binding)
	if err != nil {
		return StaffHistoryPage{}, err
	}
	entries, err := caseReader(tx, scopeDirectory(actor.Roles)).History(ctx, id, after, limit+1)
	if err != nil {
		return StaffHistoryPage{}, err
	}
	page := StaffHistoryPage{View: "private"}
	if len(entries) > limit {
		next := s.encodeDirectoryCursor(entries[limit-1].ID, binding)
		page.NextCursor = &next
		entries = entries[:limit]
	}
	page.Items = entries
	if page.Items == nil {
		page.Items = []cases.StaffHistoryEntry{}
	}
	return page, nil
}

func InspectCase[T any](
	ctx context.Context,
	s Casework,
	credentials Credentials,
	query CaseQuery,
	id value.ID,
	read CaseReader[T],
	reason string,
) (T, error) {
	var result T
	err := s.Work(ctx, func(ctx context.Context, tx CaseworkStore) error {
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

func (s Casework) ListCases(ctx context.Context, c Credentials, query string) (directoryPage[StaffQueueItem], error) {
	filters, limit, cursor, err := ParseDirectoryQuery(query, "case")
	if err != nil {
		return directoryPage[StaffQueueItem]{}, err
	}
	return loadDirectory(ctx, s.Access, s.Work, c, filters, "case", cursor, readStaffCaseQueue, limit, func(v StaffQueueItem) value.ID { return v.ID })
}
