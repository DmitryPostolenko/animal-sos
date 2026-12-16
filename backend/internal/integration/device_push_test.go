package integration

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
)

func TestDevicePushIntegration(t *testing.T) {
	if os.Getenv("ASOS_DEVICE_PUSH") != "1" {
		t.Skip("requires the isolated Compose API, PostGIS and Mailpit with push delivery driven by the test")
	}

	t.Run("binds only the authenticated installation and lets only its owner unbind", func(t *testing.T) {
		newCaseTestFixture(t, true).testPushDeviceBinding(t)
	})

	codec := integrationDeviceCodec(t)
	for _, scenario := range []struct {
		name string
		run  func(caseTestFixture, *testing.T, *notifications.DeviceTokenCodec)
	}{
		{"records safe push data from the persisted inbox", caseTestFixture.testRecordedPush},
		{"retries an accepted push after losing its worker acknowledgement", caseTestFixture.testPushAcknowledgementLoss},
		{"disables a rejected token without affecting the inbox", caseTestFixture.testRejectedPush},
		{"rotation fences work queued for the previous token", caseTestFixture.testRotatedPush},
		{"logout revokes one family and logout all revokes every family", caseTestFixture.testPushLogout},
		{"checks current visibility, block, and expiry prior to transport", caseTestFixture.testStalePush},
		{"rechecks the current responder push preference", caseTestFixture.testPushPreference},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			scenario.run(newCaseTestFixture(t, true), t, codec)
		})
	}
}

type pushActor struct {
	responderActor
	device, challengeID string
}

func (f caseTestFixture) signInPushActor(t *testing.T, email, device string) pushActor {
	t.Helper()
	challenge, code := f.newChallenge(t, email, device)
	login := decode[session](t, f.verify(challenge.ID, code, device), http.StatusOK)
	me := decode[profile](t, f.api(http.MethodGet, "/me", nil, login.Access, ""), http.StatusOK)
	return pushActor{
		responderActor: responderActor{id: me.ID, email: email, access: login.Access},
		device:         device,
		challengeID:    challenge.ID,
	}
}

func (f caseTestFixture) registerPushDevice(access, device, token string) response {
	return f.api(http.MethodPost, "/devices", map[string]string{
		"device_id": device, "platform": "android", "locale": "en", "provider_token": token,
	}, access, "")
}

func (f caseTestFixture) bindPushDevice(t *testing.T, actor pushActor, token string) string {
	t.Helper()
	reply := f.registerPushDevice(actor.access, actor.device, token)
	device := decode[caseObject](t, reply, http.StatusOK)
	assertCaseNoStore(t, reply)
	assertCaseFields(t, device, "id", "device_id", "platform", "locale", "state", "updated_at")
	_, timestampErr := time.Parse(time.RFC3339Nano, caseString(device, "updated_at"))
	id := caseString(device, "id")
	if id == "" || caseString(device, "device_id") != actor.device || timestampErr != nil ||
		caseString(device, "platform") != "android" || caseString(device, "locale") != "en" ||
		caseString(device, "state") != "active" || bytes.Contains(reply.body, []byte(token)) {
		t.Fatal("registration did not return the current binding's safe metadata")
	}
	return id
}

type storedPushBinding struct {
	account, family, device string
	revision                int64
	disabled                bool
	cipher, digest          []byte
}

func (f caseTestFixture) pushBinding(t *testing.T, id string) storedPushBinding {
	t.Helper()
	var binding storedPushBinding
	if err := f.db.QueryRow(f.ctx, `
		SELECT account_id, family_id, device_id, revision, disabled_at IS NOT NULL, token_cipher, token_digest
		FROM public.push_devices WHERE id = $1`, id).
		Scan(&binding.account, &binding.family, &binding.device, &binding.revision, &binding.disabled, &binding.cipher, &binding.digest); err != nil {
		t.Fatal("could not read the synthetic device binding")
	}
	return binding
}

