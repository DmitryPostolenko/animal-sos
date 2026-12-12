package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	apiURL  = "http://api:8080/api/v1"
	mailURL = "http://mailpit:8025/api/v1"
)

type response struct {
	status int
	header http.Header
	body   []byte
	err    error
}

type challenge struct {
	ID     string    `json:"challenge_id"`
	Expiry time.Time `json:"expires_at"`
	Resend time.Time `json:"resend_after"`
}

type session struct {
	Access        string    `json:"access_token"`
	AccessExpiry  time.Time `json:"access_expires_at"`
	Refresh       string    `json:"refresh_token"`
	RefreshExpiry time.Time `json:"refresh_expires_at"`
}

type profile struct {
	ID          string   `json:"id"`
	DisplayName *string  `json:"display_name"`
	Locale      string   `json:"locale"`
	Status      string   `json:"status"`
	Roles       []string `json:"roles"`
}

type fixture struct {
	ctx     context.Context
	client  *http.Client
	db      *pgxpool.Pool
	terms   string
	privacy string
}

func TestMobileAuthIntegration(t *testing.T) {
	if os.Getenv("MOBILE_AUTH_INTEGRATION") != "1" {
		t.Skip("requires the isolated Compose API, PostgreSQL and Mailpit services")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal("could not configure the local database connection")
	}
	defer db.Close()
	if err := db.Ping(ctx); err != nil {
		t.Fatal("could not reach the local database")
	}
	f := fixture{ctx: ctx, client: &http.Client{Timeout: 8 * time.Second}, db: db}
	settings := decode[map[string]json.RawMessage](t, f.api(http.MethodGet, "/config", nil, "", ""), 200)
	if json.Unmarshal(settings["terms_version"], &f.terms) != nil ||
		json.Unmarshal(settings["privacy_version"], &f.privacy) != nil ||
		f.terms != "demo-terms-v1" || f.privacy != "demo-privacy-v1" ||
		string(settings["service_mode"]) != "\"read_only\"" {
		t.Fatal("public config did not return the current development policy")
	}
	if os.Getenv("ASOS_SHARED_SIGNIN") == "1" {
		t.Run("shared ingress enforces the standard group allowance including resends", f.testSharedSignIn)
	}
	t.Run("Mailpit sign-in, neutral challenge, policy and profile", f.testSignIn)
	t.Run("a signed-in user renews current policy versions without changing sessions", f.testPolicyRenewal)
	t.Run("resend invalidates the prior code and stops at the address limit", f.testResend)
	t.Run("expiry, attempt limit and one-time consumption", f.testInvalidChallenges)
	t.Run("access and refresh expiration", f.testSessionExpiry)
	t.Run("concurrent refresh, safe replay and family reuse", f.testRefresh)
	t.Run("logout and suspension revoke sessions and device bindings", f.testRevocation)
}

func (f fixture) testPolicyRenewal(t *testing.T) {
	session := f.signIn(t, demoEmail(t), "")
	account := decode[profile](t, f.api(http.MethodGet, "/me", nil, session.Access, ""), 200)
	// Retain the signed-in session while making the synthetic account require new approval.
	if _, err := f.db.Exec(f.ctx, "DELETE FROM identity_document_acceptances WHERE account_id = $1", account.ID); err != nil {
		t.Fatal("could not prepare the policy renewal fixture")
	}
	const path = "/me/policy-acceptance"
	submit := func(access string, body map[string]string) response {
		return f.api(http.MethodPost, path, body, access, "")
	}
	current := map[string]string{"terms_version": f.terms, "privacy_version": f.privacy}
	stale := map[string]string{"terms_version": "old-terms", "privacy_version": f.privacy}
	unknown := map[string]string{"terms_version": f.terms, "privacy_version": f.privacy, "account_id": account.ID}
	wantError(t, submit("", current), 401, "AUTH_REQUIRED")
	wantError(t, submit(session.Access, stale), 409, "DOCUMENT_VERSION_CONFLICT")
	wantError(t, submit(session.Access, unknown), 400, "VALIDATION_FAILED")
	var count int
	checkCount := func(want int) {
		t.Helper()
		if err := f.db.QueryRow(f.ctx, "SELECT count(*) FROM identity_document_acceptances WHERE account_id = $1", account.ID).Scan(&count); err != nil || count != want {
			t.Fatalf("expected %d policy acceptance records for the current account", want)
		}
	}
	checkCount(0)
	for range 2 {
		result := submit(session.Access, current)
		result.want(t, 204)
		if result.header.Get("Cache-Control") != "private, no-store" {
			t.Fatal("acceptance response can be cached")
		}
	}
	checkCount(1)
	f.api(http.MethodGet, "/me", nil, session.Access, "").want(t, 200)
}

