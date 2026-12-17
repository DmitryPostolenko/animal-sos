package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	deletion "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/wiring/postgres"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/wiring/postgres"
	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/wiring/postgres"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	staff "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/wiring/postgres"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	webChallengePath    = "/account-deletion/email/challenge"
	webConfirmationPath = "/account-deletion/request"
	myChallengePath     = "/me/deletion-request/challenge"
	myConfirmationPath  = "/me/deletion-request"
)

func TestDeletionAuthIntegration(t *testing.T) {
	if os.Getenv("DELETION_INTEGRATION") != "1" {
		t.Skip("requires the isolated Compose API, PostgreSQL and Mailpit services")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal("could not configure the local database connection")
	}
	defer db.Close()
	f := fixture{ctx: ctx, client: &http.Client{Timeout: 8 * time.Second}, db: db}
	settings := decode[struct {
		Terms   string `json:"terms_version"`
		Privacy string `json:"privacy_version"`
	}](t, f.api("GET", "/config", nil, "", ""), 200)
	f.terms, f.privacy = settings.Terms, settings.Privacy
	t.Run("unbound web proof cannot delete a later registration", f.testUnboundDeletionProof)
	t.Run("web proof for suspended account ignores session identity", f.testWebDeletionProof)
	t.Run("mobile proof is account and purpose bound", f.testMobileDeletionProof)
	t.Run("invalid attempts commit, expiration and resend limits hold", f.testDeletionProofLimits)
	t.Run("journal failure preserves account and proof", f.testDeletionProofRollback)
}

func (f fixture) deletionMail(t *testing.T, email, path, access string) (challenge, string) {
	t.Helper()
	search := mailURL + "/search?query=" + url.QueryEscape("to:"+email)
	previous := map[string]bool{}
	for _, message := range f.mailMessages(t, search) {
		previous[message.ID] = true
	}
	var body any
	if path == webChallengePath {
		body = map[string]string{"email": strings.ToUpper(email), "locale": "en"}
	}
	r := f.api("POST", path, body, access, "")
	ch := assertChallenge(t, r)
	if len(decode[map[string]json.RawMessage](t, r, 202)) != 3 {
		t.Fatal("challenge receipt exposed extra fields")
	}
	return ch, f.mailCode(t, search, previous)
}

func (f fixture) confirmAccount(path, token, id, code string) response {
	return f.api("POST", path, map[string]any{"challenge_id": id, "code": code, "confirm": true}, token, "")
}

func (f fixture) testUnboundDeletionProof(t *testing.T) {
	email := demoEmail(t)
	ch, code := f.deletionMail(t, email, webChallengePath, "")
	wantError(t, f.confirmAccount(webConfirmationPath, "", ch.ID, code), 401, "AUTH_CHALLENGE_INVALID")
	var exists bool
	if err := f.db.QueryRow(f.ctx, "SELECT EXISTS (SELECT FROM identity_accounts WHERE email=$1)", email).Scan(&exists); err != nil || exists {
		t.Fatal("unknown recipient acquired an account")
	}
	registered := f.signIn(t, email, "")
	wantError(t, f.confirmAccount(webConfirmationPath, registered.Access, ch.ID, code), 401, "AUTH_CHALLENGE_INVALID")
	f.api("GET", "/me", nil, registered.Access, "").want(t, 200)
}

