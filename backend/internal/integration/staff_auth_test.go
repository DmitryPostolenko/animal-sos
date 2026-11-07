package integration

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	staffAPIURL        = "http://admin:8080/api/v1/admin"
	staffPendingCookie = "__Host-asos-staff-pending"
	staffSessionCookie = "__Host-asos-staff-session"
)

type staffAuthFixture struct {
	fixture
	origin string
}

type staffCredentials struct {
	cookie *http.Cookie
	csrf   string
}

type staffMFASetup struct {
	Secret   string   `json:"setup_secret"`
	Recovery []string `json:"recovery_codes"`
}

type staffGrantFixture struct {
	ID       string  `json:"id"`
	UserID   string  `json:"user_id"`
	Role     string  `json:"role"`
	RegionID *string `json:"region_id"`
}

type staffSessionView struct {
	UserID  string    `json:"user_id"`
	CSRF    string    `json:"csrf_token"`
	Expires time.Time `json:"expires_at"`
	Roles   []struct {
		Role     string  `json:"role"`
		RegionID *string `json:"region_id"`
	} `json:"roles"`
}

type staffAuditFixture struct {
	Items []struct {
		ID       string  `json:"id"`
		Action   string  `json:"action"`
		RegionID *string `json:"region_id"`
		Reason   *string `json:"reason"`
		TargetID *string `json:"target_id"`
	} `json:"items"`
	Next *string `json:"next_cursor"`
}

func TestStaffAuthIntegration(t *testing.T) {
	if os.Getenv("STAFF_AUTH_INTEGRATION") != "1" {
		t.Skip("requires the isolated Compose admin, API, PostgreSQL and Mailpit services")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal("could not configure the local database connection")
	}
	defer db.Close()
	if err := db.Ping(ctx); err != nil {
		t.Fatal("could not reach the local database")
	}
	f := staffAuthFixture{
		fixture: fixture{ctx: ctx, client: &http.Client{Timeout: 8 * time.Second}, db: db},
		origin:  os.Getenv("STAFF_ADMIN_ORIGIN"),
	}
	if f.origin == "" {
		t.Fatal("STAFF_ADMIN_ORIGIN is required")
	}
	f.testStaffAuthorization(t)
}

