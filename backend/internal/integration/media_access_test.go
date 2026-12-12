package integration

import (
	"bytes"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media"
)

type mobilePhotoAccess struct {
	Kind      string    `json:"kind"`
	URL       string    `json:"get_url"`
	Path      string    `json:"stream_path"`
	ExpiresAt time.Time `json:"expires_at"`
	MIME      string    `json:"content_type"`
}

type staffPhotoAccess struct {
	ID        string    `json:"media_id"`
	Rendition string    `json:"rendition"`
	Token     string    `json:"stream_grant"`
	ExpiresAt time.Time `json:"expires_at"`
	MIME      string    `json:"content_type"`
}

func TestMediaAccessIntegration(t *testing.T) {
	if os.Getenv("ASOS_MEDIA_ACCESS") != "1" {
		t.Skip("requires privately processed fixtures in the disposable media Compose stack")
	}
	t.Run("eligibility, assignment, release and owner deletion gate mobile photos", testMobileMediaAccess)
	t.Run("staff issues a scoped one-time grant and audits the actual byte read", testStaffMediaAccess)
}

func (f photoFixture) readyPhoto(t *testing.T, caseID, owner string) string {
	t.Helper()
	payload := demoPhoto(t, color.RGBA{R: 170, G: 120, A: 255})
	reservation := f.startUpload(t, caseID, owner, newID(t), "image/jpeg", len(payload))
	f.upload(t, reservation, payload, "image/jpeg", http.StatusNoContent)
	key := newID(t)
	item := f.completeUpload(t, reservation.ID, owner, key)
	f.processPhoto(t, media.NewVipsProcessor())
	if ready := f.completeUpload(t, reservation.ID, owner, key); ready.ID != item.ID || ready.Processing != "ready" {
		t.Fatal("private photo fixture did not reach ready state")
	}
	return item.ID
}

func (f photoFixture) openPhoto(id, actor, rendition string, acknowledged bool) response {
	return f.api(http.MethodPost, "/media/"+id+"/access", map[string]any{"acknowledge_warning": acknowledged, "rendition": rendition}, actor, "")
}

func assertShortPhotoTTL(t *testing.T, cutoff time.Time) {
	t.Helper()
	if ttl := time.Until(cutoff); ttl <= 0 || ttl > 60*time.Second {
		t.Fatalf("photo grant lifetime is out of bounds: %v", ttl)
	}
}

func assertPhotoBytes(t *testing.T, reply response) {
	t.Helper()
	reply.want(t, http.StatusOK)
	assertCaseNoStore(t, reply)
	if !strings.HasPrefix(reply.header.Get("Content-Type"), "image/jpeg") {
		t.Fatal("verified derivative response was not a JPEG")
	}
	if _, err := jpeg.Decode(bytes.NewReader(reply.body)); err != nil {
		t.Fatal("verified derivative could not be decoded")
	}
}

func (f photoFixture) verifySignedPhoto(t *testing.T, access mobilePhotoAccess) {
	t.Helper()
	if access.Kind != "signed_get" || access.MIME != "image/jpeg" || access.Path != "" {
		t.Fatal("ordinary photo did not use the short HTTPS derivative grant")
	}
	assertShortPhotoTTL(t, access.ExpiresAt)
	parsed, err := url.Parse(access.URL)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "media-store:8443" || !strings.HasPrefix(parsed.Path, "/download/") {
		t.Fatal("signed photo did not use the scoped HTTPS fixture")
	}
	req, err := http.NewRequestWithContext(f.ctx, http.MethodGet, access.URL, nil)
	if err != nil {
		t.Fatal("could not construct protected derivative request")
	}
	reply, err := f.putClient.Do(req)
	if err != nil {
		t.Fatal("could not fetch a private derivative")
	}
	defer reply.Body.Close()
	buf, err := io.ReadAll(io.LimitReader(reply.Body, 2<<20+1))
	if err != nil || len(buf) > 2<<20 {
		t.Fatal("private derivative exceeded its read bound")
	}
	assertPhotoBytes(t, response{status: reply.StatusCode, header: reply.Header, body: buf})
}