func assertSealedPushToken(t *testing.T, binding storedPushBinding, token string) {
	t.Helper()
	if binding.disabled || len(binding.cipher) == 0 || len(binding.digest) == 0 ||
		bytes.Contains(binding.cipher, []byte(token)) || bytes.Contains(binding.digest, []byte(token)) {
		t.Fatal("active registration did not store an opaque token and digest")
	}
}

func (f caseTestFixture) assertUnboundPushDevice(t *testing.T, id string) {
	t.Helper()
	binding := f.pushBinding(t, id)
	if !binding.disabled || binding.cipher != nil || binding.digest != nil {
		t.Fatal("disabled device retained usable token material")
	}
}

func (f caseTestFixture) testPushDeviceBinding(t *testing.T) {
	token := "DEMO-first-" + newID(t)
	owner := f.signInPushActor(t, demoEmail(t), newID(t))
	unbound := f.signInPushActor(t, demoEmail(t), "")

	wantError(t, f.registerPushDevice("", owner.device, token), http.StatusUnauthorized, "AUTH_REQUIRED")
	for _, reply := range []response{
		f.registerPushDevice(owner.access, newID(t), token),
		f.registerPushDevice(unbound.access, owner.device, token),
	} {
		wantError(t, reply, http.StatusForbidden, "DEVICE_INSTALLATION_MISMATCH")
		if bytes.Contains(reply.body, []byte(token)) {
			t.Fatal("registration error exposed the supplied provider token")
		}
	}
	var count int
	if err := f.db.QueryRow(f.ctx, "SELECT count(*) FROM public.push_devices WHERE account_id IN ($1, $2)", owner.id, unbound.id).
		Scan(&count); err != nil || count != 0 {
		t.Fatal("an unauthorized registration created a binding")
	}

	id := f.bindPushDevice(t, owner, token)
	initial := f.pushBinding(t, id)
	assertSealedPushToken(t, initial, token)
	var correctFamily bool
	if err := f.db.QueryRow(f.ctx, `
		SELECT EXISTS (
			SELECT 1 FROM public.identity_families WHERE id = $1 AND account_id = $2 AND device_id = $3 AND revoked_at IS NULL
		)`, initial.family, owner.id, owner.device).Scan(&correctFamily); err != nil ||
		!correctFamily || initial.account != owner.id || initial.device != owner.device || initial.revision < 1 {
		t.Fatal("registration did not persist the current account, family, and installation")
	}
	if f.bindPushDevice(t, owner, token) != id || f.pushBinding(t, id).revision != initial.revision {
		t.Fatal("repeated registration changed the device identity or delivery revision")
	}

	rotated := "DEMO-rotated-" + newID(t)
	if f.bindPushDevice(t, owner, rotated) != id {
		t.Fatal("token rotation changed the binding ID")
	}
	current := f.pushBinding(t, id)
	assertSealedPushToken(t, current, rotated)
	if current.revision != initial.revision+1 || bytes.Equal(current.digest, initial.digest) || bytes.Equal(current.cipher, initial.cipher) {
		t.Fatal("token rotation did not replace the opaque token or advance the delivery revision")
	}

	path := "/devices/" + id
	wantError(t, f.api(http.MethodDelete, path, nil, "", ""), http.StatusUnauthorized, "AUTH_REQUIRED")
	wantError(t, f.api(http.MethodDelete, path, nil, unbound.access, ""), http.StatusNotFound, "NOT_FOUND")
	wantError(t, f.api(http.MethodDelete, "/devices/"+newID(t), nil, owner.access, ""), http.StatusNotFound, "NOT_FOUND")
	assertSealedPushToken(t, f.pushBinding(t, id), rotated)
	for range 2 {
		reply := f.api(http.MethodDelete, path, nil, owner.access, "")
		reply.want(t, http.StatusNoContent)
		assertCaseNoStore(t, reply)
		if len(reply.body) != 0 {
			t.Fatal("device removal returned a body")
		}
		f.assertUnboundPushDevice(t, id)
	}
	wantError(t, f.api(http.MethodDelete, path, nil, unbound.access, ""), http.StatusNotFound, "NOT_FOUND")
}