func (f staffAuthFixture) testStaffAuthorization(t *testing.T) {
	var bootstrapped bool
	if err := f.db.QueryRow(f.ctx, "SELECT EXISTS (SELECT 1 FROM public.staff_bootstrap)").Scan(&bootstrapped); err != nil || bootstrapped {
		t.Fatal("staff integration requires a fresh dedicated Compose database")
	}
	ownerEmail, ownerID := f.staffAccount(t)
	modEmail, modID := f.staffAccount(t)
	secondEmail, secondID := f.staffAccount(t)
	outsiderEmail, outsiderID := f.staffAccount(t)

	if ok := f.runBootstrap(t, demoEmail(t), "an active account for the owner email is required"); ok {
		t.Fatal("bootstrap created an account for an unrecognized address")
	}
	if ok := f.runBootstrap(t, ownerEmail, "Initial administrator grant created."); !ok {
		t.Fatal("bootstrap did not grant the first administrator role")
	}
	if ok := f.runBootstrap(t, secondEmail, "staff bootstrap is already complete"); ok {
		t.Fatal("bootstrap was accepted twice")
	}
	var ownerGrantID string
	if err := f.db.QueryRow(f.ctx, `
		SELECT id FROM public.staff_grants WHERE account_id = $1 AND role = 'admin' AND revoked_at IS NULL`, ownerID).
		Scan(&ownerGrantID); err != nil {
		t.Fatal("bootstrap grant was not persisted")
	}

	crossOrigin := f
	crossOrigin.origin = "https://different-origin.example.invalid"
	wantError(t, crossOrigin.requestStaffChallenge(ownerEmail), 403, "CSRF_INVALID")
	outsiderChallenge, outsiderCode, outsiderPending := f.staffChallenge(t, outsiderEmail)
	outsiderBody := map[string]string{"challenge_id": outsiderChallenge.ID, "code": outsiderCode}
	wantError(t, f.staff(http.MethodPost, "/auth/email/verify", outsiderBody, outsiderPending, ""), 401, "AUTH_CHALLENGE_INVALID")

	owner, ownerFactor, oldProof := f.enrollStaff(t, ownerEmail, ownerID)
	if len(ownerFactor.Recovery) != 10 {
		t.Fatal("enrollment did not issue ten recovery codes")
	}
	wantError(t, f.staff(http.MethodPost, "/auth/step-up", map[string]string{"code": oldProof}, owner, ""), 401, "STAFF_MFA_INVALID")
	regionA, regionB := f.staffRegion(t), f.staffRegion(t)
	modPath := "/staff/" + modID + "/roles"
	grantBody := map[string]any{"role": "moderator", "region_id": regionA, "reason": "Synthetic role assignment"}
	wantError(t, f.staff(http.MethodPost, modPath, grantBody, owner, newID(t)), 403, "STAFF_STEP_UP_REQUIRED")

	fresh := staffTOTP(t, ownerFactor.Secret, time.Now().Unix()/30)
	stepReply := decode[struct {
		Expiry time.Time `json:"expires_at"`
	}](t, f.staff(http.MethodPost, "/auth/step-up", map[string]string{"code": fresh}, owner, ""), 200)
	if remaining := time.Until(stepReply.Expiry); remaining <= 0 || remaining > 5*time.Minute {
		t.Fatal("unexpected staff step-up lifetime")
	}
	wantError(t, f.staff(http.MethodPost, "/auth/step-up", map[string]string{"code": fresh}, owner, ""), 401, "STAFF_MFA_INVALID")
	wantError(t, f.staff(http.MethodPost, modPath, grantBody, staffCredentials{cookie: owner.cookie}, newID(t)), 403, "CSRF_INVALID")
	wantError(t, crossOrigin.staff(http.MethodPost, modPath, grantBody, owner, newID(t)), 403, "CSRF_INVALID")
	revokeBody := map[string]any{"confirm": true, "reason": "Synthetic role removal"}
	wantError(t, f.staff(http.MethodDelete, "/staff/"+ownerID+"/roles/"+ownerGrantID, revokeBody, owner, newID(t)), 409, "LAST_ACTIVE_ADMIN")

	grantKey := newID(t)
	first, second := race(func() response {
		return f.staff(http.MethodPost, modPath, grantBody, owner, grantKey)
	})
	modGrant := decode[staffGrantFixture](t, first, 201)
	replay := decode[staffGrantFixture](t, second, 201)
	if modGrant.ID == "" || modGrant.ID != replay.ID || modGrant.UserID != modID || modGrant.Role != "moderator" ||
		modGrant.RegionID == nil || *modGrant.RegionID != regionA {
		t.Fatal("role grant replay did not return the original scoped grant")
	}
	changedBody := map[string]any{"role": "moderator", "region_id": regionA, "reason": "Changed synthetic reason"}
	wantError(t, f.staff(http.MethodPost, modPath, changedBody, owner, grantKey), 409, "IDEMPOTENCY_KEY_REUSED")
	decode[staffGrantFixture](t, f.staff(http.MethodPost, "/staff/"+secondID+"/roles", grantBody, owner, newID(t)), 201)
	// A valid 500-code-point reason may take more than 4 KiB on the wire.
	otherBody := json.RawMessage(fmt.Sprintf(`{"role":"moderator","region_id":%q,"reason":"%s"}`, regionB, strings.Repeat(`\ud83d\udc3e`, 500)))
	decode[staffGrantFixture](t, f.staff(http.MethodPost, "/staff/"+outsiderID+"/roles", otherBody, owner, newID(t)), 201)
	wantError(t, f.staff(http.MethodDelete, "/staff/"+secondID+"/roles/"+modGrant.ID, revokeBody, owner, newID(t)), 404, "NOT_FOUND")

	moderator, moderatorFactor, _ := f.enrollStaff(t, modEmail, modID)
	secondModerator, _, _ := f.enrollStaff(t, secondEmail, secondID)
	wantError(t, f.staff(http.MethodPost, modPath, grantBody, moderator, newID(t)), 403, "ACCESS_DENIED")
	wantError(t, f.staff(http.MethodGet, "/audit?region_id="+regionB, nil, moderator, ""), 403, "ACCESS_DENIED")
	wantError(t, f.staff(http.MethodPost, modPath, grantBody, staffCredentials{
		cookie: owner.cookie, csrf: moderator.csrf,
	}, newID(t)), 403, "CSRF_INVALID")

	path := "/audit?action=grant_role&limit=1"
	page := decode[staffAuditFixture](t, f.staff(http.MethodGet, path, nil, moderator, ""), 200)
	assertRegionalGrantPage(t, page, regionA)
	if page.Next == nil {
		t.Fatal("regional audit pagination omitted a cursor")
	}
	nextPath := path + "&cursor=" + url.QueryEscape(*page.Next)
	next := decode[staffAuditFixture](t, f.staff(http.MethodGet, nextPath, nil, moderator, ""), 200)
	assertRegionalGrantPage(t, next, regionA)
	if page.Items[0].ID == next.Items[0].ID || next.Next != nil {
		t.Fatal("regional audit pagination repeated a row or exposed more regions")
	}
	wantError(t, f.staff(http.MethodGet, nextPath, nil, secondModerator, ""), 400, "VALIDATION_FAILED")
	wantError(t, f.staff(http.MethodGet, nextPath+"&target_type=staff_grant", nil, moderator, ""), 400, "VALIDATION_FAILED")
	f.assertSafeAudit(t, owner, ownerEmail, ownerFactor, grantBody["reason"].(string), ownerGrantID, regionB)

	// Recovery succeeds once for an already-enrolled staff account.
	f.testStaffRecovery(t, modEmail, moderatorFactor.Recovery[0])
	revokePath := modPath + "/" + modGrant.ID
	revokeKey := newID(t)
	f.staff(http.MethodDelete, revokePath, revokeBody, owner, revokeKey).want(t, 204)
	f.staff(http.MethodDelete, revokePath, revokeBody, owner, revokeKey).want(t, 204)
	wantError(t, f.staff(http.MethodGet, "/me", nil, moderator, ""), 401, "AUTH_REQUIRED")
	wantError(t, f.staff(http.MethodPost, modPath, grantBody, owner, grantKey), 404, "NOT_FOUND")
	decode[staffGrantFixture](t, f.staff(http.MethodPost, modPath, grantBody, owner, newID(t)), 201)
	wantError(t, f.staff(http.MethodGet, "/me", nil, moderator, ""), 401, "AUTH_REQUIRED")

	f.exec(t, "UPDATE public.identity_accounts SET status = 'suspended' WHERE id = $1", secondID)
	wantError(t, f.staff(http.MethodGet, "/me", nil, secondModerator, ""), 401, "AUTH_REQUIRED")
	f.exec(t, "UPDATE public.identity_accounts SET status = 'active' WHERE id = $1", secondID)
	wantError(t, f.staff(http.MethodGet, "/me", nil, secondModerator, ""), 401, "AUTH_REQUIRED")
	ownerDigest := sha256.Sum256([]byte(owner.cookie.Value))
	f.exec(t, "UPDATE public.staff_sessions SET step_up_until = statement_timestamp() - interval '1 second' WHERE token_digest = $1", ownerDigest[:])
	wantError(t, f.staff(http.MethodPost, modPath, grantBody, owner, newID(t)), 403, "STAFF_STEP_UP_REQUIRED")

	logout := f.staff(http.MethodPost, "/auth/logout", nil, owner, "")
	logout.want(t, 204)
	cleared := staffCookie(t, logout, staffSessionCookie)
	if cleared.MaxAge >= 0 || cleared.Value != "" {
		t.Fatal("staff logout did not expire the session cookie")
	}
	wantError(t, f.staff(http.MethodGet, "/me", nil, owner, ""), 401, "AUTH_REQUIRED")
}

