package admin

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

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

type staffCaseItem struct {
	ID            pgtype.UUID `json:"id"`
	RegionID      pgtype.UUID `json:"region_id"`
	AnimalType    string      `json:"animal_type"`
	Situation     string      `json:"situation"`
	Status        string      `json:"status"`
	Urgency       string      `json:"urgency"`
	Version       int64       `json:"version"`
	Assigned      bool        `json:"assigned"`
	Stale         bool        `json:"stale"`
	UpdatedAt     time.Time   `json:"updated_at"`
	ReviewPending bool        `json:"review_pending"`
}

func (s *Service) listCases(c *gin.Context) {
	listDirectory(s, c, "case", readStaffCaseQueue, func(item staffCaseItem) pgtype.UUID { return item.ID })
}

func readStaffCaseQueue(ctx context.Context, tx pgx.Tx, scope directoryScope, f directoryFilters, after pgtype.UUID, limit int) ([]staffCaseItem, error) {
	rows, err := tx.Query(ctx, `
        SELECT id,region_id,animal_type,situation,status,urgency,version,assigned,stale,updated_at,review_pending
        FROM (
            SELECT c.*, EXISTS(SELECT 1 FROM public.case_assignments a WHERE a.case_id=c.id AND a.ended_at IS NULL) AS assigned,
                c.closed_at IS NULL AND c.updated_at <= statement_timestamp() -
                    CASE WHEN c.urgency='urgent' THEN interval '15 minutes' ELSE interval '60 minutes' END AS stale,
                EXISTS(SELECT 1 FROM public.case_review_requests r WHERE r.case_id=c.id AND r.state='queued') AS review_pending
            FROM public.cases c WHERE ($1::boolean OR c.region_id=ANY($2::uuid[])) AND ($3::uuid IS NULL OR c.region_id=$3)
            AND ($4::text='' OR c.status=$4) AND ($5::uuid IS NULL OR c.id>$5)
        ) q WHERE (NOT $6::boolean OR NOT assigned) AND (NOT $7::boolean OR stale) AND (NOT $8::boolean OR urgency='urgent')
        ORDER BY id LIMIT $9`, scope.global, scope.regions, f.RegionID, f.Status, after, f.Unassigned, f.Stale, f.Urgent, limit)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]staffCaseItem{}, rows, func(row pgx.CollectableRow) (staffCaseItem, error) {
		item, err := pgx.RowToStructByPos[staffCaseItem](row)
		item.UpdatedAt = item.UpdatedAt.UTC()
		return item, err
	})
}

type lockedStaffCase struct {
	ID, RegionID pgtype.UUID
	Status       string
	Version      int64
}

func lockStaffCases(ctx context.Context, tx pgx.Tx, actor staffPrincipal, write bool, ids ...pgtype.UUID) (map[pgtype.UUID]lockedStaffCase, error) {
	scope := scopeDirectory(actor.Roles)
	// Opposite-direction merges and compare reads acquire case locks in the same order.
	ordered := slices.Clone(ids)
	slices.SortFunc(ordered, func(a, b pgtype.UUID) int { return slices.Compare(a.Bytes[:], b.Bytes[:]) })
	records := make(map[pgtype.UUID]lockedStaffCase, len(ids))
	for _, id := range ordered {
		clause := " FOR SHARE OF c,r"
		if write {
			clause = " AND c.deletion_requested_at IS NULL AND c.private_data_erased_at IS NULL FOR UPDATE OF c FOR SHARE OF r"
		}
		var row lockedStaffCase
		err := tx.QueryRow(ctx, `SELECT c.id,c.region_id,c.status,c.version FROM public.cases c
            JOIN public.service_regions r ON r.id=c.region_id
            WHERE c.id=$1 AND ($2::boolean OR c.region_id=ANY($3::uuid[]))`+clause, id, scope.global, scope.regions).Scan(&row.ID, &row.RegionID, &row.Status, &row.Version)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, denyDirectory(ctx, tx, actor, "case", "Case unavailable in current staff scope", errStaffNotFound)
		}
		if err != nil {
			return nil, err
		}
		records[id] = row
	}
	return records, nil
}

