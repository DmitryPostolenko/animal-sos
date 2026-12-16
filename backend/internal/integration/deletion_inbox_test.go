package integration

import (
	"bytes"
	"os"
	"testing"

	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
)

type erasurePushIDs struct{ notice, job, binding, caseless, caselessJob, other string }

type erasurePushProbe struct {
	ids            erasurePushIDs
	assertRollback func(*testing.T)
	assertGone     func(*testing.T)
	finishStale    func(*testing.T)
}

func (chat caseMessageFixture) watchErasurePush(t *testing.T, recipient pushActor, token, binding, notice, other string) erasurePushProbe {
	t.Helper()
	job := chat.pushJob(t, notice, binding)
	caseless := newID(t)
	chat.exec(t, `INSERT INTO public.in_app_notifications(id,event_id,recipient_id,type)
		VALUES($1,gen_random_uuid(),$2,'responder_verification_decided')`, caseless, recipient.id)
	caselessJob := chat.pushJob(t, caseless, binding)
	ids := erasurePushIDs{notice: notice, job: job, binding: binding, caseless: caseless, caselessJob: caselessJob, other: other}
	assertCleanupDB(t, chat.caseTestFixture, "missing independent case-less and other-case inbox controls",
		`SELECT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id=$1 AND recipient_id=$2 AND case_id IS NULL)
			AND EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id=$3 AND case_id<>$4)`,
		caseless, recipient.id, other, chat.item.ID)
	chat.exec(t, "UPDATE public.outbound_push_jobs SET available_at=TIMESTAMPTZ '2000-01-01 00:00:00+00' WHERE id=$1", job)
	// The queue never calls a provider. The dedicated scratch runner can also
	// let us decode the original synthetic token using its own local test key.
	codec, err := notifications.NewDeviceTokenCodec([32]byte{1})
	if err != nil {
		t.Fatal("could not initialize the push fixture")
	}
	decodeToken := os.Getenv("PUSH_DEVICE_KEY_FILE") != ""
	if decodeToken {
		codec = integrationDeviceCodec(t)
	}
	queue := notifications.Push(chat.db, codec, nil).Queue
	lease, err := queue.ClaimPush(chat.ctx, 5, 30)
	if err != nil || lease == nil || lease.ID.String() != job || lease.Status != "leased" || lease.Attempts != 1 || !lease.Token.Valid {
		t.Fatal("push queue did not lease the real dependent job")
	}
	assertCleanupDB(t, chat.caseTestFixture, "push lease is not current and paired with its notice and device",
		`SELECT EXISTS(SELECT 1 FROM public.outbound_push_jobs WHERE id=$1 AND notification_id=$2 AND device_binding_id=$3
			AND status='leased' AND lease_token=$4 AND lease_until>clock_timestamp())`, job, notice, binding, lease.Token.String())
	registered := chat.pushBinding(t, binding)
	assertSealedPushToken(t, registered, token)
	getTarget := func(t *testing.T) {
		t.Helper()
		target, err := queue.Target(chat.ctx, *lease)
		if err != nil || target == nil || target.Notice.String() != notice || target.Account.String() != recipient.id ||
			target.Device.String() != recipient.device || target.Case.String() != chat.item.ID ||
			target.Type != "case_message_received" || target.Locale != "en" || !bytes.Equal(target.Cipher, registered.cipher) {
			t.Fatal("current push lease did not return the original authorized target and token")
		}
		if decodeToken {
			plain, err := codec.Open(target.Account, target.Device, target.Cipher)
			if err != nil || plain != token {
				t.Fatal("current push lease lost the original synthetic token")
			}
		}
	}
	getTarget(t)
	targetRows := func(t *testing.T) string {
		t.Helper()
		return chat.erasurePushSnapshot(t, `SELECT jsonb_build_array(
			(SELECT to_jsonb(n) FROM public.in_app_notifications n WHERE id=$1),
			(SELECT to_jsonb(j) FROM public.outbound_push_jobs j WHERE id=$2)
			)::text`, notice, job)
	}
	outside := func(t *testing.T) string {
		t.Helper()
		return chat.erasurePushSnapshot(t, `SELECT jsonb_build_array(
			(SELECT to_jsonb(d) FROM public.push_devices d WHERE id=$1),
			(SELECT to_jsonb(n) FROM public.in_app_notifications n WHERE id=$2),
			(SELECT to_jsonb(n) FROM public.in_app_notifications n WHERE id=$3),
			(SELECT to_jsonb(j) FROM public.outbound_push_jobs j WHERE id=$4)
			)::text`, binding, caseless, other, caselessJob)
	}
	beforeTargetRows, beforeOutside := targetRows(t), outside(t)
	assertOutside := func(t *testing.T) {
		t.Helper()
		if outside(t) != beforeOutside {
			t.Fatal("erasure changed the active binding/token or independent notifications")
		}
	}
	return erasurePushProbe{
		ids: ids,
		assertRollback: func(t *testing.T) {
			t.Helper()
			if targetRows(t) != beforeTargetRows {
				t.Fatal("failed intake did not restore the exact inbox and push lease rows")
			}
			assertOutside(t)
			getTarget(t)
			if decodeToken {
				t.Log("original push lease, device and decrypted synthetic token survived rollback")
			}
		},
		assertGone: func(t *testing.T) {
			t.Helper()
			assertCleanupDB(t, chat.caseTestFixture, "committed case intake did not physically delete the notice and dependent push",
				`SELECT NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id=$1)
					AND NOT EXISTS(SELECT 1 FROM public.outbound_push_jobs WHERE id=$2)`, notice, job)
			target, err := queue.Target(chat.ctx, *lease)
			if err != nil || target != nil {
				t.Fatal("retired lease retained a current target")
			}
			assertOutside(t)
		},
		finishStale: func(t *testing.T) {
			t.Helper()
			if err := queue.CompletePush(chat.ctx, *lease, "failed", "UNREGISTERED", 0); err != nil {
				t.Fatal("stale push completion returned an error")
			}
			assertOutside(t)
		},
	}
}

func (chat caseMessageFixture) erasurePushSnapshot(t *testing.T, query string, ids ...any) string {
	t.Helper()
	var value string
	if err := chat.db.QueryRow(chat.ctx, query, ids...).Scan(&value); err != nil {
		t.Fatal("could not inspect the synthetic push rows")
	}
	return value
}