func (f staffAuthFixture) staff(method, path string, body any, credentials staffCredentials, key string) response {
	headers := http.Header{}
	if method != http.MethodGet {
		headers.Set("Origin", f.origin)
	}
	if credentials.cookie != nil {
		headers.Set("Cookie", credentials.cookie.Name+"="+credentials.cookie.Value)
	}
	if credentials.csrf != "" {
		headers.Set("X-CSRF-Token", credentials.csrf)
	}
	if key != "" {
		headers.Set("Idempotency-Key", key)
	}
	return f.request(method, staffAPIURL+path, body, headers)
}

func (f staffAuthFixture) requestStaffChallenge(email string) response {
	return f.staff(http.MethodPost, "/auth/email/challenge", map[string]string{"email": email, "locale": "en"}, staffCredentials{}, "")
}

func (f staffAuthFixture) staffChallenge(t *testing.T, email string) (challenge, string, staffCredentials) {
	t.Helper()
	search := mailURL + "/search?query=" + url.QueryEscape("to:"+email)
	previous := map[string]bool{}
	for _, message := range f.mailMessages(t, search) {
		previous[message.ID] = true
	}
	reply := f.requestStaffChallenge(email)
	ch := assertChallenge(t, reply)
	proof := decode[struct {
		CSRF string `json:"csrf_token"`
	}](t, reply, 202)
	if proof.CSRF == "" {
		t.Fatal("staff challenge omitted CSRF proof")
	}
	pending := staffCredentials{cookie: staffCookie(t, reply, staffPendingCookie), csrf: proof.CSRF}
	return ch, f.mailCode(t, search, previous), pending
}

