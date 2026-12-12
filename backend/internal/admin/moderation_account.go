package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type moderationAccount struct {
	ID          pgtype.UUID        `json:"id"`
	Status      string             `json:"status"`
	DisplayName *string            `json:"display_name"`
	Locale      *string            `json:"locale"`
	CreatedAt   pgtype.Timestamptz `json:"created_at"`
	region      pgtype.UUID
}

func lockModerationAccount(ctx context.Context, tx pgx.Tx, actor staffPrincipal, id pgtype.UUID, operational bool) (moderationAccount, error) {
	var account moderationAccount
	err := tx.QueryRow(ctx, `SELECT id,status,display_name,nullif(locale,''),created_at
		FROM public.identity_accounts WHERE id=$1 FOR NO KEY UPDATE`, id).
		Scan(&account.ID, &account.Status, &account.DisplayName, &account.Locale, &account.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return account, denyDirectory(ctx, tx, actor, "user", "Account unavailable in current staff scope", errStaffNotFound)
	}
	if err != nil {
		return account, err
	}

	scope := scopeDirectory(actor.Roles)
	err = tx.QueryRow(ctx, `SELECT region_id FROM (
		SELECT c.region_id FROM public.cases c
		WHERE (c.closed_at IS NULL OR (NOT $2::boolean AND c.closed_at>clock_timestamp()-interval '90 days'))
			AND (c.author_id=$1 OR EXISTS (
				SELECT 1 FROM public.case_assignments x WHERE x.case_id=c.id AND x.responder_id=$1 AND x.ended_at IS NULL))
		UNION
		SELECT region_id FROM public.reports WHERE target_type='user' AND target_id=$1
			AND (NOT $2::boolean OR status='pending_review')
		UNION
		SELECT suspension_region_id FROM public.identity_accounts
		WHERE id=$1 AND status='suspended' AND suspension_region_id IS NOT NULL AND NOT $2::boolean
	) related WHERE ($3::boolean OR region_id=ANY($4::uuid[])) ORDER BY region_id LIMIT 1`,
		id, operational, scope.global, scope.regions).Scan(&account.region)
	if errors.Is(err, pgx.ErrNoRows) {
		if !operational && scope.global {
			return account, nil
		}
		return account, denyDirectory(ctx, tx, actor, "user", "Account unavailable in current staff scope", errStaffNotFound)
	}
	return account, err
}

func (s *Service) readModerationUser(c *gin.Context) {
	id := readUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	var result moderationAccount
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(c, tx, false)
		if err != nil {
			return err
		}
		result, err = lockModerationAccount(ctx, tx, actor, id, false)
		if err != nil {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: result.region,
			TargetType: "user", Action: "read_private", Reason: "Staff account summary read"})
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *Service) readModerationContact(c *gin.Context) {
	var command struct {
		Reason string `json:"reason"`
	}
	id := readUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" || !readDirectoryObject(c, 8192, []string{"reason"}, nil, nil, &command) {
		writeStaffError(c, errInvalidInput)
		return
	}
	reason, valid := cleanDirectoryText(command.Reason, 500)
	if !valid {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	var email string
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(c, tx, true)
		if err != nil {
			return err
		}
		if err = requireDirectoryStepUp(ctx, tx, actor, "user"); err != nil {
			return err
		}
		account, err := lockModerationAccount(ctx, tx, actor, id, true)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `SELECT email FROM public.identity_accounts
			WHERE id=$1 AND status IN ('active','suspended')
			AND EXISTS (SELECT 1 FROM public.identity_document_acceptances a WHERE a.account_id=$1)`, id).Scan(&email)
		if errors.Is(err, pgx.ErrNoRows) {
			return denyDirectory(ctx, tx, actor, "user", "Verified account contact unavailable", errStaffNotFound)
		}
		if err != nil {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: account.region,
			TargetType: "user", Action: "read_private", Reason: reason})
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"type": "email", "value": email})
}

type staffBlock struct {
	ID        pgtype.UUID        `json:"id"`
	Blocker   pgtype.UUID        `json:"blocker_id"`
	Blocked   pgtype.UUID        `json:"blocked_id"`
	CreatedAt pgtype.Timestamptz `json:"created_at"`
}