func (f fixture) testWebDeletionProof(t *testing.T) {
	email := demoEmail(t)
	target, region, notice := newID(t), newID(t), newID(t)
	f.exec(t, `INSERT INTO public.service_regions(id,name,polygon,timezone,locale)
		VALUES($1,'DEMO suspension region',ST_MakeEnvelope(0,0,1,1,4326),'UTC','en')`, region)
	f.exec(t, `INSERT INTO public.identity_accounts(id,email,locale,status,suspension_region_id)
		VALUES($1,$2,'en','suspended',$3)`, target, email, region)
	f.exec(t, `INSERT INTO public.in_app_notifications(id,event_id,recipient_id,type,account_warning_key)
		VALUES($1,gen_random_uuid(),$2,'account_warning','moderation.safety_warning')`, notice, target)
	other := f.signIn(t, demoEmail(t), "")
	ch, code := f.deletionMail(t, email, webChallengePath, "")
	wantError(t, f.confirmAccount(myConfirmationPath, other.Access, ch.ID, code), 401, "AUTH_CHALLENGE_INVALID")
	fixture := caseTestFixture{fixture: f}
	record := recipientMainJournalID(target)
	recipientJournalFile(t, record, false)
	removeFault := fixture.failSuspendedAccountJournal(t, target, region, notice)
	f.confirmAccount(webConfirmationPath, other.Access, ch.ID, code).want(t, http.StatusServiceUnavailable)
	assertCleanupDB(t, fixture, "late fault did not observe cleared region and recipient inbox",
		"SELECT last_value=1 AND is_called FROM public.demo_suspended_intake_witness")
	assertCleanupDB(t, fixture, "failed intake changed the suspended account, proof, recipient inbox or durable rows",
		`SELECT EXISTS(SELECT 1 FROM public.identity_accounts WHERE id=$1 AND status='suspended' AND suspension_region_id=$2)
		AND EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id=$3 AND recipient_id=$1)
		AND EXISTS(SELECT 1 FROM public.identity_challenges WHERE id=$4 AND consumed_at IS NULL AND invalidated_at IS NULL)
		AND NOT EXISTS(SELECT 1 FROM public.deletion_jobs WHERE account_id=$1)
		AND NOT EXISTS(SELECT 1 FROM public.privacy_journal_entries WHERE id=$5)`, target, region, notice, ch.ID, record)
	recipientJournalFile(t, record, false)
	removeFault()
	a, b := race(func() response { return f.confirmAccount(webConfirmationPath, other.Access, ch.ID, code) })
	if a.status != 202 {
		a, b = b, a
	}
	assertDeletionReceipt(t, a)
	wantError(t, b, 401, "AUTH_CHALLENGE_INVALID")
	assertCleanupDB(t, fixture, "confirmed suspended intake did not clear region once, or lost the original job region",
		`SELECT EXISTS(SELECT 1 FROM public.identity_accounts WHERE id=$1 AND status='deletion_pending' AND suspension_region_id IS NULL)
		AND NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id=$3)
		AND (SELECT count(*)=1 FROM public.deletion_jobs WHERE id=$4 AND account_id=$1 AND region_id=$2)
		AND (SELECT count(*)=1 FROM public.privacy_journal_entries WHERE id=$4 AND target_id=$1 AND kind='delete_account')`, target, region, notice, record)
	recipientJournalFile(t, record, true)
	t.Log("suspended intake rollback preserved original region and proof; retry cleared region once")
	f.api("GET", "/me", nil, other.Access, "").want(t, 200)
}

func (f caseTestFixture) failSuspendedAccountJournal(t *testing.T, target, region, notice string) func() {
	t.Helper()
	f.caseDDL(t, "CREATE SEQUENCE public.demo_suspended_intake_witness")
	t.Cleanup(func() { f.caseDDL(t, "DROP SEQUENCE public.demo_suspended_intake_witness") })
	f.caseDDL(t, fmt.Sprintf(`CREATE FUNCTION public.demo_suspended_intake_fault() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF NEW.kind='delete_account' AND NEW.target_id='%s'
			AND EXISTS(SELECT 1 FROM public.identity_accounts WHERE id=NEW.target_id AND status='deletion_pending' AND suspension_region_id IS NULL)
			AND EXISTS(SELECT 1 FROM public.deletion_jobs WHERE id=NEW.job_id AND region_id='%s')
			AND NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id='%s')
		THEN
			PERFORM nextval('public.demo_suspended_intake_witness');
			RAISE EXCEPTION 'DEMO late suspended account journal failure';
		END IF;
		RETURN NEW;
	END
	$$`, target, region, notice))
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_suspended_intake_fault()") })
	f.caseDDL(t, `CREATE TRIGGER demo_suspended_intake_fault BEFORE INSERT ON public.privacy_journal_entries
		FOR EACH ROW EXECUTE FUNCTION public.demo_suspended_intake_fault()`)
	remove := func() {
		f.caseDDL(t, "DROP TRIGGER IF EXISTS demo_suspended_intake_fault ON public.privacy_journal_entries")
	}
	t.Cleanup(remove)
	return remove
}