func (f fixture) testSignIn(t *testing.T) {
	email := demoEmail(t)
	first, code := f.newChallenge(t, email, "")
	var stored []byte
	if err := f.db.QueryRow(f.ctx, "SELECT code_digest FROM identity_challenges WHERE id = $1", first.ID).Scan(&stored); err != nil {
		t.Fatal("challenge was not persisted")
	}
	plainHash := sha256.Sum256([]byte(code))
	if len(stored) != 32 || bytes.Equal(stored, plainHash[:]) {
		t.Fatal("invalid or unkeyed code digest")
	}

	stale := f.verifyBody(first.ID, code, "")
	stale["terms_version"] = "demo-obsolete"
	wantError(t, f.api(http.MethodPost, "/auth/email/verify", stale, "", ""), 409, "DOCUMENT_VERSION_CONFLICT")
	creds := decode[session](t, f.verify(first.ID, code, ""), 200)
	profileResponse := f.api(http.MethodGet, "/me", nil, creds.Access, "")
	own := decode[profile](t, profileResponse, 200)
	if own.ID == "" || own.Locale != "en" || own.Status != "active" || len(own.Roles) != 1 ||
		own.Roles[0] != "user" || bytes.Contains(profileResponse.body, []byte(email)) {
		t.Fatal("unexpected default profile, privileges or private email field")
	}
	var accepted bool
	err := f.db.QueryRow(f.ctx, "SELECT EXISTS (SELECT FROM identity_document_acceptances WHERE account_id = $1 AND terms_version = $2 AND privacy_version = $3)",
		own.ID, f.terms, f.privacy).Scan(&accepted)
	if err != nil || !accepted {
		t.Fatal("current document versions were not recorded")
	}

	updated := decode[profile](t, f.api(http.MethodPatch, "/me", map[string]string{
		"display_name": "DEMO Reporter", "locale": "bg",
	}, creds.Access, ""), 200)
	if updated.DisplayName == nil || *updated.DisplayName != "DEMO Reporter" || updated.Locale != "bg" {
		t.Fatal("editable profile fields did not persist")
	}
	for _, body := range []string{
		"{\"display_name\":\"DEMO Changed\",\"roles\":[\"responder\"]}",
		"{\"verification_status\":\"approved\"}", "{\"display_name\":null}",
		"{\"locale\":\"en\",\"locale\":\"bg\"}", "{\"Locale\":\"en\"}",
	} {
		wantError(t, f.api(http.MethodPatch, "/me", json.RawMessage(body), creds.Access, ""), 400, "VALIDATION_FAILED")
	}
	after := decode[profile](t, f.api(http.MethodGet, "/me", nil, creds.Access, ""), 200)
	if after.DisplayName == nil || *after.DisplayName != "DEMO Reporter" || after.Locale != "bg" ||
		len(after.Roles) != 1 || after.Roles[0] != "user" {
		t.Fatal("an invalid profile update changed stored fields")
	}

	f.ageChallenge(t, first.ID, "-61 seconds")
	for _, address := range []string{email, demoEmail(t)} {
		reply := f.requestChallenge(address, "")
		assertChallenge(t, reply)
		fields := decode[map[string]json.RawMessage](t, reply, 202)
		if len(fields) != 3 {
			t.Fatal("challenge response is not the neutral three-field shape")
		}
	}
	wantError(t, f.verify(first.ID, code, ""), 401, "AUTH_CHALLENGE_INVALID")
}

