package postgres

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	mediaPG "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/wiring/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

// These are opaque DEMO bytes, not images or a production backup format.
const (
	liveGeneration    = "00000000-0000-4000-8000-000000000041"
	deletedGeneration = "00000000-0000-4000-8000-000000000042"
	blockedGeneration = "00000000-0000-4000-8000-000000000043"
	expiredGeneration = "00000000-0000-4000-8000-000000000044"
	drillObjectSize   = 64
)

func drillStore(t *testing.T) *media.LocalStore {
	t.Helper()
	var key [32]byte
	rand.Read(key[:])
	store, err := media.NewLocalStore("/objects", "https://demo.invalid", key)
	if err != nil {
		t.Fatal("private DEMO store unavailable")
	}
	return store
}

func seedDrillMedia(t *testing.T, db *pgxpool.Pool) {
	store := drillStore(t)
	for generation, incident := range map[string]string{
		liveGeneration: drillControl, deletedGeneration: drillCase, blockedGeneration: drillControl, expiredGeneration: drillControl,
	} {
		_, err := db.Exec(t.Context(), `WITH upload AS (
			INSERT INTO public.media_upload_sessions(case_id,owner_id,create_key,command_digest,content_type,byte_size,
				sensitivity,attached_id,quarantine_key,expires_at)
			SELECT id,author_id,sha256($2::text::bytea),sha256($2::text::bytea),'image/jpeg',$3,
				'non_graphic',gen_random_uuid(),'quarantine/'||$2,now()+interval '10 minutes'
			FROM public.cases WHERE id=$1 RETURNING *
		), attached AS (
			INSERT INTO public.case_media(id,upload_id,case_id,owner_id,source_key,processed_key,preview_key,
				processing_state,moderation_state,sensitivity)
			SELECT attached_id,id,case_id,owner_id,'accepted/'||$2,'processed/'||$2,'preview/'||$2,
				'ready','allowed_restricted',sensitivity FROM upload RETURNING *
		)
		INSERT INTO public.media_object_cleanup(object_key,delete_after,write_until,owner_id,case_id)
		SELECT k,'infinity',now()-interval '1 minute',owner_id,case_id
		FROM attached CROSS JOIN LATERAL unnest(ARRAY[processed_key,preview_key]) k`, incident, generation, drillObjectSize)
		if err != nil {
			t.Fatal("could not seed DEMO derivatives")
		}
		for _, variant := range []string{"processed/", "preview/"} {
			data := make([]byte, drillObjectSize)
			rand.Read(data)
			if store.PutImmutable(t.Context(), variant+generation, "image/jpeg", data) != nil {
				t.Fatal("could not write a private DEMO derivative")
			}
		}
	}
}

// These changes after the dump are not stand-alone deletion journal entries.
// A previously valid database row alone cannot establish recovery authority.
func restrictDrillMedia(t *testing.T, db *pgxpool.Pool) {
	if tag, err := db.Exec(t.Context(), `UPDATE public.case_media SET moderation_state='blocked' WHERE processed_key=$1`,
		"processed/"+blockedGeneration); err != nil || tag.RowsAffected() != 1 {
		t.Fatal("could not block the DEMO attachment")
	}
	if tag, err := db.Exec(t.Context(), `UPDATE public.media_object_cleanup SET delete_after=clock_timestamp()
		WHERE object_key IN ($1,$2)`, "processed/"+expiredGeneration, "preview/"+expiredGeneration); err != nil || tag.RowsAffected() != 2 {
		t.Fatal("could not expire the DEMO derivatives")
	}
}

type drillBinding struct{ Media, Owner, Case string }
type drillInventory struct {
	Checkpoint, Database, Snapshot string
	Bindings                       map[string]drillBinding
	Digests                        map[string][32]byte
}

func drillInventoryName(t *testing.T) string {
	t.Helper()
	name := os.Getenv("ASOS_INVENTORY_NAME")
	if name != "prior" && name != "journal" {
		t.Fatal("unknown DEMO inventory")
	}
	return name
}