func integrationDeviceCodec(t *testing.T) *notifications.DeviceTokenCodec {
	t.Helper()
	file, err := os.ReadFile(os.Getenv("PUSH_DEVICE_KEY_FILE"))
	if err != nil {
		t.Fatal("could not read the disposable Compose device key")
	}
	decoded, err := hex.DecodeString(strings.TrimSpace(string(file)))
	if err != nil || len(decoded) != 32 {
		t.Fatal("invalid disposable Compose device key")
	}
	codec, err := notifications.NewDeviceTokenCodec([32]byte(decoded))
	if err != nil {
		t.Fatal("could not initialize the disposable device token codec")
	}
	return codec
}

type pushTestTransport func(context.Context, string, notifications.PushMessage) notifications.PushResult

func (send pushTestTransport) Send(ctx context.Context, token string, message notifications.PushMessage) notifications.PushResult {
	return send(ctx, token, message)
}

func (f caseTestFixture) assignedPushChat(t *testing.T) (caseMessageFixture, pushActor) {
	t.Helper()
	reporterID, access := f.reporter(t)
	body := f.publication(t)
	item := f.assertPublished(t, f.createCase(body, access, newID(t)), reporterID, body)
	assignee := f.signInPushActor(t, demoEmail(t), newID(t))
	f.seedApprovedAssignmentResponder(t, assignee.id, body.Location)
	path := "/cases/" + item.ID
	assignment := assertPrivateAssignmentResponse(t, f.assignmentCommand(path+"/claim", nil, assignee.access, newID(t), 1),
		item, assignee.id, 2)
	return caseMessageFixture{
		caseTestFixture: f, item: item, publication: body, path: path, assignment: assignment,
		reporter: responderActor{id: reporterID, access: access}, assignee: assignee.responderActor,
	}, assignee
}

func (f caseMessageFixture) queueChatPush(t *testing.T) string {
	t.Helper()
	job := f.queueMessageNotice(t, f.reporter)
	f.deliverNotice(t, job)
	return f.noticeID(t, job, f.assignee.id)
}

func (f caseTestFixture) pushJob(t *testing.T, notice, binding string) string {
	t.Helper()
	var id string
	if err := f.db.QueryRow(f.ctx, `
		SELECT id FROM public.outbound_push_jobs WHERE notification_id = $1 AND device_binding_id = $2`,
		notice, binding).Scan(&id); err != nil {
		t.Fatal("inbox delivery did not enqueue a push for the device binding")
	}
	return id
}

func (f caseTestFixture) processPush(t *testing.T, id string, codec *notifications.DeviceTokenCodec, provider notifications.PushProvider) {
	t.Helper()
	f.exec(t, "UPDATE public.outbound_push_jobs SET available_at = TIMESTAMPTZ '2000-01-01 00:00:00+00' WHERE id = $1", id)
	if _, err := notifications.Push(f.db, codec, provider).Next(f.ctx); err != nil {
		t.Fatal("push worker failed while processing the prioritized job")
	}
}

func (f caseTestFixture) assertPushJob(t *testing.T, id, wantStatus string, wantCode string) {
	t.Helper()
	var status string
	var code string
	var fenced bool
	if err := f.db.QueryRow(f.ctx, `
		SELECT status, coalesce(last_error_code, ''), lease_token IS NOT NULL OR lease_until IS NOT NULL
		FROM public.outbound_push_jobs WHERE id = $1`, id).
		Scan(&status, &code, &fenced); err != nil {
		t.Fatal("could not inspect the outbound push job")
	}
	if status != wantStatus || fenced {
		t.Fatalf("wanted an unfenced %s push job, received %s (lease present: %t)", wantStatus, status, fenced)
	}
	if (wantCode != "" || wantStatus == "done") && code != wantCode {
		t.Fatal("push job did not store the expected safe result code")
	}
}