func testMobileMediaAccess(t *testing.T) {
	f := newPhotoFixture(t)
	caseID, owner := f.photoCase(t)
	imageID := f.readyPhoto(t, caseID, owner)
	eligible := f.newAssignmentResponder(t, f.publication(t).Location)
	_, outsider := f.reporter(t)
	wantError(t, f.openPhoto(imageID, outsider, "processed", true), http.StatusNotFound, "NOT_FOUND")
	wantError(t, f.openPhoto(imageID, eligible.access, "processed", true), http.StatusNotFound, "NOT_FOUND")
	wantError(t, f.openPhoto(imageID, owner, "processed", false), http.StatusForbidden, "ACCESS_DENIED")

	f.exec(t, "UPDATE public.case_media SET moderation_state='allowed_restricted',sensitivity='non_graphic' WHERE id=$1", imageID)
	reply := f.openPhoto(imageID, eligible.access, "preview", false)
	assertCaseNoStore(t, reply)
	f.verifySignedPhoto(t, decode[mobilePhotoAccess](t, reply, http.StatusOK))

	path := "/cases/" + caseID
	f.assignmentCommand(path+"/claim", nil, eligible.access, newID(t), 1).want(t, http.StatusOK)
	f.exec(t, "UPDATE public.case_media SET sensitivity='extreme' WHERE id=$1", imageID)
	wantError(t, f.openPhoto(imageID, eligible.access, "processed", false), http.StatusForbidden, "ACCESS_DENIED")
	stream := decode[mobilePhotoAccess](t, f.openPhoto(imageID, eligible.access, "processed", true), http.StatusOK)
	if stream.Kind != "authorized_stream" || stream.Path != "/api/v1/media/"+imageID+"/stream" || stream.URL != "" {
		t.Fatal("extreme photo did not stay inside the authenticated stream")
	}
	assertShortPhotoTTL(t, stream.ExpiresAt)
	streamPath := "/media/" + imageID + "/stream"
	assertPhotoBytes(t, f.api(http.MethodGet, streamPath, nil, eligible.access, ""))
	wantError(t, f.api(http.MethodGet, streamPath, nil, outsider, ""), http.StatusNotFound, "NOT_FOUND")
	f.exec(t, "UPDATE public.mobile_media_grants SET expires_at=clock_timestamp()-interval '1 second' WHERE media_id=$1", imageID)
	wantError(t, f.api(http.MethodGet, streamPath, nil, eligible.access, ""), http.StatusNotFound, "NOT_FOUND")
	f.openPhoto(imageID, eligible.access, "processed", true).want(t, http.StatusOK)

	f.assignmentCommand(path+"/release", map[string]string{"reason": "DEMO responder cannot continue"}, eligible.access, newID(t), 2).want(t, http.StatusOK)
	wantError(t, f.api(http.MethodGet, streamPath, nil, eligible.access, ""), http.StatusNotFound, "NOT_FOUND")
	f.exec(t, "UPDATE public.case_media SET sensitivity='non_graphic' WHERE id=$1", imageID)
	wantError(t, f.openPhoto(imageID, eligible.access, "processed", true), http.StatusNotFound, "NOT_FOUND")
	other := f.newAssignmentResponder(t, f.publication(t).Location)
	f.openPhoto(imageID, other.access, "processed", false).want(t, http.StatusOK)
	f.verifySignedPhoto(t, decode[mobilePhotoAccess](t, f.openPhoto(imageID, owner, "processed", false), http.StatusOK))

	wantError(t, f.api(http.MethodDelete, "/media/"+imageID, nil, other.access, ""), http.StatusNotFound, "NOT_FOUND")
	for range 2 {
		f.api(http.MethodDelete, "/media/"+imageID, nil, owner, "").want(t, http.StatusNoContent)
	}
	wantError(t, f.openPhoto(imageID, owner, "processed", true), http.StatusNotFound, "NOT_FOUND")
	ownerCase := decode[publishedCase](t, f.api(http.MethodGet, path, nil, owner, ""), http.StatusOK)
	if len(ownerCase.Media) != 0 {
		t.Fatal("deleted photo remained in the owner projection")
	}
}