// This probe runs first on a disposable stack, before the larger fixture limits.
func (f fixture) testSharedSignIn(t *testing.T) {
	var empty bool
	if err := f.db.QueryRow(f.ctx, "SELECT NOT EXISTS (SELECT 1 FROM identity_rate_events)").Scan(&empty); err != nil || !empty {
		t.Fatal("shared sign-in probe needs an unused rate ledger")
	}
	email := demoEmail(t)
	first := assertChallenge(t, f.requestChallenge(email, ""))
	f.ageChallenge(t, first.ID, "-61 seconds")
	resent := assertChallenge(t, f.requestChallenge(email, ""))
	for range 28 {
		assertChallenge(t, f.requestChallenge(demoEmail(t), ""))
	}
	limited := f.requestChallenge(demoEmail(t), "")
	wantError(t, limited, http.StatusTooManyRequests, "RATE_LIMITED")
	if seconds, err := strconv.Atoi(limited.header.Get("Retry-After")); err != nil || seconds < 1 || seconds > 3600 {
		t.Fatal("group limit must communicate the remaining wait")
	}
	// Age just this synthetic client address. Keep the email-specific limits.
	f.exec(t, `UPDATE identity_rate_events SET created_at=created_at-interval '61 minutes'
		WHERE scope_key IN (SELECT r.scope_key FROM identity_rate_events r JOIN identity_challenges c
			ON r.created_at=c.created_at AND r.scope_key<>c.email_key WHERE c.id=$1)`, resent.ID)
	assertChallenge(t, f.requestChallenge(demoEmail(t), ""))
	wantError(t, f.requestChallenge(email, ""), http.StatusTooManyRequests, "RATE_LIMITED")
}

func (f fixture) testResend(t *testing.T) {
	email := demoEmail(t)
	first, code := f.newChallenge(t, email, newID(t))
	limited := f.requestChallenge(email, "")
	wantError(t, limited, 429, "RATE_LIMITED")
	if seconds, err := strconv.Atoi(limited.header.Get("Retry-After")); err != nil || seconds < 1 {
		t.Fatal("resend limit lacked a positive Retry-After")
	}
	f.ageChallenge(t, first.ID, "-61 seconds")
	current := assertChallenge(t, f.requestChallenge(email, ""))
	if current.ID == first.ID {
		t.Fatal("resend retained the old challenge ID")
	}
	wantError(t, f.verify(first.ID, code, ""), 401, "AUTH_CHALLENGE_INVALID")
	for range 3 {
		f.ageChallenge(t, current.ID, "-61 seconds")
		current = assertChallenge(t, f.requestChallenge(email, ""))
	}
	f.ageChallenge(t, current.ID, "-61 seconds")
	wantError(t, f.requestChallenge(email, ""), 429, "RATE_LIMITED")
}

func (f fixture) testInvalidChallenges(t *testing.T) {
	expired, code := f.newChallenge(t, demoEmail(t), "")
	f.ageChallenge(t, expired.ID, "-11 minutes")
	wantError(t, f.verify(expired.ID, code, ""), 401, "AUTH_CHALLENGE_INVALID")

	exhausted, real := f.newChallenge(t, demoEmail(t), "")
	wrong := "000000"
	if wrong == real {
		wrong = "111111"
	}
	for range 5 {
		wantError(t, f.verify(exhausted.ID, wrong, ""), 401, "AUTH_CHALLENGE_INVALID")
	}
	wantError(t, f.verify(exhausted.ID, real, ""), 401, "AUTH_CHALLENGE_INVALID")
	wantError(t, f.verify(newID(t), real, ""), 401, "AUTH_CHALLENGE_INVALID")

	ch, code := f.newChallenge(t, demoEmail(t), "")
	a, b := race(func() response { return f.verify(ch.ID, code, "") })
	if a.status != 200 {
		a, b = b, a
	}
	decode[session](t, a, 200)
	wantError(t, b, 401, "AUTH_CHALLENGE_INVALID")
}

