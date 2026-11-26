package integration

import (
	"net/http"
	"os"
	"testing"
)

func TestDeletionReadProjections(t *testing.T) {
	if os.Getenv("ASOS_DELETION_READS") != "1" {
		t.Skip("requires disposable PostGIS, Mailpit and staff API")
	}
	f := newCaseTestFixture(t, true)
	ownerID, access := f.reporter(t)
	publication := f.publication(t)
	item := f.assertPublished(t, f.createCase(publication, access, newID(t)), ownerID, publication)
	job, foreignJob := newID(t), newID(t)
	f.exec(t, `INSERT INTO public.deletion_jobs (id,case_id,region_id,requested_at,cleanup_due_at,available_at)
		VALUES ($1,$2,$3,clock_timestamp(),clock_timestamp()+interval '30 days',clock_timestamp())`,
		job, item.ID, f.regionID)
	otherID, _ := f.reporter(t)
	f.exec(t, `INSERT INTO public.deletion_jobs (id,account_id,requested_at,cleanup_due_at,available_at)
		VALUES ($1,$2,clock_timestamp(),clock_timestamp()+interval '30 days',clock_timestamp())`, foreignJob, otherID)

	staff, session := f.moderationStaff(t)
	type jobPage struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	rows := decode[jobPage](t, staff.staff(http.MethodGet, "/deletion-jobs?status=requested", nil, session, ""), http.StatusOK)
	if len(rows.Items) != 1 || rows.Items[0].ID != job {
		t.Fatal("deletion queue showed a job without a current regional grant")
	}
	f.exec(t, `UPDATE public.cases SET deletion_requested_at=clock_timestamp(),visibility='hidden',moderation_state='hidden' WHERE id=$1`, item.ID)
	path := "/cases/" + item.ID
	wantError(t, f.api(http.MethodGet, path, nil, access, ""), http.StatusNotFound, "NOT_FOUND")
	staffView := decode[caseObject](t, staff.staff(http.MethodGet, path, nil, session, ""), http.StatusOK)
	for _, name := range []string{"location", "location_updated_at", "description", "private_landmark"} {
		if string(staffView[name]) != "null" {
			t.Fatalf("staff retained a private %s value after the deletion marker", name)
		}
	}
}