func testStaffMediaAccess(t *testing.T) {
	f := newPhotoFixture(t)
	id, owner := f.photoCase(t)
	mediaID := f.readyPhoto(t, id, owner)
	admin := staffAuthFixture{fixture: f.fixture, origin: os.Getenv("STAFF_ADMIN_ORIGIN")}
	scope := responderTestFixture{caseTestFixture: f.caseTestFixture, admin: admin}
	email, actorID := admin.staffAccount(t)
	scope.grantResponderReviewer(t, actorID)
	staff, factor, _ := admin.enrollStaff(t, email, actorID)
	otherEmail, otherID := admin.staffAccount(t)
	region := newID(t)
	f.exec(t, `INSERT INTO public.service_regions (id,name,polygon,enabled,timezone,locale,policy_config)
		SELECT $1,'DEMO outside media review area',ST_Translate(polygon,2,0),true,timezone,locale,policy_config
		FROM public.service_regions WHERE id=$2`, region, f.regionID)
	defer f.exec(t, "UPDATE public.service_regions SET enabled=false WHERE id=$1", region)
	outsideScope := scope
	outsideScope.regionID = region
	outsideScope.grantResponderReviewer(t, otherID)
	foreign, foreignFactor, _ := admin.enrollStaff(t, otherEmail, otherID)

	path := "/media/" + mediaID
	reason := "Verify a synthetic moderation report"
	command := map[string]string{"rendition": "processed", "reason": reason}
	admin.expireRegionalStepUp(t, staff)
	wantError(t, admin.staff(http.MethodPost, path+"/access", command, staff, ""), http.StatusForbidden, "STAFF_STEP_UP_REQUIRED")
	admin.regionalStepUp(t, staff, factor)
	admin.expireRegionalStepUp(t, foreign)
	admin.regionalStepUp(t, foreign, foreignFactor)
	wantError(t, admin.staff(http.MethodPost, path+"/access", command, foreign, ""), http.StatusNotFound, "NOT_FOUND")
	wantError(t, admin.staff(http.MethodPost, path+"/access", command, staffCredentials{cookie: staff.cookie}, ""), http.StatusForbidden, "CSRF_INVALID")
	wantError(t, admin.staff(http.MethodPost, path+"/access", map[string]string{"rendition": "original", "reason": reason}, staff, ""), http.StatusBadRequest, "VALIDATION_FAILED")
	wantError(t, admin.staff(http.MethodPost, path+"/access", map[string]any{"rendition": "original", "reason": reason, "acknowledge_warning": true}, staff, ""), http.StatusNotFound, "NOT_FOUND")

	reply := admin.staff(http.MethodPost, path+"/access", command, staff, "")
	assertCaseNoStore(t, reply)
	grant := decode[staffPhotoAccess](t, reply, http.StatusOK)
	if grant.ID != mediaID || grant.Rendition != "processed" || grant.Token == "" || grant.MIME != "image/jpeg" {
		t.Fatal("staff response did not produce a scoped stream grant")
	}
	assertShortPhotoTTL(t, grant.ExpiresAt)
	stream := func(credentials staffCredentials, token string) response {
		headers := http.Header{}
		headers.Set("Cookie", credentials.cookie.Name+"="+credentials.cookie.Value)
		headers.Set("X-Staff-Media-Grant", token)
		return admin.request(http.MethodGet, staffAPIURL+path+"/stream", nil, headers)
	}
	wantError(t, stream(foreign, grant.Token), http.StatusNotFound, "NOT_FOUND")
	assertPhotoBytes(t, stream(staff, grant.Token))
	wantError(t, stream(staff, grant.Token), http.StatusNotFound, "NOT_FOUND")

	revoked := decode[staffPhotoAccess](t, admin.staff(http.MethodPost, path+"/access", map[string]string{
		"rendition": "processed", "reason": "Verify synthetic access revocation",
	}, staff, ""), http.StatusOK)
	f.exec(t, "UPDATE public.cases SET visibility='hidden' WHERE id=$1", id)
	wantError(t, admin.staff(http.MethodPost, path+"/access", command, staff, ""), http.StatusNotFound, "NOT_FOUND")
	f.exec(t, "UPDATE public.cases SET visibility='listed' WHERE id=$1", id)
	wantError(t, stream(staff, revoked.Token), http.StatusNotFound, "NOT_FOUND")
	f.exec(t, "UPDATE public.case_media SET moderation_state='blocked' WHERE id=$1", mediaID)
	wantError(t, admin.staff(http.MethodPost, path+"/access", command, staff, ""), http.StatusNotFound, "NOT_FOUND")
	f.exec(t, "UPDATE public.case_media SET moderation_state='pending',sensitivity='prohibited' WHERE id=$1", mediaID)
	wantError(t, admin.staff(http.MethodPost, path+"/access", command, staff, ""), http.StatusNotFound, "NOT_FOUND")

	for _, action := range []string{"grant_media_access", "read_private"} {
		var count int
		err := f.db.QueryRow(f.ctx, `SELECT count(*) FROM public.staff_audit_events
			WHERE actor_id=$1 AND region_id=$2 AND action=$3 AND target_type='media' AND target_id=$4 AND reason=$5`,
			actorID, f.regionID, action, mediaID, reason).Scan(&count)
		if err != nil || count != 1 {
			t.Fatalf("expected one scoped staff audit event for %s", action)
		}
	}
	var denied int
	err := f.db.QueryRow(f.ctx, `SELECT count(*) FROM public.staff_audit_events
		WHERE actor_id=$1 AND region_id IS NULL AND action='deny_access' AND target_type='media' AND target_id=$2`,
		otherID, mediaID).Scan(&denied)
	if err != nil || denied < 1 {
		t.Fatal("foreign staff denial did not leave a safe audit event")
	}
}