func (f fixture) testSessionExpiry(t *testing.T) {
	creds := f.signIn(t, demoEmail(t), "")
	const expiryGap = 30*24*time.Hour - 15*time.Minute
	if len(creds.Access) < 43 || len(creds.Refresh) < 43 || creds.RefreshExpiry.Sub(creds.AccessExpiry) != expiryGap {
		t.Fatal("incorrect session token lengths or lifetimes")
	}
	accessDigest := sha256.Sum256([]byte(creds.Access))
	f.exec(t, "UPDATE identity_sessions SET access_expires_at = statement_timestamp() - interval '2 seconds' WHERE access_digest = $1", accessDigest[:])
	f.api(http.MethodGet, "/me", nil, creds.Access, "").want(t, 401)
	current := decode[session](t, f.refresh(creds.Refresh, newID(t)), 200)
	f.api(http.MethodGet, "/me", nil, current.Access, "").want(t, 200)
	refreshDigest := sha256.Sum256([]byte(current.Refresh))
	f.exec(t, "UPDATE identity_sessions SET access_expires_at = statement_timestamp() - interval '2 seconds', refresh_expires_at = statement_timestamp() - interval '1 second' WHERE refresh_digest = $1", refreshDigest[:])
	wantError(t, f.refresh(current.Refresh, newID(t)), 401, "REFRESH_INVALID")
}

func (f fixture) testRefresh(t *testing.T) {
	email := demoEmail(t)
	original := f.signIn(t, email, "")
	key := newID(t)
	a, b := race(func() response { return f.refresh(original.Refresh, key) })
	child, retry := decode[session](t, a, 200), decode[session](t, b, 200)
	if child != retry || child.Refresh == original.Refresh || child.Access == original.Access {
		t.Fatal("concurrent refresh did not return the same replacement pair and expiries")
	}
	wantError(t, f.refresh(child.Refresh, key), 409, "IDEMPOTENCY_KEY_REUSED")

	nextKey := newID(t)
	next := decode[session](t, f.refresh(child.Refresh, nextKey), 200)
	wantError(t, f.refresh(original.Refresh, key), 401, "REFRESH_INVALID")
	if reply := decode[session](t, f.refresh(child.Refresh, nextKey), 200); reply != next {
		t.Fatal("retry of a previous rotation invalidated the current pair")
	}
	f.exec(t, "UPDATE identity_refresh_replays SET expires_at = statement_timestamp() - interval '1 second' WHERE family_id IN (SELECT family.id FROM identity_families family JOIN identity_accounts account ON account.id = family.account_id WHERE account.email = $1)", email)
	wantError(t, f.refresh(child.Refresh, nextKey), 401, "REFRESH_INVALID")
	f.api(http.MethodGet, "/me", nil, next.Access, "").want(t, 200)
	wantError(t, f.refresh(original.Refresh, newID(t)), 401, "REFRESH_INVALID")
	f.api(http.MethodGet, "/me", nil, next.Access, "").want(t, 401)
	wantError(t, f.refresh(next.Refresh, newID(t)), 401, "REFRESH_INVALID")
}