func unexpectedPush(t *testing.T) pushTestTransport {
	t.Helper()
	return func(context.Context, string, notifications.PushMessage) notifications.PushResult {
		t.Error("push transport received a notification whose delivery was revoked")
		return notifications.PushResult{Code: "RECORDED"}
	}
}

func (f caseTestFixture) testRecordedPush(t *testing.T, codec *notifications.DeviceTokenCodec) {
	chat, recipient := f.assignedPushChat(t)
	token := "DEMO-recorded-" + newID(t)
	binding := f.bindPushDevice(t, recipient, token)
	notice := chat.queueChatPush(t)
	job := f.pushJob(t, notice, binding)
	provider, err := notifications.NewPushProvider(f.ctx, "recording", "")
	if err != nil {
		t.Fatal("could not create the development recording provider")
	}
	recorder, ok := provider.(*notifications.RecordingPushProvider)
	if !ok {
		t.Fatal("recording mode did not use the development provider")
	}
	f.processPush(t, job, codec, recorder)
	f.assertPushJob(t, job, "done", "")
	messages := recorder.Messages()
	if len(messages) != 1 {
		t.Fatalf("recording provider received %d messages, wanted 1", len(messages))
	}
	message := messages[0]
	if message.NotificationID != notice || message.CaseID != chat.item.ID || message.Type != "case_message_received" ||
		message.Locale != "en" || !message.ExpiresAt.After(time.Now()) {
		t.Fatal("push carried the wrong inbox reference or delivery metadata")
	}
	wire, err := json.Marshal(message)
	var fields caseObject
	if err != nil || json.Unmarshal(wire, &fields) != nil || len(fields) != 5 {
		t.Fatal("recording provider received unexpected payload fields")
	}
	for _, privateValue := range []string{token, chat.publication.Landmark, chat.publication.Description, "DEMO private inbox probe"} {
		if bytes.Contains(wire, []byte(privateValue)) {
			t.Fatal("push contained provider credentials or private case data")
		}
	}
	inbox := assertInbox(t, f.inbox(recipient.access, ""), notice)
	assertInboxCase(t, inbox.Items[0], message.Type, chat.item.ID)
	if inbox.Items[0].ReadAt != nil {
		t.Fatal("recorded push marked the inbox entry as read")
	}
}

func (f caseTestFixture) testPushAcknowledgementLoss(t *testing.T, codec *notifications.DeviceTokenCodec) {
	chat, recipient := f.assignedPushChat(t)
	binding := f.bindPushDevice(t, recipient, "DEMO-acknowledgement-loss-"+newID(t))
	notice := chat.queueChatPush(t)
	job := f.pushJob(t, notice, binding)
	f.exec(t, "UPDATE public.outbound_push_jobs SET available_at = TIMESTAMPTZ '2000-01-01 00:00:00+00' WHERE id = $1", job)

	ctx, cancel := context.WithCancel(f.ctx)
	defer cancel()
	var sent []notifications.PushMessage
	provider := pushTestTransport(func(_ context.Context, _ string, message notifications.PushMessage) notifications.PushResult {
		sent = append(sent, message)
		if len(sent) == 1 {
			// Simulate an external acceptance whose result the worker cannot save.
			cancel()
		}
		return notifications.PushResult{Code: "ACCEPTED"}
	})
	processed, err := notifications.Push(f.db, codec, provider).Next(ctx)
	if !processed || !errors.Is(err, context.Canceled) || len(sent) != 1 || sent[0].NotificationID != notice {
		t.Fatal("the first acceptance did not leave the worker acknowledgement incomplete")
	}
	var leased bool
	err = f.db.QueryRow(f.ctx, `SELECT status='leased' AND attempts=1 AND lease_token IS NOT NULL
		AND lease_until>clock_timestamp() FROM public.outbound_push_jobs WHERE id=$1`, job).Scan(&leased)
	if err != nil || !leased {
		t.Fatal("the first push attempt did not retain its live lease")
	}
	assertInbox(t, f.inbox(recipient.access, ""), notice)

	f.exec(t, "UPDATE public.outbound_push_jobs SET lease_until = TIMESTAMPTZ '2000-01-01 00:00:00+00' WHERE id = $1", job)
	f.processPush(t, job, codec, provider)
	f.assertPushJob(t, job, "done", "")
	var attempts int
	if err = f.db.QueryRow(f.ctx, "SELECT attempts FROM public.outbound_push_jobs WHERE id=$1", job).Scan(&attempts); err != nil || attempts != 2 {
		t.Fatal("the recovered push did not finish on attempt two")
	}
	if len(sent) != 2 || sent[1].NotificationID != notice {
		t.Fatal("external retry did not reuse the original notification ID")
	}
	inbox := assertInbox(t, f.inbox(recipient.access, ""), notice)
	assertInboxCase(t, inbox.Items[0], "case_message_received", chat.item.ID)
}

