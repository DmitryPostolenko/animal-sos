package integration

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPublicDeletionOrigin(t *testing.T) {
	mode := os.Getenv("ASOS_PUBLIC_DELETION")
	switch mode {
	case "":
		t.Skip("requires the isolated Compose deletion origin, API, PostGIS and Mailpit")
	case "1", "no-mail", "disconnected":
	default:
		t.Fatal("unknown public deletion test mode")
	}
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil || os.Getenv("APP_ENV") != "dev" || cfg.ConnConfig.Host != "postgres" {
		t.Fatal("public deletion test requires the development Compose database")
	}
	db, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal("could not configure the local database connection")
	}
	defer db.Close()
	client := &http.Client{
		Transport: &http.Transport{},
		Timeout:   10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	defer client.CloseIdleConnections()
	f := fixture{ctx: t.Context(), client: client, db: db}

	// Only the fixture setup and access probes use the internal API. The web
	// flow has no cookie jar, bearer token or redirect to another origin.
	const origin = "http://proxy:8083"
	post := func(path string, body any) response {
		return f.request(http.MethodPost, origin+"/api/v1"+path, body,
			http.Header{"Origin": {origin}, "Accept": {"application/json"}})
	}
	email := demoEmail(t)
	search := mailURL + "/search?query=" + url.QueryEscape("to:"+email)
	start := func() response {
		return post(webChallengePath, map[string]string{"email": email, "locale": "en"})
	}
	requireActive := func(id string) {
		t.Helper()
		var active bool
		err := db.QueryRow(f.ctx, `SELECT EXISTS (SELECT FROM public.identity_accounts WHERE id=$1 AND status='active')
			AND NOT EXISTS (SELECT FROM public.deletion_jobs WHERE account_id=$1)
			AND NOT EXISTS (SELECT FROM public.privacy_journal_entries WHERE kind='delete_account' AND target_id=$1)`, id).Scan(&active)
		if err != nil || !active {
			t.Fatal("unconfirmed request changed account access or started deletion")
		}
	}

	if mode != "1" {
		// Sign-in also depends on email. Seed an existing synthetic account.
		id := newID(t)
		f.exec(t, "INSERT INTO public.identity_accounts(id,email,locale) VALUES ($1,$2,'en')", id, email)
		wantError(t, start(), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		var want int
		if mode == "disconnected" {
			// A send may have reached the recipient before the SMTP failure.
			// Retain the reservation and suppress an immediate resend.
			want = 1
			wantError(t, start(), http.StatusTooManyRequests, "RATE_LIMITED")
		} else if len(f.mailMessages(t, search)) != 0 {
			t.Fatal("disabled email delivery did not leave the mailbox empty")
		}
		requireActive(id)
		var count int
		err := db.QueryRow(f.ctx, "SELECT count(*) FROM public.identity_challenges WHERE email=$1", email).Scan(&count)
		if err != nil || count != want {
			t.Fatal("unexpected challenge count after email failure")
		}
		help := f.request(http.MethodGet, origin+"/deletion-help", nil, nil)
		help.want(t, http.StatusOK)
		if len(bytes.TrimSpace(help.body)) == 0 {
			t.Fatal("deletion help was empty during a mail outage")
		}
		return
	}

	settings := decode[struct {
		Terms   string `json:"terms_version"`
		Privacy string `json:"privacy_version"`
	}](t, f.api(http.MethodGet, "/config", nil, "", ""), http.StatusOK)
	f.terms, f.privacy = settings.Terms, settings.Privacy
	owner := f.signIn(t, email, "")
	account := decode[profile](t, f.api(http.MethodGet, "/me", nil, owner.Access, ""), http.StatusOK)
	previous := map[string]bool{}
	for _, message := range f.mailMessages(t, search) {
		previous[message.ID] = true
	}
	r := start()
	ch := assertChallenge(t, r)
	if len(decode[map[string]json.RawMessage](t, r, http.StatusAccepted)) != 3 {
		t.Fatal("public deletion challenge exposed extra fields")
	}
	code := f.mailCode(t, search, previous)
	confirm := func(consent bool) response {
		return post(webConfirmationPath, map[string]any{"challenge_id": ch.ID, "code": code, "confirm": consent})
	}
	wantError(t, confirm(false), http.StatusBadRequest, "VALIDATION_FAILED")
	requireActive(account.ID)
	f.api(http.MethodGet, "/me", nil, owner.Access, "").want(t, http.StatusOK)

	accepted := confirm(true)
	assertDeletionReceipt(t, accepted)
	receipt := decode[struct {
		ID        string    `json:"id"`
		Requested time.Time `json:"requested_at"`
		Due       time.Time `json:"cleanup_due_at"`
	}](t, accepted, http.StatusAccepted)
	wantError(t, confirm(true), http.StatusUnauthorized, "AUTH_CHALLENGE_INVALID")
	wantError(t, f.api(http.MethodGet, "/me", nil, owner.Access, ""), http.StatusUnauthorized, "AUTH_REQUIRED")
	wantError(t, f.refresh(owner.Refresh, newID(t)), http.StatusUnauthorized, "REFRESH_INVALID")
	var recorded bool
	err = db.QueryRow(f.ctx, `SELECT EXISTS (
		SELECT FROM public.deletion_jobs j
		JOIN public.privacy_journal_entries p ON p.job_id=j.id AND p.kind='delete_account' AND p.target_id=j.account_id
		JOIN public.identity_accounts a ON a.id=j.account_id AND a.status='deletion_pending'
		WHERE j.account_id=$1 AND j.id=$2 AND j.requested_at=$3 AND j.cleanup_due_at=$4
	)`, account.ID, receipt.ID, receipt.Requested, receipt.Due).Scan(&recorded)
	if err != nil || !recorded {
		t.Fatal("public deletion receipt did not match the pending account, job and journal")
	}
}