func retainedDrillObjects(t *testing.T, db *pgxpool.Pool) map[string]drillBinding {
	t.Helper()
	// Reuse the actual reporter projection for current attachment, ownership,
	// account, visibility and retention. Only permanently retained keys qualify.
	rows, err := db.Query(t.Context(), `SELECT o.object_key,m.id::text,m.owner_id::text,m.case_id::text
		FROM public.case_media m JOIN public.cases c ON c.id=m.case_id
		JOIN LATERAL public.mobile_case_media(c.author_id,c.id) a ON a.id=m.id
		JOIN public.media_object_cleanup o ON o.owner_id=m.owner_id AND o.case_id=m.case_id
			AND o.object_key IN (m.processed_key,m.preview_key)
		WHERE a.processing_state='ready' AND a.moderation_state='allowed_restricted'
			AND c.deletion_requested_at IS NULL AND c.private_data_erased_at IS NULL
			AND o.delete_after='infinity' AND o.cleanup_token IS NULL
			AND NOT EXISTS (SELECT 1 FROM public.deletion_job_objects d WHERE d.object_key=o.object_key)`)
	if err != nil {
		t.Fatal("could not read retained DEMO generations")
	}
	defer rows.Close()
	out := map[string]drillBinding{}
	for rows.Next() {
		var key string
		var b drillBinding
		if rows.Scan(&key, &b.Media, &b.Owner, &b.Case) != nil || out[key].Media != "" {
			t.Fatal("ambiguous DEMO object binding")
		}
		out[key] = b
	}
	if rows.Err() != nil {
		t.Fatal("incomplete DEMO generation selection")
	}
	return out
}

func archiveDrillMedia(t *testing.T, db *pgxpool.Pool, phase string) {
	store := drillStore(t)
	inventory := drillInventory{
		Checkpoint: os.Getenv("DELETION_JOURNAL_CHECKPOINT_SHA256"), Database: os.Getenv("BACKUP_EXPECTED_SHA256"),
		Snapshot: os.Getenv("ASOS_OBJECT_SHA256"), Bindings: retainedDrillObjects(t, db), Digests: map[string][32]byte{},
	}
	bodies := map[string][]byte{}
	for key := range inventory.Bindings {
		data, err := store.Read(t.Context(), key, drillObjectSize)
		if err != nil || len(data) != drillObjectSize {
			t.Fatal("missing source derivative")
		}
		bodies[key] = data
		inventory.Digests[key] = sha256.Sum256(data)
	}
	var payload any = inventory
	var name string
	if phase == "snapshot" {
		if len(bodies) != 8 {
			t.Fatal("incomplete DEMO snapshot")
		}
		name, payload = "snapshot", bodies
	} else {
		name = drillInventoryName(t)
		if name == "prior" && len(bodies) != 8 {
			t.Fatal("incomplete prior DEMO inventory")
		}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal("could not encode the DEMO archive")
	}
	cmd := exec.CommandContext(t.Context(), "age", "--encrypt", "-R", "/recipients/backup")
	cmd.Stdin = bytes.NewReader(body)
	ciphertext, err := cmd.Output()
	if err != nil || os.WriteFile("/copies/"+name+".age", ciphertext, 0600) != nil {
		t.Fatal("could not encrypt the independent DEMO copy")
	}
	fmt.Printf("copy_sha256=%x\n", sha256.Sum256(ciphertext))
}

func openDrillCopy(t *testing.T, name, expected string, out any) {
	t.Helper()
	ciphertext, err := os.ReadFile("/copies/" + name + ".age")
	digest := sha256.Sum256(ciphertext)
	if err != nil || hex.EncodeToString(digest[:]) != expected {
		t.Fatal("private copy digest mismatch")
	}
	cmd := exec.CommandContext(t.Context(), "age", "--decrypt", "-i", "/identities/recovery")
	cmd.Stdin = bytes.NewReader(ciphertext)
	raw, err := cmd.Output()
	if err != nil || json.Unmarshal(raw, out) != nil {
		t.Fatal("private copy could not be authenticated")
	}
}