func (f caseTestFixture) testRejectedPush(t *testing.T, codec *notifications.DeviceTokenCodec) {
	chat, recipient := f.assignedPushChat(t)
	token := "DEMO-rejected-" + newID(t)
	binding := f.bindPushDevice(t, recipient, token)
	notice := chat.queueChatPush(t)
	job := f.pushJob(t, notice, binding)
	calls := 0
	code := "UNREGISTERED"
	reject := pushTestTransport(func(_ context.Context, gotToken string, message notifications.PushMessage) notifications.PushResult {
		calls++
		if gotToken != token || message.NotificationID != notice {
			t.Error("transport did not receive the current device token and inbox reference")
		}
		return notifications.PushResult{Code: code}
	})
	f.processPush(t, job, codec, reject)
	f.assertPushJob(t, job, "failed", code)
	f.assertUnboundPushDevice(t, binding)
	if calls != 1 {
		t.Fatalf("provider rejection took %d transport calls, wanted 1", calls)
	}

	next := chat.queueChatPush(t)
	inbox := assertInbox(t, f.inbox(recipient.access, ""), next, notice)
	for _, item := range inbox.Items {
		assertInboxCase(t, item, "case_message_received", chat.item.ID)
		if item.ReadAt != nil {
			t.Fatal("provider rejection marked a notification as read")
		}
	}
	f.api(http.MethodPost, "/notifications/"+notice+"/read", nil, recipient.access, "").want(t, http.StatusNoContent)
	afterRead := assertInbox(t, f.inbox(recipient.access, ""), next, notice)
	if afterRead.Items[0].ReadAt != nil || afterRead.Items[1].ReadAt == nil {
		t.Fatal("explicit acknowledgement did not mark only the rejected push's inbox entry as read")
	}

	var jobs int
	if err := f.db.QueryRow(f.ctx, "SELECT count(*) FROM public.outbound_push_jobs WHERE notification_id = $1", next).
		Scan(&jobs); err != nil || jobs != 0 {
		t.Fatal("a disabled device still received new push jobs")
	}
}

