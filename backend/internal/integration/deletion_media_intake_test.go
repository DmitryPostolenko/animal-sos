package integration

import (
	"fmt"
	"testing"
)

type erasurePhoto struct {
	id, source, full, preview string
}

func (chat caseMessageFixture) seedErasurePhoto(t *testing.T, state string) erasurePhoto {
	t.Helper()
	return chat.caseTestFixture.seedIntakePhoto(t, chat.item.ID, chat.reporter.id, state)
}

func (f caseTestFixture) seedIntakePhoto(t *testing.T, caseID, owner, state string) erasurePhoto {
	t.Helper()
	id, upload := newID(t), newID(t)
	p := erasurePhoto{id, "quarantine/" + id, "processed/" + id, "preview/" + id}
	f.exec(t, `INSERT INTO public.media_upload_sessions(id,case_id,owner_id,create_key,command_digest,content_type,byte_size,attached_id,quarantine_key,expires_at)
		VALUES($1,$2,$3,sha256(uuid_send($1)),sha256(uuid_send($1)),'image/jpeg',128,$4,$5,now()+interval '1 hour')`, upload, caseID, owner, id, p.source)
	f.exec(t, `INSERT INTO public.case_media(id,upload_id,case_id,owner_id,source_key,processed_key,preview_key,processing_state,moderation_state,sensitivity)
		VALUES($1,$2,$3,$4,$5,CASE WHEN $8='ready' THEN $6::text END,CASE WHEN $8='ready' THEN $7::text END,$8,'allowed_restricted','non_graphic')`,
		id, upload, caseID, owner, p.source, p.full, p.preview, state)
	if state == "ready" {
		f.exec(t, `INSERT INTO public.media_object_cleanup(object_key,case_id,owner_id,delete_after,write_until)
			SELECT unnest(ARRAY[$1,$2,$3]::text[]),$4,$5,now()+interval '1 day',now()+interval '1 hour'`,
			p.source, p.full, p.preview, caseID, owner)
	}
	return p
}

func (p erasurePhoto) snapshot(t *testing.T, chat caseMessageFixture) string {
	t.Helper()
	return chat.erasurePushSnapshot(t, `SELECT jsonb_build_array(
		(SELECT jsonb_build_array(to_jsonb(m),m.xmin::text) FROM public.case_media m WHERE id=$1),
		(SELECT jsonb_agg(jsonb_build_array(to_jsonb(c),c.xmin::text) ORDER BY object_key)
			FROM public.media_object_cleanup c WHERE object_key IN ($2,$3,$4)))::text`, p.id, p.source, p.full, p.preview)
}

func (p erasurePhoto) witnessBeforeInbox(t *testing.T, chat caseMessageFixture, notice string) {
	t.Helper()
	chat.caseDDL(t, "CREATE SEQUENCE public.demo_erasure_media_order")
	t.Cleanup(func() { chat.caseDDL(t, "DROP SEQUENCE public.demo_erasure_media_order") })
	chat.caseDDL(t, fmt.Sprintf(`CREATE FUNCTION public.demo_erasure_media_order() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF OLD.id='%s' THEN
			IF NOT EXISTS(SELECT 1 FROM public.case_media WHERE id='%s' AND processing_state='deleted'
				AND source_key='%s' AND processed_key IS NULL AND preview_key IS NULL)
				OR NOT (SELECT count(*)=3 AND bool_and(delete_after<=clock_timestamp() AND write_until>delete_after)
					FROM public.media_object_cleanup WHERE object_key IN ('%s','%s','%s'))
				OR NOT EXISTS(SELECT 1 FROM public.outbound_push_jobs WHERE notification_id=OLD.id)
			THEN
				RAISE EXCEPTION 'DEMO ready media not fenced before inbox cascade';
			END IF;
			PERFORM nextval('public.demo_erasure_media_order');
		END IF;
		RETURN OLD;
	END
	$$`, notice, p.id, p.source, p.source, p.full, p.preview))
	t.Cleanup(func() { chat.caseDDL(t, "DROP FUNCTION public.demo_erasure_media_order()") })
	chat.caseDDL(t, `CREATE TRIGGER demo_erasure_media_order BEFORE DELETE ON public.in_app_notifications
		FOR EACH ROW EXECUTE FUNCTION public.demo_erasure_media_order()`)
	t.Cleanup(func() { chat.caseDDL(t, "DROP TRIGGER demo_erasure_media_order ON public.in_app_notifications") })
}

func assertIntakeMediaOrder(t *testing.T, chat caseMessageFixture, count int64) {
	t.Helper()
	assertCleanupDB(t, chat.caseTestFixture, "unexpected ready-photo retirement order/count",
		"SELECT last_value=$1 AND is_called FROM public.demo_erasure_media_order", count)
}