func (f fixture) testRevocation(t *testing.T) {
	email := demoEmail(t)
	device := newID(t)
	ch, code := f.newChallenge(t, email, device)
	first := decode[session](t, f.verify(ch.ID, code, device), 200)
	me := decode[profile](t, f.api(http.MethodGet, "/me", nil, first.Access, ""), 200)
	f.ageChallenge(t, ch.ID, "-61 seconds")
	secondDevice := newID(t)
	secondChallenge, secondCode := f.newChallenge(t, email, secondDevice)
	second := decode[session](t, f.verify(secondChallenge.ID, secondCode, secondDevice), 200)
	if other := decode[profile](t, f.api(http.MethodGet, "/me", nil, second.Access, ""), 200); other.ID != me.ID {
		t.Fatal("the same email did not restore the original account")
	}
	f.api(http.MethodPost, "/auth/logout", nil, first.Access, "").want(t, 204)
	f.api(http.MethodGet, "/me", nil, first.Access, "").want(t, 401)
	f.api(http.MethodGet, "/me", nil, second.Access, "").want(t, 200)
	wantError(t, f.refresh(first.Refresh, newID(t)), 401, "REFRESH_INVALID")
	f.checkBindings(t, me.ID, 1)
	f.ageChallenge(t, secondChallenge.ID, "-61 seconds")
	thirdDevice := newID(t)
	thirdChallenge, thirdCode := f.newChallenge(t, email, thirdDevice)
	third := decode[session](t, f.verify(thirdChallenge.ID, thirdCode, thirdDevice), 200)
	f.checkBindings(t, me.ID, 2)
	f.api(http.MethodPost, "/auth/logout-all", nil, second.Access, "").want(t, 204)
	f.api(http.MethodGet, "/me", nil, second.Access, "").want(t, 401)
	wantError(t, f.refresh(second.Refresh, newID(t)), 401, "REFRESH_INVALID")
	f.api(http.MethodGet, "/me", nil, third.Access, "").want(t, 401)
	wantError(t, f.refresh(third.Refresh, newID(t)), 401, "REFRESH_INVALID")
	f.checkBindings(t, me.ID, 0)

	f.ageChallenge(t, thirdChallenge.ID, "-61 seconds")
	fourthDevice := newID(t)
	fourthChallenge, fourthCode := f.newChallenge(t, email, fourthDevice)
	fourth := decode[session](t, f.verify(fourthChallenge.ID, fourthCode, fourthDevice), 200)
	key := newID(t)
	active := decode[session](t, f.refresh(fourth.Refresh, key), 200)
	f.exec(t, "UPDATE identity_accounts SET status = 'suspended' WHERE id = $1", me.ID)
	f.api(http.MethodGet, "/me", nil, active.Access, "").want(t, 401)
	wantError(t, f.refresh(fourth.Refresh, key), 401, "REFRESH_INVALID")
	wantError(t, f.refresh(active.Refresh, newID(t)), 401, "REFRESH_INVALID")
	f.checkBindings(t, me.ID, 0)
	f.ageChallenge(t, fourthChallenge.ID, "-61 seconds")
	suspendedChallenge, suspendedCode := f.newChallenge(t, email, newID(t))
	wantError(t, f.verify(suspendedChallenge.ID, suspendedCode, ""), 401, "AUTH_CHALLENGE_INVALID")
	f.exec(t, "UPDATE identity_accounts SET status = 'active' WHERE id = $1", me.ID)
	f.api(http.MethodGet, "/me", nil, active.Access, "").want(t, 401)
	wantError(t, f.refresh(active.Refresh, newID(t)), 401, "REFRESH_INVALID")
}

func (f fixture) checkBindings(t *testing.T, account string, want int) {
	t.Helper()
	var bound int
	if err := f.db.QueryRow(f.ctx, "SELECT count(*) FROM identity_families WHERE account_id = $1 AND device_id IS NOT NULL", account).Scan(&bound); err != nil || bound != want {
		t.Fatalf("expected %d active device bindings", want)
	}
}

func (f fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if tag, err := f.db.Exec(f.ctx, sql, args...); err != nil || tag.RowsAffected() == 0 {
		t.Fatal("could not update the synthetic database fixture")
	}
}

func (f fixture) ageChallenge(t *testing.T, id, offset string) {
	t.Helper()
	f.exec(t, `
		WITH aged_reservation AS (
		    UPDATE identity_rate_events AS event
		    SET created_at = statement_timestamp() + $2::interval
		    FROM identity_challenges AS challenge
		    WHERE challenge.id = $1 AND challenge.email_key = event.scope_key
		      AND challenge.created_at = event.created_at
		)
		UPDATE identity_challenges SET
		    created_at = statement_timestamp() + $2::interval,
		    resend_after = statement_timestamp() + $2::interval + interval '1 minute',
		    expires_at = statement_timestamp() + $2::interval + interval '10 minutes'
		WHERE id = $1`, id, offset)
}

func (f fixture) api(method, path string, value any, access, key string) response {
	headers := http.Header{}
	if access != "" {
		headers.Set("Authorization", "Bearer "+access)
	}
	if key != "" {
		headers.Set("Idempotency-Key", key)
	}
	return f.request(method, apiURL+path, value, headers)
}