func (f caseTestFixture) testRotatedPush(t *testing.T, codec *notifications.DeviceTokenCodec) {
	chat, recipient := f.assignedPushChat(t)
	binding := f.bindPushDevice(t, recipient, "DEMO-before-rotation-"+newID(t))
	old := chat.queueChatPush(t)
	oldJob := f.pushJob(t, old, binding)

	token := "DEMO-after-rotation-" + newID(t)
	if f.bindPushDevice(t, recipient, token) != binding {
		t.Fatal("rotated registration changed the binding ID")
	}
	f.processPush(t, oldJob, codec, unexpectedPush(t))
	f.assertPushJob(t, oldJob, "superseded", "STALE_TARGET")

	inFlight := chat.queueChatPush(t)
	inFlightJob := f.pushJob(t, inFlight, binding)
	nextToken := "DEMO-concurrent-rotation-" + newID(t)
	f.processPush(t, inFlightJob, codec, pushTestTransport(func(_ context.Context, gotToken string, message notifications.PushMessage) notifications.PushResult {
		if gotToken != token || message.NotificationID != inFlight {
			t.Error("leased job did not use the token for its revision")
		}
		if f.bindPushDevice(t, recipient, nextToken) != binding {
			t.Error("rotation during delivery changed the binding ID")
		}
		return notifications.PushResult{Code: "UNREGISTERED"}
	}))
	f.assertPushJob(t, inFlightJob, "failed", "UNREGISTERED")
	assertSealedPushToken(t, f.pushBinding(t, binding), nextToken)

	current := chat.queueChatPush(t)
	currentJob := f.pushJob(t, current, binding)
	calls := 0
	f.processPush(t, currentJob, codec, pushTestTransport(func(_ context.Context, gotToken string, message notifications.PushMessage) notifications.PushResult {
		calls++
		if gotToken != nextToken || message.NotificationID != current {
			t.Error("new push did not target the rotated device token and the current inbox entry")
		}
		return notifications.PushResult{Code: "ACCEPTED"}
	}))
	f.assertPushJob(t, currentJob, "done", "")
	if calls != 1 {
		t.Fatalf("new push took %d transport calls, wanted 1", calls)
	}
	assertInbox(t, f.inbox(recipient.access, ""), current, inFlight, old)
}

func (f caseTestFixture) testPushLogout(t *testing.T, codec *notifications.DeviceTokenCodec) {
	chat, first := f.assignedPushChat(t)
	firstID := f.bindPushDevice(t, first, "DEMO-first-session-"+newID(t))
	f.ageChallenge(t, first.challengeID, "-61 seconds")
	second := f.signInPushActor(t, first.email, newID(t))
	secondToken := "DEMO-second-session-" + newID(t)
	secondID := f.bindPushDevice(t, second, secondToken)
	if second.id != first.id || secondID == firstID {
		t.Fatal("the second installation did not get its own device binding for the shared account")
	}

	notice := chat.queueChatPush(t)
	firstJob := f.pushJob(t, notice, firstID)
	secondJob := f.pushJob(t, notice, secondID)
	f.exec(t, "UPDATE public.outbound_push_jobs SET available_at = expires_at WHERE id = $1", secondJob)
	f.api(http.MethodPost, "/auth/logout", nil, first.access, "").want(t, http.StatusNoContent)
	f.api(http.MethodGet, "/me", nil, first.access, "").want(t, http.StatusUnauthorized)
	f.api(http.MethodGet, "/me", nil, second.access, "").want(t, http.StatusOK)
	f.assertUnboundPushDevice(t, firstID)
	if f.pushBinding(t, secondID).disabled {
		t.Fatal("single-session logout revoked another installation")
	}
	f.processPush(t, firstJob, codec, unexpectedPush(t))
	f.assertPushJob(t, firstJob, "superseded", "STALE_TARGET")
	f.processPush(t, secondJob, codec, pushTestTransport(func(_ context.Context, gotToken string, message notifications.PushMessage) notifications.PushResult {
		if gotToken != secondToken || message.NotificationID != notice {
			t.Error("single-session logout affected delivery to another installation")
		}
		return notifications.PushResult{Code: "ACCEPTED"}
	}))
	f.assertPushJob(t, secondJob, "done", "")
	assertInbox(t, f.inbox(second.access, ""), notice)

	f.ageChallenge(t, second.challengeID, "-61 seconds")
	third := f.signInPushActor(t, first.email, newID(t))
	thirdID := f.bindPushDevice(t, third, "DEMO-third-session-"+newID(t))
	next := chat.queueChatPush(t)
	thirdJob := f.pushJob(t, next, thirdID)
	secondNextJob := f.pushJob(t, next, secondID)
	f.api(http.MethodPost, "/auth/logout-all", nil, second.access, "").want(t, http.StatusNoContent)
	for _, actor := range []pushActor{second, third} {
		f.api(http.MethodGet, "/me", nil, actor.access, "").want(t, http.StatusUnauthorized)
	}
	for _, id := range []string{secondID, thirdID} {
		f.assertUnboundPushDevice(t, id)
	}
	for _, id := range []string{secondNextJob, thirdJob} {
		f.processPush(t, id, codec, unexpectedPush(t))
		f.assertPushJob(t, id, "superseded", "STALE_TARGET")
	}
}

