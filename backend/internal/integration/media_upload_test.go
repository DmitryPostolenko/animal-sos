package integration

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/app"
	regions "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/wiring/postgres"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media"
	objects "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	mediaPG "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/publicconfig"
	"github.com/gin-gonic/gin"
)

type photoFixture struct {
	caseTestFixture
	store     *media.LocalStore
	putClient *http.Client
}

type uploadDescriptor struct {
	ID        string            `json:"id"`
	URL       string            `json:"put_url"`
	Headers   map[string]string `json:"required_headers"`
	ExpiresAt time.Time         `json:"expires_at"`
	MaxBytes  int64             `json:"max_bytes"`
}

type mediaState struct {
	ID          string `json:"id"`
	Processing  string `json:"processing_state"`
	Moderation  string `json:"moderation_state"`
	Sensitivity string `json:"sensitivity"`
}

func newPhotoFixture(t *testing.T) photoFixture {
	t.Helper()
	store, err := app.LocalMediaStoreFromEnv()
	if err != nil {
		t.Fatal("private local media fixture storage is unavailable")
	}
	root, err := os.ReadFile("/run/media-trust/ca.pem")
	pool := x509.NewCertPool()
	if err != nil || !pool.AppendCertsFromPEM(root) {
		t.Fatal("private local media fixture trust is unavailable")
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool}}
	t.Cleanup(transport.CloseIdleConnections)
	return photoFixture{caseTestFixture: newCaseTestFixture(t, true), store: store, putClient: &http.Client{
		Transport: transport, Timeout: 8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func TestMediaUploadIntegration(t *testing.T) {
	if os.Getenv("ASOS_MEDIA_INTEGRATION") != "1" {
		t.Skip("requires the isolated Compose private media profile and synthetic TLS")
	}
	t.Run("immutable snapshot and derivatives survive a replacement quarantine upload", testImmutableMedia)
	t.Run("private inputs enforce declared bytes, slot limits, ownership and expiry", testMediaReservations)
	t.Run("corruption and deletion during decoding leave the case usable", testMediaDeletionAndFailure)
	t.Run("hiding a case fences a held decode even after visibility returns", testMediaVisibilityFence)
	t.Run("read-only service rejects new photo writes and permits authorized replay", testMediaReadOnly)
}

func TestMediaWorkerCompose(t *testing.T) {
	if os.Getenv("ASOS_MEDIA_WORKER") != "1" {
		t.Skip("requires the running Compose media worker")
	}
	f := newPhotoFixture(t)
	caseID, access := f.photoCase(t)
	payload := demoPhoto(t, color.RGBA{R: 180, G: 160, A: 255})
	upload := f.startUpload(t, caseID, access, newID(t), "image/jpeg", len(payload))
	f.upload(t, upload, payload, "image/jpeg", http.StatusNoContent)
	key := newID(t)
	f.completeUpload(t, upload.ID, access, key)
	until := time.Now().Add(35 * time.Second)
	for time.Now().Before(until) {
		item := f.completeUpload(t, upload.ID, access, key)
		if item.Processing == "ready" {
			return
		}
		if item.Processing == "failed" || item.Processing == "deleted" {
			t.Fatal("running Compose media worker marked a valid photo unavailable")
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatal("running Compose media worker did not finalize its photo")
}

func (f photoFixture) photoCase(t *testing.T) (string, string) {
	t.Helper()
	owner, access := f.reporter(t)
	cmd := f.publication(t)
	item := f.assertPublished(t, f.createCase(cmd, access, newID(t)), owner, cmd)
	return item.ID, access
}

func photoInput(mime string, size int) map[string]any {
	return map[string]any{"content_type": mime, "byte_size": size}
}

func (f photoFixture) startUpload(t *testing.T, caseID, access, key, mime string, size int) uploadDescriptor {
	t.Helper()
	reply := f.api(http.MethodPost, "/cases/"+caseID+"/uploads", photoInput(mime, size), access, key)
	assertCaseNoStore(t, reply)
	out := decode[uploadDescriptor](t, reply, http.StatusCreated)
	target, err := url.Parse(out.URL)
	if err != nil || target.Scheme != "https" || target.Host != "media-store:8443" || target.User != nil || target.Fragment != "" {
		t.Fatal("upload descriptor did not point to the scoped TLS fixture")
	}
	if out.ID == "" || out.MaxBytes < int64(size) || !out.ExpiresAt.After(time.Now()) ||
		out.Headers["Content-Type"] != mime || out.Headers["Content-Length"] != strconv.Itoa(size) {
		t.Fatal("upload descriptor did not bind its declared wire shape")
	}
	return out
}

func (f photoFixture) upload(t *testing.T, target uploadDescriptor, body []byte, mime string, status int) {
	t.Helper()
	req, err := http.NewRequestWithContext(f.ctx, http.MethodPut, target.URL, bytes.NewReader(body))
	if err != nil {
		t.Fatal("could not construct the signed PUT")
	}
	req.Header.Set("Content-Type", mime)
	reply, err := f.putClient.Do(req)
	if err != nil {
		t.Fatal("the private HTTPS PUT did not complete")
	}
	defer reply.Body.Close()
	if reply.StatusCode != status {
		t.Fatalf("signed PUT status is %d, want %d", reply.StatusCode, status)
	}
}

func (f photoFixture) completeUpload(t *testing.T, upload, access, key string) mediaState {
	t.Helper()
	reply := f.api(http.MethodPost, "/uploads/"+upload+"/complete", nil, access, key)
	assertCaseNoStore(t, reply)
	return decode[mediaState](t, reply, http.StatusAccepted)
}

func (f photoFixture) processPhoto(t *testing.T, proc media.Processor) {
	t.Helper()
	processed, err := mediaPG.NewWorker(f.db, f.store, proc).Process.Next(f.ctx)
	if err != nil || !processed {
		t.Fatalf("media job did not process as expected: %v", err)
	}
}

func demoPhoto(t *testing.T, fill color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 64; x++ {
			img.SetRGBA(x, y, fill)
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, img, nil); err != nil {
		t.Fatal("could not generate the synthetic JPEG")
	}
	// Use an application segment to give distinct images exactly the same size.
	const total = 2048
	raw := encoded.Bytes()
	pad := make([]byte, total-len(raw))
	if len(pad) < 4 {
		t.Fatal("synthetic fixture was larger than its bounded segment")
	}
	pad[0], pad[1] = 0xff, 0xef
	binary.BigEndian.PutUint16(pad[2:], uint16(len(pad)-2))
	exact := append([]byte{}, raw[:2]...)
	exact = append(exact, pad...)
	return append(exact, raw[2:]...)
}

func testImmutableMedia(t *testing.T) {
	f := newPhotoFixture(t)
	id, access := f.photoCase(t)
	red := demoPhoto(t, color.RGBA{R: 230, G: 15, B: 15, A: 255})
	blue := demoPhoto(t, color.RGBA{R: 15, G: 15, B: 230, A: 255})
	upload := f.startUpload(t, id, access, newID(t), "image/jpeg", len(red))
	f.upload(t, upload, red, "image/jpeg", http.StatusNoContent)
	key := newID(t)
	completePath := "/uploads/" + upload.ID + "/complete"
	attempts := make(chan response, 2)
	start := make(chan struct{})
	for _, requestKey := range []string{key, newID(t)} {
		go func() {
			<-start
			attempts <- f.api(http.MethodPost, completePath, nil, access, requestKey)
		}()
	}
	close(start)
	initial := decode[mediaState](t, <-attempts, http.StatusAccepted)
	concurrent := decode[mediaState](t, <-attempts, http.StatusAccepted)
	if concurrent.ID != initial.ID {
		t.Fatal("competing completions attached different media")
	}
	if initial.ID == "" || initial.Processing != "queued" || initial.Moderation != "pending" || initial.Sensitivity != "unknown" {
		t.Fatal("completion did not create one private queued photo")
	}
	f.upload(t, upload, blue, "image/jpeg", http.StatusNoContent)
	f.processPhoto(t, media.NewVipsProcessor())

	f.exec(t, "UPDATE public.media_upload_sessions SET expires_at=statement_timestamp()-interval '1 minute' WHERE id=$1", upload.ID)
	ready := f.completeUpload(t, upload.ID, access, key)
	if ready.ID != initial.ID || ready.Processing != "ready" || ready.Moderation != "pending" {
		t.Fatal("authorized replay after expiry did not return the same private ready media")
	}
	var source, processed, preview string
	if err := f.db.QueryRow(f.ctx, "SELECT source_key, processed_key, preview_key FROM public.case_media WHERE id=$1", ready.ID).Scan(&source, &processed, &preview); err != nil || source == processed || preview == processed {
		t.Fatal("storage did not separate source, display and preview")
	}
	for _, output := range []string{processed, preview} {
		bytesReady, err := f.store.Read(f.ctx, output, 2<<20)
		if err != nil {
			t.Fatal("could not read the private derivative in the storage fixture")
		}
		img, err := jpeg.Decode(bytes.NewReader(bytesReady))
		if err != nil {
			t.Fatal("a final object was not a valid JPEG")
		}
		r, _, b, _ := img.At(8, 8).RGBA()
		if r <= b {
			t.Fatal("a quarantine overwrite changed the accepted photo")
		}
	}

	req, err := http.NewRequestWithContext(f.ctx, http.MethodGet, upload.URL, nil)
	if err != nil {
		t.Fatal("could not test that the PUT grants no read access")
	}
	reply, err := f.putClient.Do(req)
	if err != nil {
		t.Fatal("the private ingress read control failed")
	}
	io.Copy(io.Discard, reply.Body)
	reply.Body.Close()
	if reply.StatusCode < 400 {
		t.Fatal("the signed PUT permitted reading the quarantine object")
	}
	var count int
	if err := f.db.QueryRow(f.ctx, "SELECT count(*) FROM public.case_media WHERE upload_id=$1", upload.ID).Scan(&count); err != nil || count != 1 {
		t.Fatal("completion replay created a second photo")
	}
	private := decode[publishedCase](t, f.api(http.MethodGet, "/cases/"+id, nil, access, ""), http.StatusOK)
	if len(private.Media) != 1 {
		t.Fatal("the reporter did not receive the one safe media status")
	}
	listed := decode[caseObject](t, f.api(http.MethodGet, "/cases/"+id, nil, "", ""), http.StatusOK)
	if _, exists := listed["media"]; exists {
		t.Fatal("the public case projection exposed private media")
	}
}

func testMediaReservations(t *testing.T) {
	f := newPhotoFixture(t)
	id, owner := f.photoCase(t)
	_, outsider := f.reporter(t)
	path := "/cases/" + id + "/uploads"
	wantError(t, f.api(http.MethodPost, path, photoInput("image/gif", 128), owner, newID(t)), http.StatusBadRequest, "VALIDATION_FAILED")
	wantError(t, f.api(http.MethodPost, path, photoInput("image/jpeg", 10*1024*1024+1), owner, newID(t)), http.StatusBadRequest, "VALIDATION_FAILED")
	f.api(http.MethodPost, path, photoInput("image/jpeg", 64), outsider, newID(t)).want(t, http.StatusNotFound)
	key := newID(t)
	reserved := f.startUpload(t, id, owner, key, "image/jpeg", 64)
	f.upload(t, reserved, make([]byte, 63), "image/jpeg", http.StatusForbidden)
	f.upload(t, reserved, make([]byte, 64), "image/png", http.StatusForbidden)
	if f.startUpload(t, id, owner, key, "image/jpeg", 64).ID != reserved.ID {
		t.Fatal("upload reservation replay allocated another slot")
	}
	f.api(http.MethodPost, path, photoInput("image/jpeg", 63), owner, key).want(t, http.StatusConflict)
	f.api(http.MethodPost, "/uploads/"+reserved.ID+"/complete", nil, outsider, newID(t)).want(t, http.StatusNotFound)
	f.api(http.MethodPost, "/uploads/"+reserved.ID+"/complete", nil, owner, newID(t)).want(t, http.StatusConflict)
	f.startUpload(t, id, owner, newID(t), "image/jpeg", 64)
	f.startUpload(t, id, owner, newID(t), "image/jpeg", 64)
	full := f.api(http.MethodPost, path, photoInput("image/jpeg", 64), owner, newID(t))
	if full.status != http.StatusConflict && full.status != http.StatusTooManyRequests {
		t.Fatalf("fourth reservation was not refused: status %d", full.status)
	}

	f.exec(t, "UPDATE public.media_upload_sessions SET expires_at=statement_timestamp()-interval '1 minute' WHERE id=$1", reserved.ID)
	f.api(http.MethodPost, "/uploads/"+reserved.ID+"/complete", nil, owner, newID(t)).want(t, http.StatusConflict)
	f.startUpload(t, id, owner, newID(t), "image/jpeg", 64)
}

type heldPhotoProcessor struct {
	started, resume chan struct{}
}

func (p heldPhotoProcessor) Process(ctx context.Context, data []byte, mime string) (media.Derivatives, error) {
	close(p.started)
	select {
	case <-p.resume:
		return media.NewVipsProcessor().Process(ctx, data, mime)
	case <-ctx.Done():
		return media.Derivatives{}, ctx.Err()
	}
}

func testMediaDeletionAndFailure(t *testing.T) {
	f := newPhotoFixture(t)
	id, owner := f.photoCase(t)
	corrupt := []byte{0xff, 0xd8, 0xff, 0xe0, 0, 2, 0}
	bad := f.startUpload(t, id, owner, newID(t), "image/jpeg", len(corrupt))
	f.upload(t, bad, corrupt, "image/jpeg", http.StatusNoContent)
	badKey := newID(t)
	f.completeUpload(t, bad.ID, owner, badKey)
	f.processPhoto(t, media.NewVipsProcessor())
	if f.completeUpload(t, bad.ID, owner, badKey).Processing != "failed" {
		t.Fatal("a truncated JPEG was not rejected")
	}
	decode[publishedCase](t, f.api(http.MethodGet, "/cases/"+id, nil, owner, ""), http.StatusOK)

	payload := demoPhoto(t, color.RGBA{R: 88, G: 120, A: 255})
	upload := f.startUpload(t, id, owner, newID(t), "image/jpeg", len(payload))
	f.upload(t, upload, payload, "image/jpeg", http.StatusNoContent)
	state := f.completeUpload(t, upload.ID, owner, newID(t))
	var accepted string
	if err := f.db.QueryRow(f.ctx, "SELECT source_key FROM public.case_media WHERE id=$1", state.ID).Scan(&accepted); err != nil {
		t.Fatal("committed upload did not reserve an immutable source")
	}
	f.duringDecode(t, func() {
		f.exec(t, "DELETE FROM public.case_media WHERE id=$1", state.ID)
	})
	var exists bool
	if err := f.db.QueryRow(f.ctx, "SELECT EXISTS(SELECT 1 FROM public.case_media WHERE id=$1)", state.ID).Scan(&exists); err != nil || exists {
		t.Fatal("late decoding resurrected deleted media")
	}
	f.exec(t, `UPDATE public.media_object_cleanup
		SET write_until=statement_timestamp()-interval '1 day', delete_after=statement_timestamp()-interval '1 day',
		    sweep_until=NULL WHERE object_key=$1`, accepted)
	for range 8 {
		cleaned, err := mediaPG.NewWorker(f.db, f.store, media.NewVipsProcessor()).Cleanup.Next(f.ctx)
		if err != nil {
			t.Fatalf("private object cleanup failed: %v", err)
		}
		if !cleaned {
			break
		}
	}
	if _, err := f.store.Read(f.ctx, accepted, 10<<20); !errors.Is(err, objects.ErrObjectMissing) {
		t.Fatal("cleanup left a deleted accepted source in private storage")
	}
	current := decode[publishedCase](t, f.api(http.MethodGet, "/cases/"+id, nil, owner, ""), http.StatusOK)
	if current.Status != "open" {
		t.Fatal("media failure or deletion changed the core SOS")
	}
}

func (f photoFixture) duringDecode(t *testing.T, change func()) {
	t.Helper()
	gate := heldPhotoProcessor{started: make(chan struct{}), resume: make(chan struct{})}
	done := make(chan error, 1)
	go func() {
		_, err := mediaPG.NewWorker(f.db, f.store, gate).Process.Next(f.ctx)
		done <- err
	}()
	select {
	case <-gate.started:
	case err := <-done:
		t.Fatalf("worker returned before the held decode: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("worker did not reach the held decode")
	}
	change()
	close(gate.resume)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("worker could not discard a revoked result: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("worker did not finish the held decode")
	}
}

func testMediaVisibilityFence(t *testing.T) {
	f := newPhotoFixture(t)
	id, owner := f.photoCase(t)
	payload := demoPhoto(t, color.RGBA{R: 110, B: 220, A: 255})
	upload := f.startUpload(t, id, owner, newID(t), "image/jpeg", len(payload))
	f.upload(t, upload, payload, "image/jpeg", http.StatusNoContent)
	key := newID(t)
	state := f.completeUpload(t, upload.ID, owner, key)
	f.duringDecode(t, func() {
		f.exec(t, "UPDATE public.cases SET visibility='hidden' WHERE id=$1", id)
		f.exec(t, "UPDATE public.cases SET visibility='listed' WHERE id=$1", id)
	})
	var discarded bool
	err := f.db.QueryRow(f.ctx, "SELECT processing_state='failed' AND lease_token IS NULL AND processed_key IS NULL AND preview_key IS NULL FROM public.case_media WHERE id=$1", state.ID).Scan(&discarded)
	if err != nil || !discarded {
		t.Fatal("restoring visibility let the revoked media job publish a late derivative")
	}
}

func testMediaReadOnly(t *testing.T) {
	f := newPhotoFixture(t)
	caseID, owner := f.photoCase(t)
	payload := demoPhoto(t, color.RGBA{R: 90, G: 120, A: 255})
	payloadSize := len(payload)
	completed := f.startUpload(t, caseID, owner, newID(t), "image/jpeg", payloadSize)
	f.upload(t, completed, payload, "image/jpeg", http.StatusNoContent)
	completionKey := newID(t)
	current := f.completeUpload(t, completed.ID, owner, completionKey)
	reserveKey := newID(t)
	unused := f.startUpload(t, caseID, owner, reserveKey, "image/jpeg", payloadSize)
	f.upload(t, unused, payload, "image/jpeg", http.StatusNoContent)

	// Route the same PostGIS state and signed-in account through a handler with
	// the service switch disabled. The key is generated by the disposable stack.
	encoded, err := os.ReadFile("/run/auth-keys/media-request")
	if err != nil {
		t.Fatal("read-only media fixture key is unavailable")
	}
	raw, err := hex.DecodeString(strings.TrimSpace(string(encoded)))
	if err != nil || len(raw) != 32 {
		t.Fatal("read-only media fixture key is invalid")
	}
	var requestKey [32]byte
	copy(requestKey[:], raw)
	router := gin.New()
	api := router.Group("/api/v1")
	mediaPG.New(f.db, identity.Access, f.store, requestKey, false).Register(api)
	publicconfig.Register(api, regions.Regions(f.db), publicconfig.Config{TermsVersion: f.terms, PrivacyVersion: f.privacy, UGCRulesVersion: f.ugcRules, AllowMedia: true})
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	call := func(method, path string, body any, access, key string) response {
		headers := http.Header{}
		if access != "" {
			headers.Set("Authorization", "Bearer "+access)
		}
		if key != "" {
			headers.Set("Idempotency-Key", key)
		}
		return f.request(method, server.URL+"/api/v1"+path, body, headers)
	}
	settings := decode[struct {
		Mode  string          `json:"service_mode"`
		Flags map[string]bool `json:"flags"`
	}](t, call(http.MethodGet, "/config", nil, "", ""), http.StatusOK)
	if settings.Mode != "read_only" || settings.Flags["media_upload_enabled"] {
		t.Fatal("public settings advertised writes during read-only mode")
	}

	path := "/cases/" + caseID + "/uploads"
	for _, key := range []string{reserveKey, newID(t)} {
		wantError(t, call(http.MethodPost, path, photoInput("image/jpeg", payloadSize), owner, key), http.StatusForbidden, "SERVICE_READ_ONLY")
	}
	wantError(t, call(http.MethodPost, "/uploads/"+unused.ID+"/complete", nil, owner, newID(t)), http.StatusForbidden, "SERVICE_READ_ONLY")
	reply := decode[mediaState](t, call(http.MethodPost, "/uploads/"+completed.ID+"/complete", nil, owner, completionKey), http.StatusAccepted)
	if reply != current {
		t.Fatal("read-only replay did not return the same authorized attachment")
	}
	var reservations, attached int
	err = f.db.QueryRow(f.ctx, `SELECT
		(SELECT count(*) FROM public.media_upload_sessions WHERE case_id=$1),
		(SELECT count(*) FROM public.case_media WHERE case_id=$1)`,
		caseID).Scan(&reservations, &attached)
	if err != nil || reservations != 2 || attached != 1 {
		t.Fatal("read-only mode left unexpected reservations or processing jobs")
	}
}