func (f fixture) request(method, endpoint string, value any, headers http.Header) response {
	var body io.Reader
	if value != nil {
		data, err := json.Marshal(value)
		if err != nil {
			return response{err: err}
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(f.ctx, method, endpoint, body)
	if err != nil {
		return response{err: err}
	}
	if headers != nil {
		req.Header = headers
	}
	if value != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := f.client.Do(req)
	if err != nil {
		return response{err: err}
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return response{status: res.StatusCode, header: res.Header, body: data, err: err}
}

func (f fixture) requestChallenge(email, device string) response {
	headers := http.Header{}
	if device != "" {
		headers.Set("X-Device-ID", device)
	}
	return f.request(http.MethodPost, apiURL+"/auth/email/challenge", map[string]string{"email": email, "locale": "en"}, headers)
}

func (f fixture) verifyBody(id, code, device string) map[string]string {
	body := map[string]string{"challenge_id": id, "code": code, "terms_version": f.terms, "privacy_version": f.privacy}
	if device != "" {
		body["device_id"] = device
	}
	return body
}

func (f fixture) verify(id, code, device string) response {
	return f.api(http.MethodPost, "/auth/email/verify", f.verifyBody(id, code, device), "", "")
}

func (f fixture) refresh(token, key string) response {
	return f.api(http.MethodPost, "/auth/refresh", map[string]string{"refresh_token": token}, "", key)
}

func (f fixture) newChallenge(t *testing.T, email, device string) (challenge, string) {
	t.Helper()
	search := mailURL + "/search?query=" + url.QueryEscape("to:"+email)
	previous := map[string]bool{}
	for _, message := range f.mailMessages(t, search) {
		previous[message.ID] = true
	}
	ch := assertChallenge(t, f.requestChallenge(email, device))
	return ch, f.mailCode(t, search, previous)
}

func (f fixture) signIn(t *testing.T, email, device string) session {
	t.Helper()
	ch, code := f.newChallenge(t, email, device)
	return decode[session](t, f.verify(ch.ID, code, device), 200)
}

var mailCodePattern = regexp.MustCompile(`\b[0-9]{6}\b`)

type mailSummary struct{ ID string }

func (f fixture) mailMessages(t *testing.T, search string) []mailSummary {
	t.Helper()
	return decode[struct{ Messages []mailSummary }](t, f.request(http.MethodGet, search, nil, nil), 200).Messages
}

func (f fixture) mailCode(t *testing.T, search string, previous map[string]bool) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for _, summary := range f.mailMessages(t, search) {
			if previous[summary.ID] {
				continue
			}
			message := decode[struct{ Text string }](t,
				f.request(http.MethodGet, mailURL+"/message/"+url.PathEscape(summary.ID), nil, nil), 200)
			code := mailCodePattern.FindString(message.Text)
			if code == "" {
				t.Fatal("Mailpit message did not contain the sign-in code")
			}
			return code
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("Mailpit did not receive the sign-in message")
	return ""
}

func (r response) want(t *testing.T, status int) {
	t.Helper()
	if r.err != nil {
		t.Fatal("local HTTP transport failed")
	}
	if r.status != status {
		var envelope struct{ Error struct{ Code string } }
		_ = json.Unmarshal(r.body, &envelope)
		t.Fatalf("wanted HTTP %d, received %d (%s)", status, r.status, envelope.Error.Code)
	}
}

func decode[T any](t *testing.T, r response, status int) T {
	t.Helper()
	r.want(t, status)
	var result T
	if json.Unmarshal(r.body, &result) != nil {
		t.Fatal("unexpected JSON response")
	}
	return result
}

func wantError(t *testing.T, r response, status int, code string) {
	t.Helper()
	errorReply := decode[struct{ Error struct{ Code string } }](t, r, status)
	if errorReply.Error.Code != code {
		t.Fatalf("wanted error code %s, received %s", code, errorReply.Error.Code)
	}
	if !strings.Contains(r.header.Get("Cache-Control"), "no-store") {
		t.Fatal("identity error was cacheable")
	}
}

func assertChallenge(t *testing.T, r response) challenge {
	t.Helper()
	ch := decode[challenge](t, r, 202)
	if ch.ID == "" || ch.Expiry.Sub(ch.Resend) != 9*time.Minute ||
		!strings.Contains(r.header.Get("Cache-Control"), "no-store") {
		t.Fatal("challenge is missing its identifier, lifetimes or no-store policy")
	}
	return ch
}

func race(call func() response) (response, response) {
	start, replies := make(chan struct{}), make(chan response, 2)
	for range 2 {
		go func() {
			<-start
			replies <- call()
		}()
	}
	close(start)
	return <-replies, <-replies
}

func newID(t *testing.T) string {
	t.Helper()
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		t.Fatal("could not generate a synthetic ID")
	}
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
}

func demoEmail(t *testing.T) string {
	return "demo-" + newID(t) + "@example.invalid"
}