func (f caseTestFixture) testStalePush(t *testing.T, codec *notifications.DeviceTokenCodec) {
	for _, scenario := range []struct {
		name          string
		change        func(*testing.T, caseMessageFixture, string)
		keepInboxCase bool
		code          string
	}{
		{"hidden case", func(t *testing.T, chat caseMessageFixture, _ string) {
			chat.exec(t, "UPDATE public.cases SET visibility = 'hidden' WHERE id = $1", chat.item.ID)
			wantError(t, chat.api(http.MethodGet, chat.path, nil, chat.assignee.access, ""), http.StatusNotFound, "NOT_FOUND")
		}, false, "STALE_TARGET"},
		{"blocked participant", func(t *testing.T, chat caseMessageFixture, _ string) {
			assertBlockResult(t, chat.block(chat.reporter, chat.assignee.id, newID(t)), "open", chat.item.ID)
			assertSafeAssignmentResponse(t, chat.api(http.MethodGet, chat.path, nil, chat.assignee.access, ""), chat.item, "open")
			wantError(t, chat.list(chat.assignee, ""), http.StatusNotFound, "NOT_FOUND")
		}, false, "STALE_TARGET"},
		{"expired job", func(t *testing.T, chat caseMessageFixture, job string) {
			chat.exec(t, `
				UPDATE public.outbound_push_jobs
				SET available_at = statement_timestamp() - interval '2 minutes', expires_at = statement_timestamp() - interval '1 minute'
				WHERE id = $1`, job)
		}, true, "EXPIRED"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			chat, recipient := f.assignedPushChat(t)
			binding := f.bindPushDevice(t, recipient, "DEMO-stale-"+newID(t))
			notice := chat.queueChatPush(t)
			job := f.pushJob(t, notice, binding)
			scenario.change(t, chat, job)

			f.processPush(t, job, codec, unexpectedPush(t))
			f.assertPushJob(t, job, "superseded", scenario.code)
			inbox := assertInbox(t, f.inbox(recipient.access, ""), notice)
			wantCase := ""
			if scenario.keepInboxCase {
				wantCase = chat.item.ID
			}
			assertInboxCase(t, inbox.Items[0], "case_message_received", wantCase)
		})
	}
}

func (f caseTestFixture) testPushPreference(t *testing.T, codec *notifications.DeviceTokenCodec) {
	reporter, access := f.reporter(t)
	body := f.publication(t)
	recipient := f.signInPushActor(t, demoEmail(t), newID(t))
	f.seedApprovedAssignmentResponder(t, recipient.id, body.Location)
	binding := f.bindPushDevice(t, recipient, "DEMO-preference-"+newID(t))
	item := f.assertPublished(t, f.createCase(body, access, newID(t)), reporter, body)
	dispatch := f.dispatchNotice(t, item.ID, "created", 1)
	f.deliverNotice(t, dispatch)
	notice := f.noticeID(t, dispatch, recipient.id)
	job := f.pushJob(t, notice, binding)

	f.api(http.MethodPatch, responderProfilePath, map[string]any{
		"notification_preferences": map[string]bool{"new_case_push": false},
	}, recipient.access, newID(t)).want(t, http.StatusOK)
	f.processPush(t, job, codec, unexpectedPush(t))
	f.assertPushJob(t, job, "superseded", "STALE_TARGET")

	inbox := assertInbox(t, f.inbox(recipient.access, ""), notice)
	assertInboxCase(t, inbox.Items[0], "eligible_case_opened", item.ID)
}