func (f staffAuthFixture) startStaffMFA(t *testing.T, email, expectedState string) (string, staffCredentials) {
	t.Helper()
	ch, code, challengePending := f.staffChallenge(t, email)
	wantError(t, f.staff(http.MethodGet, "/me", nil, challengePending, ""), 401, "AUTH_REQUIRED")
	body := map[string]string{"challenge_id": ch.ID, "code": code}
	wantError(t, f.staff(http.MethodPost, "/auth/email/verify", body, staffCredentials{cookie: challengePending.cookie}, ""), 403, "CSRF_INVALID")
	reply := f.staff(http.MethodPost, "/auth/email/verify", body, challengePending, "")
	state := decode[struct {
		State string    `json:"state"`
		CSRF  string    `json:"csrf_token"`
		Until time.Time `json:"expires_at"`
	}](t, reply, 200)
	pending := staffCredentials{cookie: staffCookie(t, reply, staffPendingCookie), csrf: state.CSRF}
	if remaining := time.Until(state.Until); state.State != expectedState || remaining <= 0 || remaining > 5*time.Minute ||
		pending.cookie.Value == challengePending.cookie.Value || pending.csrf == "" || pending.csrf == challengePending.csrf {
		t.Fatal("email verification did not rotate the restricted pending session")
	}
	wantError(t, f.staff(http.MethodPost, "/auth/email/verify", body, challengePending, ""), 401, "AUTH_CHALLENGE_INVALID")
	wantError(t, f.staff(http.MethodGet, "/me", nil, pending, ""), 401, "AUTH_REQUIRED")
	return ch.ID, pending
}