func (cut drillInventory) matches(current map[string]drillBinding, bodies map[string][]byte) bool {
	if len(cut.Bindings) == 0 || len(cut.Bindings) != len(cut.Digests) {
		return false
	}
	for key, binding := range cut.Bindings {
		if binding.Media == "" || binding != current[key] || len(bodies[key]) != drillObjectSize ||
			sha256.Sum256(bodies[key]) != cut.Digests[key] {
			return false
		}
	}
	return true
}

func TestDrillRejectsChangedBindingOrBytes(t *testing.T) {
	const key = "processed/" + liveGeneration
	body := make([]byte, drillObjectSize)
	original := drillBinding{Media: "demo", Owner: drillOther, Case: drillControl}
	cut := drillInventory{
		Bindings: map[string]drillBinding{key: original},
		Digests:  map[string][32]byte{key: sha256.Sum256(body)},
	}
	current := map[string]drillBinding{key: original}
	snapshot := map[string][]byte{key: body}
	if !cut.matches(current, snapshot) {
		t.Fatal("rejected an unchanged derivative")
	}
	if cut.matches(nil, snapshot) || cut.matches(current, nil) {
		t.Fatal("accepted missing approval or missing bytes")
	}
	replaced := original
	replaced.Media = "replacement"
	if cut.matches(map[string]drillBinding{key: replaced}, snapshot) {
		t.Fatal("accepted a different attachment with the same key")
	}
	body[0]++
	if cut.matches(current, snapshot) {
		t.Fatal("accepted different bytes of the same size")
	}
}

func recoverDrillMedia(t *testing.T, db *pgxpool.Pool, write bool) {
	var cut drillInventory
	openDrillCopy(t, drillInventoryName(t), os.Getenv("ASOS_INVENTORY_SHA256"), &cut)
	if len(cut.Checkpoint) != 64 || cut.Checkpoint != os.Getenv("DELETION_JOURNAL_CHECKPOINT_SHA256") ||
		len(cut.Database) != 64 || cut.Database != os.Getenv("BACKUP_EXPECTED_SHA256") || cut.Snapshot != os.Getenv("ASOS_OBJECT_SHA256") {
		t.Fatal("inventory does not match the selected cutoff and archives")
	}
	var bodies map[string][]byte
	openDrillCopy(t, "snapshot", cut.Snapshot, &bodies)
	if len(cut.Bindings) != 2 || len(bodies) != 8 || cut.Bindings["processed/"+liveGeneration].Media == "" ||
		cut.Bindings["preview/"+liveGeneration] != cut.Bindings["processed/"+liveGeneration] {
		t.Fatal("expected exactly one retained DEMO generation at cutoff")
	}
	// Check the complete generation before the first immutable write.
	if !cut.matches(retainedDrillObjects(t, db), bodies) {
		t.Fatal("private derivative changed or no longer authorized")
	}
	store := drillStore(t)
	for key, data := range bodies {
		_, allowed := cut.Bindings[key]
		if write && allowed && store.PutImmutable(t.Context(), key, "image/jpeg", data) != nil {
			t.Fatal("could not restore an approved derivative")
		}
		got, err := store.Read(t.Context(), key, drillObjectSize)
		if allowed && (err != nil || sha256.Sum256(got) != cut.Digests[key]) || !allowed && !errors.Is(err, contract.ErrObjectMissing) {
			t.Fatal("private object reconciliation failed")
		}
	}
}

func cleanDrillMedia(t *testing.T, db *pgxpool.Pool) {
	worker := mediaPG.NewWorker(db, drillStore(t), nil)
	for range 8 {
		found, err := worker.Cleanup.Next(t.Context())
		if err != nil {
			t.Fatal("could not drain the DEMO object tombstones")
		}
		if !found {
			break
		}
	}
	assertDrill(t, db, "SELECT count(*)=0 FROM public.media_object_cleanup WHERE case_id=$1", drillCase)
}