func (f fixture) testMobileDeletionProof(t *testing.T) {
	email := demoEmail(t)
	login, loginCode := f.newChallenge(t, email, "")
	owner := decode[session](t, f.verify(login.ID, loginCode, ""), 200)
	other := f.signIn(t, demoEmail(t), "")
	wantError(t, f.api("POST", myChallengePath, nil, "", ""), 401, "AUTH_REQUIRED")
	ch, code := f.deletionMail(t, email, myChallengePath, owner.Access)
	webBody := map[string]string{"email": email, "locale": "en"}
	wantError(t, f.api("POST", webChallengePath, webBody, "", ""), 429, "RATE_LIMITED")
	f.ageChallenge(t, ch.ID, "-61 seconds")
	webProof, webCode := f.deletionMail(t, email, webChallengePath, "")
	wantError(t, f.confirmAccount(myConfirmationPath, owner.Access, webProof.ID, webCode), 401, "AUTH_CHALLENGE_INVALID")
	var live bool
	if err := f.db.QueryRow(f.ctx, "SELECT invalidated_at IS NULL FROM identity_challenges WHERE id=$1", ch.ID).Scan(&live); err != nil || !live {
		t.Fatal("web resend invalidated a mobile proof")
	}
	wantError(t, f.verify(ch.ID, code, ""), 401, "AUTH_CHALLENGE_INVALID")
	wantError(t, f.confirmAccount(webConfirmationPath, "", ch.ID, code), 401, "AUTH_CHALLENGE_INVALID")
	wantError(t, f.confirmAccount(myConfirmationPath, other.Access, ch.ID, code), 401, "AUTH_CHALLENGE_INVALID")
	f.ageChallenge(t, login.ID, "-61 seconds")
	fresh, unusedCode := f.newChallenge(t, email, "")
	wantError(t, f.confirmAccount(myConfirmationPath, owner.Access, fresh.ID, unusedCode), 401, "AUTH_CHALLENGE_INVALID")
	for _, confirm := range []any{false, nil, "true"} {
		body := map[string]any{"challenge_id": ch.ID, "code": code, "confirm": confirm}
		wantError(t, f.api("POST", myConfirmationPath, body, owner.Access, ""), 400, "VALIDATION_FAILED")
	}
	replacement := demoEmail(t)
	f.exec(t, "UPDATE identity_accounts SET email=$1 WHERE email=$2", replacement, email)
	wantError(t, f.confirmAccount(myConfirmationPath, owner.Access, ch.ID, code), 401, "AUTH_CHALLENGE_INVALID")
	newChallenge, newCode := f.deletionMail(t, replacement, myChallengePath, owner.Access)
	assertDeletionReceipt(t, f.confirmAccount(myConfirmationPath, owner.Access, newChallenge.ID, newCode))
	wantError(t, f.api("GET", "/me", nil, owner.Access, ""), 401, "AUTH_REQUIRED")
	wantError(t, f.refresh(owner.Refresh, newID(t)), 401, "REFRESH_INVALID")
}

func assertDeletionReceipt(t *testing.T, r response) {
	t.Helper()
	var receipt struct {
		ID         string    `json:"id"`
		Status     string    `json:"status"`
		Requested  time.Time `json:"requested_at"`
		Due        time.Time `json:"cleanup_due_at"`
		Exceptions []string  `json:"exception_codes"`
	}
	fields := decode[map[string]json.RawMessage](t, r, 202)
	if err := json.Unmarshal(r.body, &receipt); err != nil || len(fields) != 5 || receipt.ID == "" ||
		receipt.Status != "requested" || receipt.Due.Sub(receipt.Requested) != 30*24*time.Hour ||
		receipt.Exceptions == nil || !strings.Contains(r.header.Get("Cache-Control"), "no-store") {
		t.Fatal("deletion receipt disclosed extra fields or omitted the deadline or exceptions")
	}
}

