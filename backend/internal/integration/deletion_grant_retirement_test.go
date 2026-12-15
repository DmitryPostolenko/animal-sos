package integration

import (
	"fmt"
	"testing"
	"time"
)

type recipientGrantFixture struct {
	first, second, historic, other, session string
	credentials                             staffCredentials
}

func (chat recipientErasureChat) newRecipientGrantFixture(t *testing.T, staff staffAuthFixture) recipientGrantFixture {
	t.Helper()
	g := recipientGrantFixture{first: newID(t), second: newID(t), historic: newID(t), other: newID(t)}
	chat.exec(t, `INSERT INTO public.staff_grants(id,account_id,role,region_id,revoked_at)
		VALUES ($1,$2,'moderator',$3,NULL),($4,$2,'moderator',$3,TIMESTAMPTZ '2020-01-01 00:00:00+00'),
		       ($5,$6,'moderator',$3,NULL)`, g.first, chat.recipient.id, chat.regionID, g.historic, g.other, chat.reporter.id)
	g.credentials, _, _ = staff.enrollStaff(t, chat.recipient.email, chat.recipient.id)
	if err := chat.db.QueryRow(chat.ctx, `SELECT id FROM public.staff_sessions
		WHERE account_id=$1 AND revoked_at IS NULL`, chat.recipient.id).Scan(&g.session); err != nil {
		t.Fatal("could not locate the recipient's real staff session")
	}
	// The staff enrollment helper expects a single visible role. Add the
	// second distinct live scope only after the current session exists.
	chat.exec(t, `INSERT INTO public.staff_grants(id,account_id,role,region_id)
		VALUES ($1,$2,'moderator',$3)`, g.second, chat.recipient.id, staff.staffRegion(t))
	return g
}

func (g recipientGrantFixture) snapshot(t *testing.T, chat recipientErasureChat) string {
	t.Helper()
	return chat.erasurePushSnapshot(t, `SELECT jsonb_build_array(
		(SELECT jsonb_agg(jsonb_build_array(to_jsonb(g), g.xmin::text) ORDER BY g.id)
			FROM public.staff_grants g WHERE id IN ($1,$2,$3,$4)),
		(SELECT jsonb_agg(jsonb_build_array(j.id,j.kind,j.target_id,j.recorded_at) ORDER BY j.id)
			FROM public.privacy_journal_entries j WHERE
				(j.kind='revoke_staff_grant' AND j.target_id IN ($1,$2,$3,$4))
				OR (j.kind='revoke_staff_session' AND j.target_id=$5)),
		(SELECT jsonb_build_array(to_jsonb(s), s.xmin::text) FROM public.staff_sessions s WHERE s.id=$5)
		)::text`, g.first, g.second, g.historic, g.other, g.session)
}

func (g recipientGrantFixture) controls(t *testing.T, chat recipientErasureChat) func(*testing.T) {
	t.Helper()
	snapshot := func(t *testing.T) string {
		t.Helper()
		return chat.erasurePushSnapshot(t, `SELECT jsonb_build_array(
			(SELECT jsonb_agg(jsonb_build_array(to_jsonb(g),g.xmin::text) ORDER BY g.id)
				FROM public.staff_grants g WHERE g.id IN ($1,$2)),
			(SELECT count(*) FROM public.privacy_journal_entries WHERE kind='revoke_staff_grant' AND target_id IN ($1,$2))
			)::text`, g.historic, g.other)
	}
	before := snapshot(t)
	return func(t *testing.T) {
		t.Helper()
		if snapshot(t) != before {
			t.Fatal("retirement rewrote a historically revoked grant or another account's live grant")
		}
	}
}

func (g recipientGrantFixture) witnessOrder(t *testing.T, chat recipientErasureChat, rows recipientErasureRows) {
	t.Helper()
	chat.caseDDL(t, "CREATE SEQUENCE public.demo_recipient_grant_witness")
	t.Cleanup(func() { chat.caseDDL(t, "DROP SEQUENCE public.demo_recipient_grant_witness") })
	chat.caseDDL(t, fmt.Sprintf(`CREATE FUNCTION public.demo_check_recipient_grant_order() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF OLD.account_id='%s' THEN
			IF OLD.id NOT IN ('%s','%s') OR OLD.revoked_at IS NOT NULL OR NEW.revoked_at IS NULL
				OR NOT EXISTS(SELECT 1 FROM public.identity_accounts WHERE id=OLD.account_id AND status='deletion_pending')
				OR NOT EXISTS(SELECT 1 FROM public.staff_sessions WHERE id='%s' AND revoked_at IS NOT NULL AND step_up_until IS NULL)
				OR EXISTS(SELECT 1 FROM public.in_app_notifications WHERE recipient_id=OLD.account_id)
				OR EXISTS(SELECT 1 FROM public.outbound_push_jobs WHERE id IN ('%s','%s'))
			THEN
				RAISE EXCEPTION 'DEMO grant retirement did not follow Identity and Delivery';
			END IF;
			PERFORM nextval('public.demo_recipient_grant_witness');
		END IF;
		RETURN NEW;
	END;
	$$`, chat.recipient.id, g.first, g.second, g.session, rows.caseJob, rows.caselessJob))
	t.Cleanup(func() { chat.caseDDL(t, "DROP FUNCTION public.demo_check_recipient_grant_order()") })
	chat.caseDDL(t, `CREATE TRIGGER demo_check_recipient_grant_order BEFORE UPDATE OF revoked_at ON public.staff_grants
		FOR EACH ROW EXECUTE FUNCTION public.demo_check_recipient_grant_order()`)
	t.Cleanup(func() { chat.caseDDL(t, "DROP TRIGGER demo_check_recipient_grant_order ON public.staff_grants") })
}

func (g recipientGrantFixture) assertUpdateCount(t *testing.T, chat recipientErasureChat, count int64) {
	t.Helper()
	assertCleanupDB(t, chat.caseTestFixture, "unexpected number of ordered grant updates",
		"SELECT last_value=$1 AND is_called FROM public.demo_recipient_grant_witness", count)
}

func (g recipientGrantFixture) assertRevoked(t *testing.T, chat recipientErasureChat, started time.Time) {
	t.Helper()
	assertCleanupDB(t, chat.caseTestFixture, "grant retirement or per-grant journal records did not commit once",
		`SELECT (SELECT count(*)=2 AND bool_and(g.account_id=$3 AND g.revoked_at IS NOT NULL
			AND g.revoked_at >= $4 AND g.revoked_at <= clock_timestamp() AND j.recorded_at>=g.revoked_at)
			FROM public.staff_grants g JOIN public.privacy_journal_entries j
				ON j.kind='revoke_staff_grant' AND j.target_id=g.id WHERE g.id IN ($1,$2))
		AND NOT EXISTS(SELECT 1 FROM public.staff_grants WHERE account_id=$3 AND revoked_at IS NULL)
		AND EXISTS(SELECT 1 FROM public.staff_sessions WHERE id=$5 AND revoked_at IS NOT NULL AND step_up_until IS NULL)
		AND (SELECT count(*)=1 FROM public.privacy_journal_entries WHERE kind='revoke_staff_session' AND target_id=$5)`,
		g.first, g.second, chat.recipient.id, started, g.session)
}