func (s *Service) readModerationBlocks(c *gin.Context) {
	id := readUUID(c.Param("id"))
	filters, limit, cursor, err := parseDirectoryQuery(c.Request.URL.RawQuery, "user_blocks")
	if !id.Valid || filters.RegionID.Valid || err != nil {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	result := directoryPage[staffBlock]{Items: make([]staffBlock, 0, limit)}
	err = s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(c, tx, false)
		if err != nil {
			return err
		}
		account, err := lockModerationAccount(ctx, tx, actor, id, false)
		if err != nil {
			return err
		}
		binding, err := json.Marshal(struct {
			Roles  []roleScope
			Target string
			Actor  pgtype.UUID
			User   pgtype.UUID
		}{actor.Roles, "user_blocks", actor.AccountID, id})
		if err != nil {
			return err
		}
		position, err := s.decodeDirectoryCursor(cursor, binding)
		if err != nil {
			return err
		}
		scope := scopeDirectory(actor.Roles)
		rows, err := tx.Query(ctx, `SELECT b.id,b.blocker_id,b.blocked_user_id,b.created_at
			FROM public.user_blocks b WHERE $1 IN (b.blocker_id,b.blocked_user_id)
			AND ($2::uuid IS NULL OR b.id>$2)
			AND ($3::boolean OR EXISTS (
				SELECT 1 FROM public.cases c JOIN public.case_assignments a ON a.case_id=c.id
				WHERE c.region_id=ANY($4::uuid[])
				AND (c.closed_at IS NULL OR c.closed_at>clock_timestamp()-interval '90 days')
				AND ((c.author_id=b.blocker_id AND a.responder_id=b.blocked_user_id)
					OR (c.author_id=b.blocked_user_id AND a.responder_id=b.blocker_id))
			) OR EXISTS (
				SELECT 1 FROM public.reports r WHERE r.region_id=ANY($4::uuid[])
				AND r.target_type='user'
				AND ((r.reporter_id=b.blocker_id AND r.target_id=b.blocked_user_id)
					OR (r.reporter_id=b.blocked_user_id AND r.target_id=b.blocker_id))
			)) ORDER BY b.id LIMIT $5`, id, position, scope.global, scope.regions, limit+1)
		if err != nil {
			return err
		}
		result.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[staffBlock])
		if err != nil {
			return err
		}
		if len(result.Items) > limit {
			result.Items = result.Items[:limit]
			next := s.encodeDirectoryCursor(result.Items[limit-1].ID, binding)
			result.NextCursor = &next
		}
		return insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: account.region,
			TargetType: "user", Action: "read_private", Reason: "Staff account block history read"})
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *Service) changeModerationUserStatus(c *gin.Context) {
	var command struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	id := readUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 8192, []string{"status", "reason"}, nil, nil, &command) ||
		(command.Status != "active" && command.Status != "suspended") {
		writeStaffError(c, errInvalidInput)
		return
	}
	reason, valid := cleanDirectoryText(command.Reason, 500)
	if !valid {
		writeStaffError(c, errInvalidInput)
		return
	}
	command.Reason = reason
	request, err := s.newDirectoryRequest(c, "moderate_account", id, command)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	var result moderationAccount
	err = s.tx(ctx, func(tx pgx.Tx) error {
		// Share the global role lock with grant changes to preserve one active admin.
		if err := lockStaffRoleChanges(ctx, tx); err != nil {
			return err
		}
		actor, err := s.fullStaff(c, tx, true)
		if err != nil {
			return err
		}
		if err = requireDirectoryStepUp(ctx, tx, actor, "user"); err != nil {
			return err
		}
		result, err = lockModerationAccount(ctx, tx, actor, id, false)
		if err != nil {
			return err
		}
		if err = checkModerationStaffTarget(ctx, tx, actor, result, command.Status); err != nil {
			return err
		}
		replay, err := request.replay(ctx, tx, actor.AccountID)
		if err != nil || replay.Valid {
			return err
		}
		if !slices.Contains([]string{"active", "suspended"}, result.Status) {
			return staffTransitionDenied
		}
		if command.Status != result.Status {
			if command.Status == "suspended" {
				if err = suspendAccountCoordination(ctx, tx, actor, id); err != nil {
					return err
				}
			}
			if _, err = tx.Exec(ctx, `UPDATE public.identity_accounts SET status=$2,
				suspension_region_id=CASE WHEN $2='suspended' THEN $3::uuid END WHERE id=$1`,
				id, command.Status, result.region); err != nil {
				return err
			}
			result.Status = command.Status
		}
		return request.record(ctx, tx, id, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: result.region,
			TargetType: "user", Action: "change_status", Reason: reason})
	})
	if err != nil {
		writeStaffCaseError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func checkModerationStaffTarget(ctx context.Context, tx pgx.Tx, actor staffPrincipal, account moderationAccount, next string) error {
	var staff, adminTarget, otherActiveAdmin bool
	err := tx.QueryRow(ctx, `SELECT
		EXISTS (SELECT 1 FROM public.staff_grants WHERE account_id=$1 AND revoked_at IS NULL),
		EXISTS (SELECT 1 FROM public.staff_grants WHERE account_id=$1 AND revoked_at IS NULL AND role='admin'),
		EXISTS (SELECT 1 FROM public.staff_grants g JOIN public.identity_accounts a ON a.id=g.account_id
			WHERE g.account_id<>$1 AND g.revoked_at IS NULL AND g.role='admin' AND a.status='active')`, account.ID).
		Scan(&staff, &adminTarget, &otherActiveAdmin)
	if err != nil {
		return err
	}
	if staff && !hasGlobalStaffRole(actor.Roles) {
		return denyDirectory(ctx, tx, actor, "user", "Account status requires administrator authority", errAccessDenied)
	}
	if adminTarget && account.Status == "active" && next == "suspended" && !otherActiveAdmin {
		return errLastActiveAdmin
	}
	return nil
}

type moderationHandoff struct {
	ID       pgtype.UUID
	RegionID pgtype.UUID
	Version  int64
}

func suspendAccountCoordination(ctx context.Context, tx pgx.Tx, actor staffPrincipal, target pgtype.UUID) error {
	rows, err := tx.Query(ctx, `SELECT c.id,c.region_id,c.version FROM public.cases c
		WHERE c.closed_at IS NULL AND (c.author_id=$1 OR EXISTS (
			SELECT 1 FROM public.case_assignments a WHERE a.case_id=c.id AND a.ended_at IS NULL AND a.responder_id=$1))
		ORDER BY c.id FOR UPDATE OF c`, target)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[moderationHandoff])
	if err != nil {
		return err
	}
	scope := scopeDirectory(actor.Roles)
	for _, item := range items {
		if !scope.allows(item.RegionID) {
			return denyDirectory(ctx, tx, actor, "user", "Active coordination outside staff scope", errAccessDenied)
		}
		if item.Version == maxStaffCaseVersion {
			return staffTransitionDenied
		}
	}
	q := sqlc.New(tx)
	at, err := q.CasePublicationClock(ctx)
	if err != nil {
		return err
	}
	for _, item := range items {
		assignment, err := q.ReadActiveCaseAssignment(ctx, item.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if assignment.ID.Valid {
			if err := cases.RevokeAssignment(ctx, tx, item.ID, assignment.ID, actor.AccountID, cases.ParticipantSuspended, at); err != nil {
				return err
			}
		} else if err := q.QueueAssignmentHandoff(ctx, item.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) warnModerationUser(c *gin.Context) {
	var command struct {
		Key    string `json:"message_key"`
		Reason string `json:"reason"`
	}
	id := readUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 8192, []string{"message_key", "reason"}, nil, nil, &command) ||
		!slices.Contains([]string{"moderation.safety_warning", "moderation.privacy_warning", "moderation.conduct_warning"}, command.Key) {
		writeStaffError(c, errInvalidInput)
		return
	}
	reason, valid := cleanDirectoryText(command.Reason, 500)
	if !valid {
		writeStaffError(c, errInvalidInput)
		return
	}
	command.Reason = reason
	request, err := s.newDirectoryRequest(c, "warn_account", id, command)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	var notice pgtype.UUID
	var at pgtype.Timestamptz
	err = s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(c, tx, true)
		if err != nil {
			return err
		}
		account, err := lockModerationAccount(ctx, tx, actor, id, false)
		if err != nil {
			return err
		}
		if account.Status != "active" {
			return staffTransitionDenied
		}
		notice, err = request.replay(ctx, tx, actor.AccountID)
		if err != nil {
			return err
		}
		if notice.Valid {
			return tx.QueryRow(ctx, "SELECT created_at FROM public.moderation_notices WHERE id=$1 AND recipient_id=$2", notice, id).Scan(&at)
		}
		err = tx.QueryRow(ctx, `INSERT INTO public.moderation_notices (recipient_id,message_key) VALUES($1,$2)
			RETURNING id,created_at`, id, command.Key).Scan(&notice, &at)
		if err != nil {
			return err
		}
		return request.record(ctx, tx, notice, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: account.region,
			TargetType: "user", Action: "warn_account", Reason: reason})
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"id": notice, "state": "queued", "created_at": at})
}
