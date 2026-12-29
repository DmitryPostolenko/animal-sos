package staff

import (
	"context"
	"slices"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// CaseReader is short-lived. Construct it after resolving the current roles.
type CaseReader struct {
	tx         pgx.Tx
	global     bool
	regions    []pgtype.UUID
	thresholds contract.ResponseThresholds
}

func (s caseAccess) Reader(global bool, regions []value.ID) contract.StaffReader {
	return CaseReader{tx: s.tx, global: global, regions: dbtx.UUIDs(regions), thresholds: s.thresholds}
}

func (r CaseReader) Queue(ctx context.Context, f contract.StaffQueueFilter, after value.ID, limit int) ([]contract.StaffQueueItem, error) {
	rows, err := r.tx.Query(ctx, `
        SELECT id,region_id,animal_type,situation,status,urgency,version,assigned,stale,updated_at,review_pending
        FROM (
            SELECT c.*, EXISTS(SELECT 1 FROM public.case_assignments a WHERE a.case_id=c.id AND a.ended_at IS NULL) AS assigned,
                c.closed_at IS NULL AND c.updated_at <= statement_timestamp() - interval '1 millisecond' *
                    CASE WHEN c.urgency='urgent' THEN $10::bigint ELSE $11::bigint END AS stale,
                EXISTS(SELECT 1 FROM public.case_review_requests r WHERE r.case_id=c.id AND r.state='queued') AS review_pending
            FROM public.cases c WHERE ($1::boolean OR c.region_id=ANY($2::uuid[])) AND ($3::uuid IS NULL OR c.region_id=$3)
            AND ($4::text='' OR c.status=$4) AND ($5::uuid IS NULL OR c.id>$5)
        ) q WHERE (NOT $6::boolean OR NOT assigned) AND (NOT $7::boolean OR stale) AND (NOT $8::boolean OR urgency='urgent')
        ORDER BY id LIMIT $9`, r.global, r.regions, pgtype.UUID(f.RegionID), f.Status, pgtype.UUID(after), f.Unassigned, f.Stale, f.Urgent, limit,
		r.thresholds.Urgent.Milliseconds(), r.thresholds.Standard.Milliseconds())
	if err != nil {
		return nil, dbtx.Result(err)
	}
	return pgx.AppendRows([]contract.StaffQueueItem{}, rows, func(row pgx.CollectableRow) (contract.StaffQueueItem, error) {
		var item contract.StaffQueueItem
		err := row.Scan((*pgtype.UUID)(&item.ID), (*pgtype.UUID)(&item.RegionID), &item.AnimalType, &item.Situation, &item.Status, &item.Urgency, &item.Version, &item.Assigned, &item.Stale, &item.UpdatedAt, &item.ReviewPending)
		item.UpdatedAt = item.UpdatedAt.UTC()
		return item, err
	})
}

func (r CaseReader) Lock(ctx context.Context, write bool, ids ...value.ID) (map[value.ID]contract.StaffLockedCase, error) {
	// Opposite-direction merges and compare reads acquire case locks in the same order.
	ordered := slices.Clone(ids)
	slices.SortFunc(ordered, func(a, b value.ID) int { return slices.Compare(a.Bytes[:], b.Bytes[:]) })
	records := make(map[value.ID]contract.StaffLockedCase, len(ids))
	for _, id := range ordered {
		clause := " FOR SHARE OF c,r"
		if write {
			clause = " AND c.deletion_requested_at IS NULL AND c.private_data_erased_at IS NULL FOR UPDATE OF c FOR SHARE OF r"
		}
		var row contract.StaffLockedCase
		err := r.tx.QueryRow(ctx, `SELECT c.id,c.region_id,c.status,c.version FROM public.cases c
            JOIN public.service_regions r ON r.id=c.region_id
            WHERE c.id=$1 AND ($2::boolean OR c.region_id=ANY($3::uuid[]))`+clause, pgtype.UUID(id), r.global, r.regions).Scan((*pgtype.UUID)(&row.ID), (*pgtype.UUID)(&row.RegionID), &row.Status, &row.Version)
		if err != nil {
			return nil, dbtx.Result(err)
		}
		records[id] = row
	}
	return records, nil
}

// Apply disclosure rules in SQL before scanning any private fields. Only the
// two ordered, bounded collections need aggregation to keep one row per case.
func (r CaseReader) Detail(ctx context.Context, id value.ID) (contract.StaffCaseDetail, error) {
	var detail contract.StaffCaseDetail
	var publicLat, publicLon, lat, lon, accuracy *float64
	var source *string
	var assignment contract.StaffCaseAssignment
	var startedAt *time.Time
	err := r.tx.QueryRow(ctx, `SELECT
        c.id, c.region_id, CASE WHEN c.deletion_requested_at IS NULL THEN c.author_id END,
        c.animal_type, c.situation, c.observations, c.urgency, c.status, c.version, c.visibility,
        CASE c.moderation_state WHEN 'restricted' THEN 'under_review' WHEN 'hidden' THEN 'blocked' ELSE 'normal' END,
        c.dispatch_generation, CASE WHEN c.closed_at IS NOT NULL THEN 'closed' WHEN a.id IS NOT NULL THEN 'assigned'
            ELSE coalesce(o.response_state, 'not_evaluated') END,
        c.observed_at, c.updated_at, c.closed_at, c.outcome,
        CASE WHEN c.deletion_requested_at IS NULL THEN c.outcome_note END,
        c.cancel_reason, related.id, main.id,
        ST_Y(loc.public_point), ST_X(loc.public_point), l.public_area,
        ST_Y(loc.exact_point), ST_X(loc.exact_point),
        CASE WHEN c.deletion_requested_at IS NULL THEN l.source END,
        CASE WHEN c.deletion_requested_at IS NULL THEN l.accuracy_m END,
        CASE WHEN c.deletion_requested_at IS NULL THEN l.updated_at END,
        CASE WHEN c.deletion_requested_at IS NULL THEN l.private_landmark END,
        d.description, coalesce(d.reporter_is_nearby, false),
        a.id, a.responder_id, a.started_at, p.display_name,
        COALESCE((SELECT jsonb_agg(jsonb_build_object('id',m.id,'processing_state',m.processing_state,
            'moderation_state',m.moderation_state,'sensitivity',m.sensitivity) ORDER BY m.id)
            FROM public.case_media m WHERE m.case_id=c.id AND m.processing_state<>'deleted'),'[]'::jsonb),
        COALESCE((SELECT jsonb_agg(jsonb_build_object('id',rr.id,'type',rr.type,'reason',rr.reason,
            'note',rr.note,'created_at',rr.created_at) ORDER BY rr.created_at DESC,rr.id DESC)
            FROM (SELECT id,type,reason,note,created_at FROM public.case_review_requests
                WHERE case_id=c.id AND c.deletion_requested_at IS NULL AND state='queued'
                ORDER BY created_at DESC,id DESC LIMIT 50) rr),'[]'::jsonb)
        FROM public.cases c LEFT JOIN public.case_locations l ON l.case_id=c.id
        CROSS JOIN LATERAL (SELECT
            CASE WHEN c.visibility='listed' AND c.animal_type NOT IN ('bird','wild_mammal','reptile')
                THEN l.public_position::geometry END AS public_point,
            CASE WHEN c.deletion_requested_at IS NULL THEN l.exact_position::geometry END AS exact_point) loc
        LEFT JOIN public.case_private_details d ON d.case_id=c.id AND c.deletion_requested_at IS NULL
        LEFT JOIN public.case_assignments a ON a.case_id=c.id AND a.ended_at IS NULL
        LEFT JOIN public.case_response_observations o ON o.case_id=c.id AND o.dispatch_generation=c.dispatch_generation
        LEFT JOIN public.responder_profiles p ON p.user_id=a.responder_id
        LEFT JOIN public.cases related ON related.id=c.related_case_id AND ($2 OR related.region_id=ANY($3::uuid[]))
        LEFT JOIN public.cases main ON main.id=c.duplicate_of_case_id AND ($2 OR main.region_id=ANY($3::uuid[]))
        WHERE c.id=$1 AND ($2 OR c.region_id=ANY($3::uuid[]))`, pgtype.UUID(id), r.global, r.regions).Scan(
		(*pgtype.UUID)(&detail.ID), (*pgtype.UUID)(&detail.RegionID), (*pgtype.UUID)(&detail.ReporterID),
		&detail.AnimalType, &detail.Situation, &detail.Observations, &detail.Urgency, &detail.Status, &detail.Version, &detail.Visibility,
		&detail.ModerationState, &detail.DispatchGeneration, &detail.ResponseState,
		&detail.ObservedAt, &detail.UpdatedAt, &detail.ClosedAt, &detail.Outcome, &detail.OutcomeNote,
		&detail.CancelReason, (*pgtype.UUID)(&detail.RelatedCaseID), (*pgtype.UUID)(&detail.DuplicateOfCaseID),
		&publicLat, &publicLon, &detail.District, &lat, &lon, &source, &accuracy, &detail.LocationUpdatedAt, &detail.PrivateLandmark,
		&detail.Description, &detail.ReporterIsNearby,
		(*pgtype.UUID)(&assignment.ID), (*pgtype.UUID)(&assignment.ResponderID), &startedAt, &assignment.ResponderDisplayName,
		&detail.Media, &detail.ReviewRequests,
	)
	if err != nil {
		return contract.StaffCaseDetail{}, dbtx.Result(err)
	}
	detail.ObservedAt = detail.ObservedAt.UTC()
	detail.UpdatedAt = detail.UpdatedAt.UTC()
	if detail.ClosedAt != nil {
		*detail.ClosedAt = detail.ClosedAt.UTC()
	}
	if publicLat != nil && publicLon != nil {
		detail.ApproximatePoint = &contract.StaffPoint{Lat: *publicLat, Lon: *publicLon}
	}
	if lat != nil && lon != nil && source != nil && detail.LocationUpdatedAt != nil {
		detail.Location = &contract.StaffLocation{
			StaffPoint: contract.StaffPoint{Lat: *lat, Lon: *lon}, Source: *source, AccuracyM: accuracy,
		}
		*detail.LocationUpdatedAt = detail.LocationUpdatedAt.UTC()
	}
	if assignment.ID.Valid && startedAt != nil {
		assignment.StartedAt = startedAt.UTC()
		detail.Assignment = &assignment
	}
	for i := range detail.ReviewRequests {
		review := &detail.ReviewRequests[i]
		review.CreatedAt = review.CreatedAt.UTC()
	}
	return detail, nil
}

func (r CaseReader) History(ctx context.Context, id, after value.ID, limit int) ([]contract.StaffHistoryEntry, error) {
	rows, err := r.tx.Query(ctx, `SELECT e.id,
        CASE e.type WHEN 'case_moderated' THEN 'moderation_changed' ELSE e.type END,
        e.created_at, a.display_name, e.outcome,
        o.observations, o.observed_at, o.private_note
        FROM public.case_events e JOIN public.cases c ON c.id=e.case_id
        LEFT JOIN public.identity_accounts a ON a.id=e.actor_id AND a.status NOT IN ('deletion_pending','deleted')
            AND c.deletion_requested_at IS NULL
        LEFT JOIN public.case_observations o ON o.case_id=e.case_id AND o.event_id=e.id
            AND c.deletion_requested_at IS NULL AND NOT EXISTS (
                SELECT 1 FROM public.identity_accounts w WHERE w.id=o.author_id AND w.status IN ('deletion_pending','deleted'))
        WHERE e.case_id=$1 AND ($4::boolean OR c.region_id=ANY($5::uuid[])) AND ($2::uuid IS NULL OR e.sequence>(SELECT sequence FROM public.case_events WHERE id=$2 AND case_id=$1))
        AND e.type IN ('created','assigned','departed','arrived','animal_located','animal_secured','location_updated','case_updated','observations_added','specialist_requested',
        'handover_recorded','assignment_released','completed','cancelled','reopened','moderation_changed','case_moderated','cancel_requested','reopen_requested','no_candidates','no_response','stalled')
        ORDER BY e.sequence LIMIT $3`, pgtype.UUID(id), pgtype.UUID(after), limit, r.global, r.regions)
	if err != nil {
		return nil, dbtx.Result(err)
	}
	return pgx.AppendRows([]contract.StaffHistoryEntry{}, rows, func(row pgx.CollectableRow) (contract.StaffHistoryEntry, error) {
		var item contract.StaffHistoryEntry
		var observation contract.StaffEventObservation
		var observedAt *time.Time
		if err := row.Scan((*pgtype.UUID)(&item.ID), &item.Type, &item.CreatedAt, &item.ActorLabel, &item.Outcome,
			&observation.Observations, &observedAt, &observation.PrivateNote); err != nil {
			return contract.StaffHistoryEntry{}, err
		}
		item.CreatedAt = item.CreatedAt.UTC()
		if observedAt != nil {
			observation.ObservedAt = observedAt.UTC()
			item.Observation = &observation
		}
		return item, nil
	})
}

// Staff discovery is not an award check; keep the scoped join in one statement.
const staffAssignmentShortlistSQL = `
		SELECT m.responder_id, p.display_name
		FROM public.responder_case_matches m
		JOIN public.responder_profiles p ON p.user_id = m.responder_id
		JOIN public.cases c ON c.id = m.case_id
		WHERE m.case_id = $1 AND ($4::boolean OR c.region_id=ANY($5::uuid[])) AND m.available AND ($2::uuid IS NULL OR m.responder_id > $2)
		  AND c.deletion_requested_at IS NULL AND c.private_data_erased_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM public.case_assignments a
		                  WHERE a.case_id = m.case_id AND a.responder_id = m.responder_id AND a.ended_at IS NULL)
		ORDER BY m.responder_id LIMIT $3`

func (r CaseReader) Candidates(ctx context.Context, id, after value.ID, limit int) ([]contract.StaffCandidate, error) {
	// Use the same view as MayClaimCase. The assignment command rechecks the
	// selected responder under lock even when the case version has not changed.
	rows, err := r.tx.Query(ctx, staffAssignmentShortlistSQL, pgtype.UUID(id), pgtype.UUID(after), limit, r.global, r.regions)
	if err != nil {
		return nil, dbtx.Result(err)
	}
	return pgx.AppendRows([]contract.StaffCandidate{}, rows, func(row pgx.CollectableRow) (contract.StaffCandidate, error) {
		var item contract.StaffCandidate
		err := row.Scan((*pgtype.UUID)(&item.ResponderID), &item.DisplayName)
		return item, err
	})
}
