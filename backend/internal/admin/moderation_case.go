package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) registerModeration(routes *gin.RouterGroup) {
	routes.POST("/cases/:id/moderation", s.moderateCase)
	routes.POST("/messages/:id/moderation", s.moderateMessage)
	routes.GET("/media", s.listMediaForReview)
	routes.POST("/media/:id/decision", s.decideMedia)
	routes.GET("/users/:id", s.readModerationUser)
	routes.GET("/users/:id/blocks", s.readModerationBlocks)
	routes.POST("/users/:id/contact", s.readModerationContact)
	routes.POST("/users/:id/status", s.changeModerationUserStatus)
	routes.POST("/users/:id/warn", s.warnModerationUser)
}

func (s *Service) moderateCase(c *gin.Context) {
	id := readUUID(c.Param("id"))
	var command struct {
		Action  string `json:"action"`
		Reason  string `json:"reason"`
		Version int64  `json:"version"`
	}
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 8192, []string{"action", "reason"}, nil, nil, &command) ||
		!slices.Contains([]string{"hide", "restrict", "restore"}, command.Action) {
		writeStaffError(c, errInvalidInput)
		return
	}
	reason, valid := cleanDirectoryText(command.Reason, 500)
	if !valid || command.Version != 0 {
		writeStaffError(c, errInvalidInput)
		return
	}
	command.Reason = reason
	version, err := cases.ExpectedCaseVersion(c.Request.Header.Values("If-Match"))
	if err != nil {
		writeStaffCaseError(c, err)
		return
	}
	command.Version = version
	request, err := s.newDirectoryRequest(c, "moderate_case", id, command)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	var result json.RawMessage
	err = s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(c, tx, true)
		if err != nil {
			return err
		}
		if err = requireDirectoryStepUp(ctx, tx, actor, "case"); err != nil {
			return err
		}
		records, err := lockStaffCases(ctx, tx, actor, true, id)
		if err != nil {
			return err
		}
		entry := records[id]
		replay, err := request.replay(ctx, tx, actor.AccountID)
		if err != nil {
			return err
		}
		if !replay.Valid {
			if entry.Version != version {
				return staffCaseVersionConflict
			}
			if err = applyCaseModeration(ctx, tx, actor.AccountID, entry, command.Action); err != nil {
				return err
			}
			if err = request.record(ctx, tx, id, auditEntry{ActorID: actor.AccountID, TargetID: id,
				RegionID: entry.RegionID, TargetType: "case", Action: "moderate", Reason: reason}); err != nil {
				return err
			}
		}
		if err = insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: entry.RegionID,
			TargetType: "case", Action: "read_private", Reason: "Staff case projection after moderation"}); err != nil {
			return err
		}
		result, err = readStaffCase(ctx, tx, id, scopeDirectory(actor.Roles))
		return err
	})
	if err != nil {
		writeStaffCaseError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func applyCaseModeration(ctx context.Context, tx pgx.Tx, actor pgtype.UUID, item lockedStaffCase, action string) error {
	var visibility, state, animal, situation string
	var point geo.Point
	err := tx.QueryRow(ctx, `SELECT c.visibility,c.moderation_state,c.animal_type,c.situation,
		ST_Y(l.exact_position::geometry),ST_X(l.exact_position::geometry)
		FROM public.cases c JOIN public.case_locations l ON l.case_id=c.id WHERE c.id=$1`, item.ID).
		Scan(&visibility, &state, &animal, &situation, &point.Lat, &point.Lon)
	if err != nil {
		return err
	}
	nextVisibility, nextState := "listed", "normal"
	switch action {
	case "hide":
		nextVisibility, nextState = "hidden", "hidden"
	case "restrict":
		nextVisibility, nextState = "restricted", "restricted"
	case "restore":
		if state == "normal" {
			return staffTransitionDenied
		}
		if situation == "suspected_cruelty" {
			nextVisibility = "restricted"
		}
	}
	if nextVisibility == visibility && nextState == state {
		return nil
	}

	q := sqlc.New(tx)
	assignment, err := q.ReadActiveCaseAssignment(ctx, item.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	hidden := nextVisibility == "hidden"
	release := hidden && assignment.ID.Valid
	if item.Version == maxStaffCaseVersion || (release && item.Version == maxStaffCaseVersion-1) {
		return staffTransitionDenied
	}
	var publicPoint *geo.Point
	if nextVisibility == "listed" && animal != "bird" && animal != "wild_mammal" && animal != "reptile" {
		publicPoint, err = geo.ProjectPublicPoint(ctx, tx, item.RegionID, point, false)
		if err != nil {
			return err
		}
	}
	at, err := q.CasePublicationClock(ctx)
	if err != nil {
		return err
	}
	if release {
		if err = cases.ReleaseCaseLifecycle(ctx, q, item.ID, assignment.ID, actor, "case_visibility_moderated", at); err != nil {
			return err
		}
	}
	relisted := nextVisibility == "listed" && visibility != "listed" && item.Status == "open"
	_, err = tx.Exec(ctx, `UPDATE public.cases SET visibility=$2,moderation_state=$3,updated_at=$4,
		version=version+1, dispatch_generation=dispatch_generation+CASE WHEN $5::boolean THEN 1 ELSE 0 END WHERE id=$1`,
		item.ID, nextVisibility, nextState, at, relisted)
	if err != nil {
		return err
	}
	var lat, lon *float64
	if publicPoint != nil {
		lat, lon = &publicPoint.Lat, &publicPoint.Lon
	}
	_, err = tx.Exec(ctx, `UPDATE public.case_locations SET public_position=
		ST_SetSRID(ST_MakePoint($2::double precision,$3::double precision),4326)::geography WHERE case_id=$1`, item.ID, lon, lat)
	if err != nil {
		return err
	}
	event, err := q.InsertLifecycleEvent(ctx, sqlc.InsertLifecycleEventParams{
		CaseID: item.ID, ActorID: actor, Type: "case_moderated", Visibility: "staff", At: at,
	})
	if err != nil {
		return err
	}
	if hidden && (item.Status == "open" || release) {
		return q.QueueAssignmentHandoff(ctx, item.ID)
	}
	if relisted {
		return q.EnqueueCaseDispatch(ctx, sqlc.EnqueueCaseDispatchParams{EventID: event, AvailableAt: at})
	}
	return nil
}