func (f staffAuthFixture) enrollStaff(t *testing.T, email, userID string) (staffCredentials, staffMFASetup, string) {
	t.Helper()
	_, pending := f.startStaffMFA(t, email, "enrollment_required")
	reply := f.staff(http.MethodPost, "/auth/mfa/enroll", nil, pending, "")
	factor := decode[staffMFASetup](t, reply, 201)
	if !strings.Contains(reply.header.Get("Cache-Control"), "no-store") || len(factor.Secret) != 32 {
		t.Fatal("unexpected enrollment secret or cache policy")
	}
	f.staff(http.MethodPost, "/auth/mfa/enroll", nil, pending, "").want(t, 409)
	// Use the preceding accepted counter so step-up can exercise a fresh
	// proof immediately. Avoid the instant just before a counter rollover.
	if remaining := time.Until(time.Now().Truncate(30 * time.Second).Add(30 * time.Second)); remaining < time.Second {
		time.Sleep(remaining + 100*time.Millisecond)
	}
	oldProof := staffTOTP(t, factor.Secret, time.Now().Unix()/30-1)
	body := map[string]string{"code": oldProof}
	reply = f.staff(http.MethodPost, "/auth/mfa/verify", body, pending, "")
	view := decode[staffSessionView](t, reply, 200)
	credentials := staffCredentials{cookie: staffCookie(t, reply, staffSessionCookie), csrf: view.CSRF}
	if lifetime := time.Until(view.Expires); lifetime <= 0 || lifetime > 8*time.Hour ||
		view.UserID != userID || view.CSRF == "" || view.CSRF == pending.csrf || len(view.Roles) != 1 ||
		bytes.Contains(reply.body, []byte(factor.Secret)) {
		t.Fatal("MFA verification did not produce the expected staff session")
	}
	f.staff(http.MethodPost, "/auth/mfa/verify", body, pending, "").want(t, 401)
	f.staff(http.MethodGet, "/me", nil, credentials, "").want(t, 200)

	var cipher []byte
	var digests [][]byte
	if err := f.db.QueryRow(f.ctx, "SELECT encrypted_secret, recovery_digests FROM public.staff_factors WHERE account_id = $1", userID).
		Scan(&cipher, &digests); err != nil || len(digests) != len(factor.Recovery) || len(cipher) < 20 {
		t.Fatal("staff factor protection was not persisted")
	}
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(factor.Secret)
	if err != nil || bytes.Contains(cipher, raw) || bytes.Contains(cipher, []byte(factor.Secret)) {
		t.Fatal("staff setup secret was persisted in plaintext")
	}
	for _, digest := range digests {
		if len(digest) != 32 {
			t.Fatal("invalid stored recovery code digest")
		}
	}
	return credentials, factor, oldProof
}

func (f staffAuthFixture) testStaffRecovery(t *testing.T, email, recovery string) {
	t.Helper()
	var latest string
	if err := f.db.QueryRow(f.ctx, `
		SELECT id FROM public.identity_challenges WHERE email = $1 AND purpose = 'staff' ORDER BY created_at DESC LIMIT 1`, email).
		Scan(&latest); err != nil {
		t.Fatal("could not locate the synthetic staff email challenge")
	}
	f.ageChallenge(t, latest, "-61 seconds")
	ch, pending := f.startStaffMFA(t, email, "mfa_required")
	body := map[string]string{"recovery_code": recovery}
	f.staff(http.MethodPost, "/auth/mfa/verify", body, pending, "").want(t, 200)
	f.ageChallenge(t, ch, "-61 seconds")
	_, pending = f.startStaffMFA(t, email, "mfa_required")
	wantError(t, f.staff(http.MethodPost, "/auth/mfa/verify", body, pending, ""), 401, "STAFF_MFA_INVALID")
}