func (f fixture) testDeletionProofLimits(t *testing.T) {
	email := demoEmail(t)
	f.exec(t, "INSERT INTO identity_accounts(email,locale) VALUES ($1,'en')", email)
	ch, code := f.deletionMail(t, email, webChallengePath, "")
	body := map[string]string{"email": email, "locale": "en"}
	limited := f.api("POST", webChallengePath, body, "", "")
	wantError(t, limited, 429, "RATE_LIMITED")
	if limited.header.Get("Retry-After") == "" {
		t.Fatal("missing retry metadata")
	}
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	for range 5 {
		wantError(t, f.confirmAccount(webConfirmationPath, "", ch.ID, wrong), 401, "AUTH_CHALLENGE_INVALID")
	}
	wantError(t, f.confirmAccount(webConfirmationPath, "", ch.ID, code), 401, "AUTH_CHALLENGE_INVALID")
	var attempts int
	if err := f.db.QueryRow(f.ctx, "SELECT attempts FROM identity_challenges WHERE id=$1", ch.ID).Scan(&attempts); err != nil || attempts != 5 {
		t.Fatal("failed verification did not persist the attempt counter")
	}
	for i := 1; i < 5; i++ {
		f.ageChallenge(t, ch.ID, "-61 seconds")
		previous, previousCode := ch, code
		ch, code = f.deletionMail(t, email, webChallengePath, "")
		wantError(t, f.confirmAccount(webConfirmationPath, "", previous.ID, previousCode), 401, "AUTH_CHALLENGE_INVALID")
	}
	f.ageChallenge(t, ch.ID, "-11 minutes")
	wantError(t, f.confirmAccount(webConfirmationPath, "", ch.ID, code), 401, "AUTH_CHALLENGE_INVALID")
	wantError(t, f.api("POST", webChallengePath, body, "", ""), 429, "RATE_LIMITED")
}

func (f fixture) testDeletionProofRollback(t *testing.T) {
	auth, err := identity.New(f.db, identity.Config{Mailer: identity.MailpitCodeMailer(), IPSendsPerHour: 10, IPVerificationsPerHour: 10})
	if err != nil {
		t.Fatal("could not initialize fixture identity service")
	}
	router := gin.New()
	// This fixture has its own proof key and deliberately unavailable journal.
	deletion.New(f.db, nil, cases.Revocations, cases.ErasureJobs, notifications.CaseErasureInbox, staff.ErasureGrants, media.Erasure, identity.ErasureStatus, cases.ErasureAccess, messaging.ErasureHistory, media.ErasureCleanupTracking(), cases.ErasureObservationDelete(), cases.ErasureOutboxDelete(), cases.ErasureSenderOutboxDelete()).Register(router.Group(""), deletion.Proofs{Start: auth.StartDeletion, Bind: auth.Deletion})
	server := httptest.NewServer(router)
	defer server.Close()

	email := demoEmail(t)
	f.exec(t, "INSERT INTO identity_accounts(email,locale) VALUES ($1,'en')", email)
	ch := assertChallenge(t, f.request("POST", server.URL+webChallengePath,
		map[string]string{"email": email, "locale": "en"}, nil))
	code := f.mailCode(t, mailURL+"/search?query="+url.QueryEscape("to:"+email), nil)
	confirm := map[string]any{"challenge_id": ch.ID, "code": code, "confirm": true}
	wantError(t, f.request("POST", server.URL+webConfirmationPath, confirm, nil), 503, "PROVIDER_UNAVAILABLE")

	var preserved bool
	err = f.db.QueryRow(f.ctx, `SELECT a.status='active' AND c.consumed_at IS NULL
		AND NOT EXISTS (SELECT FROM deletion_jobs j WHERE j.account_id=a.id)
		FROM identity_challenges c JOIN identity_accounts a ON c.deletion_account_id=a.id
		WHERE c.id=$1`, ch.ID).Scan(&preserved)
	if err != nil || !preserved {
		t.Fatal("failed deletion changed the account, consumed the proof, or queued cleanup")
	}
}