// Explicit allowlist. Protected contact and media content have separate grants.
func readStaffCase(ctx context.Context, tx pgx.Tx, id pgtype.UUID, scope directoryScope) (json.RawMessage, error) {
	var detail json.RawMessage
	err := tx.QueryRow(ctx, `SELECT jsonb_build_object(
        'id',c.id,'region_id',c.region_id,'reporter_id',CASE WHEN c.deletion_requested_at IS NULL THEN c.author_id END,'animal_type',c.animal_type,'situation',c.situation,
        'observations',c.observations,'urgency',c.urgency,'status',c.status,'version',c.version,'visibility',c.visibility,
        'moderation_state',CASE c.moderation_state WHEN 'restricted' THEN 'under_review' WHEN 'hidden' THEN 'blocked' ELSE 'normal' END,'dispatch_generation',c.dispatch_generation,'response_state',CASE WHEN c.closed_at IS NOT NULL THEN 'closed' WHEN a.id IS NOT NULL THEN 'assigned' ELSE coalesce(o.response_state, 'not_evaluated') END,
        'observed_at',to_char(c.observed_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),'updated_at',to_char(c.updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),'closed_at',to_char(c.closed_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),'outcome',c.outcome,'outcome_note',CASE WHEN c.deletion_requested_at IS NULL THEN c.outcome_note END,
        'cancel_reason',c.cancel_reason,'related_case_id',related.id,'duplicate_of_case_id',main.id,
        'approximate_point',CASE WHEN l.public_position IS NOT NULL AND c.visibility='listed' AND c.animal_type NOT IN ('bird','wild_mammal','reptile')
            THEN jsonb_build_object('lat',ST_Y(l.public_position::geometry),'lon',ST_X(l.public_position::geometry)) END,
        'district',l.public_area,'location',CASE WHEN l.case_id IS NOT NULL AND c.deletion_requested_at IS NULL
            THEN jsonb_build_object('lat',ST_Y(l.exact_position::geometry),'lon',ST_X(l.exact_position::geometry),'source',l.source,'accuracy_m',l.accuracy_m) END,
        'location_updated_at',CASE WHEN c.deletion_requested_at IS NULL THEN to_char(l.updated_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"') END,
        'private_landmark',CASE WHEN c.deletion_requested_at IS NULL THEN l.private_landmark END,
        'description',CASE WHEN c.deletion_requested_at IS NULL THEN d.description END,
        'reporter_is_nearby',coalesce(c.deletion_requested_at IS NULL AND d.reporter_is_nearby,false),
        'assignment',CASE WHEN a.id IS NOT NULL THEN jsonb_build_object('id',a.id,'responder_id',a.responder_id,'started_at',to_char(a.started_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
            'responder_display_name',p.display_name,'organization_id',NULL) END,
        'media',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',m.id,'processing_state',m.processing_state,
            'moderation_state',m.moderation_state,'sensitivity',m.sensitivity) ORDER BY m.id)
            FROM public.case_media m WHERE m.case_id=c.id AND m.processing_state<>'deleted'),'[]'::jsonb),
        'review_requests',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',rr.id,'type',rr.type,'reason',rr.reason,'note',rr.note,'created_at',to_char(rr.created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'))
            ORDER BY rr.created_at DESC,rr.id DESC) FROM (SELECT id,type,reason,note,created_at FROM public.case_review_requests WHERE case_id=c.id AND c.deletion_requested_at IS NULL AND state='queued' ORDER BY created_at DESC,id DESC LIMIT 50) rr),'[]'::jsonb))
        FROM public.cases c LEFT JOIN public.case_locations l ON l.case_id=c.id LEFT JOIN public.case_private_details d ON d.case_id=c.id
        LEFT JOIN public.case_assignments a ON a.case_id=c.id AND a.ended_at IS NULL
        LEFT JOIN public.case_response_observations o ON o.case_id=c.id AND o.dispatch_generation=c.dispatch_generation
        LEFT JOIN public.responder_profiles p ON p.user_id=a.responder_id
        LEFT JOIN public.cases related ON related.id=c.related_case_id AND ($2 OR related.region_id=ANY($3::uuid[]))
        LEFT JOIN public.cases main ON main.id=c.duplicate_of_case_id AND ($2 OR main.region_id=ANY($3::uuid[]))
        WHERE c.id=$1 AND ($2 OR c.region_id=ANY($3::uuid[]))`, id, scope.global, scope.regions).Scan(&detail)
	return detail, err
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
	rows, err := tx.Query(c.Request.Context(), `SELECT e.id,jsonb_build_object('id',e.id,'type',e.type,'created_at',to_char(e.created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
        'actor_label',a.display_name,'outcome',e.outcome,
        'observation',CASE WHEN o.id IS NOT NULL AND c.deletion_requested_at IS NULL AND NOT EXISTS (SELECT 1 FROM public.identity_accounts w WHERE w.id=o.author_id AND w.status IN ('deletion_pending','deleted')) THEN jsonb_build_object('observations',o.observations,'observed_at',to_char(o.observed_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),'private_note',o.private_note) END)
        FROM public.case_events e JOIN public.cases c ON c.id=e.case_id LEFT JOIN public.identity_accounts a ON a.id=e.actor_id AND a.status NOT IN ('deletion_pending','deleted') AND c.deletion_requested_at IS NULL LEFT JOIN public.case_observations o ON o.case_id=e.case_id AND o.event_id=e.id
        WHERE e.case_id=$1 AND ($2::uuid IS NULL OR e.sequence>(SELECT sequence FROM public.case_events WHERE id=$2 AND case_id=$1))
        AND e.type IN ('created','assigned','departed','arrived','animal_located','animal_secured','location_updated','case_updated','observations_added','specialist_requested',
        'handover_recorded','assignment_released','completed','cancelled','reopened','moderation_changed','cancel_requested','reopen_requested','no_candidates','no_response','stalled')
        ORDER BY e.sequence LIMIT $3`, id, after, limit+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var last pgtype.UUID
	page := directoryPage[json.RawMessage]{Items: []json.RawMessage{}}
	for rows.Next() {
		if len(page.Items) == limit {
			next := s.encodeDirectoryCursor(last, binding)
			page.NextCursor = &next
			break
		}
		var event json.RawMessage
		if err := rows.Scan(&last, &event); err != nil {
			return nil, err
		}
		page.Items = append(page.Items, event)
	}
	return struct {
		View string `json:"view"`
		directoryPage[json.RawMessage]
	}{"private", page}, rows.Err()
}