func (f staffAuthFixture) assertSafeAudit(
	t *testing.T, owner staffCredentials, email string, factor staffMFASetup, userReason, ownerGrantID, otherRegion string,
) {
	t.Helper()
	reply := f.staff(http.MethodGet, "/audit?limit=100", nil, owner, "")
	page := decode[staffAuditFixture](t, reply, 200)
	for _, private := range []string{email, factor.Secret, factor.Recovery[0], owner.csrf, owner.cookie.Value, userReason} {
		if bytes.Contains(reply.body, []byte(private)) {
			t.Fatal("audit exposed private input or credentials")
		}
	}
	var bootstrap, regional, denied bool
	for _, item := range page.Items {
		bootstrap = bootstrap || (item.Action == "grant_role" && item.TargetID != nil && *item.TargetID == ownerGrantID && item.RegionID == nil)
		regional = regional || (item.Action == "grant_role" && item.RegionID != nil && *item.RegionID == otherRegion)
		denied = denied || (item.Action == "deny_access" && item.TargetID != nil && *item.TargetID == otherRegion)
	}
	if !bootstrap || !regional || !denied {
		t.Fatal("global audit did not include bootstrap, cross-region grant and denied access")
	}
}

func assertRegionalGrantPage(t *testing.T, page staffAuditFixture, region string) {
	t.Helper()
	if len(page.Items) != 1 || page.Items[0].RegionID == nil || *page.Items[0].RegionID != region || page.Items[0].Action != "grant_role" {
		t.Fatal("regional audit returned a row outside its scope or filter")
	}
}

func staffCookie(t *testing.T, r response, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range (&http.Response{Header: r.header}).Cookies() {
		if cookie.Name == name {
			if !cookie.Secure || !cookie.HttpOnly || cookie.Domain != "" || cookie.Path != "/" || cookie.SameSite != http.SameSiteStrictMode {
				t.Fatal("staff cookie missed secure host-only attributes")
			}
			return cookie
		}
	}
	t.Fatal("staff cookie is missing")
	return nil
}

func staffTOTP(t *testing.T, encoded string, counter int64) string {
	t.Helper()
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(encoded)
	if err != nil {
		t.Fatal("unexpected TOTP setup encoding")
	}
	var input [8]byte
	binary.BigEndian.PutUint64(input[:], uint64(counter))
	mac := hmac.New(sha1.New, secret)
	mac.Write(input[:])
	digest := mac.Sum(nil)
	offset := digest[len(digest)-1] & 15
	code := (binary.BigEndian.Uint32(digest[offset:offset+4]) & 0x7fffffff) % 1_000_000
	return fmt.Sprintf("%06d", code)
}

func (f staffAuthFixture) runBootstrap(t *testing.T, email, wantMessage string) bool {
	t.Helper()
	cmd := exec.CommandContext(f.ctx, "go", "run", "../../cmd/admin-bootstrap", "--email", email)
	output, err := cmd.CombinedOutput()
	if !bytes.Contains(output, []byte(wantMessage)) || bytes.Contains(output, []byte(email)) {
		t.Fatal("unexpected bootstrap CLI result")
	}
	return err == nil
}

func (f staffAuthFixture) staffAccount(t *testing.T) (email, id string) {
	t.Helper()
	email = demoEmail(t)
	if err := f.db.QueryRow(f.ctx, "INSERT INTO public.identity_accounts (email, locale) VALUES ($1, 'en') RETURNING id", email).
		Scan(&id); err != nil {
		t.Fatal("could not create the synthetic staff account")
	}
	return email, id
}

func (f staffAuthFixture) staffRegion(t *testing.T) string {
	t.Helper()
	var id string
	if err := f.db.QueryRow(f.ctx, `
		INSERT INTO public.service_regions (name, polygon, timezone, locale)
		VALUES ('DEMO Staff Region', ST_MakeEnvelope(0, 0, 1, 1, 4326), 'UTC', 'en') RETURNING id`).
		Scan(&id); err != nil {
		t.Fatal("could not create the synthetic staff region")
	}
	return id
}
