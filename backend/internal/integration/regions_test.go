package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	regions "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/wiring/postgres"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type regionalPage[T any] struct {
	Items []T     `json:"items"`
	Next  *string `json:"next_cursor"`
}

type regionView struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Enabled    bool        `json:"enabled"`
	Polygon    geo.Polygon `json:"polygon"`
	Hours      geo.Hours   `json:"operator_hours"`
	GridM      int         `json:"public_grid_m"`
	MaxRadiusM int         `json:"responder_radius_max_m"`
}

type contactView struct {
	ID           string    `json:"id"`
	RegionID     string    `json:"region_id"`
	Name         string    `json:"name"`
	URL          *string   `json:"url"`
	Verification string    `json:"verification_status"`
	Hours        geo.Hours `json:"hours"`
	IsDemo       *bool     `json:"is_demo"`
}

const (
	regionalFixtureReason = "Synthetic source verification and directory policy"
	regionalFixtureURL    = "https://wildlife.example.invalid/directory-test"
	regionalUpdatedURL    = "https://wildlife.example.invalid/updated-directory-test"
)

func TestRegionalCoverageIntegration(t *testing.T) {
	if os.Getenv("ASOS_REGION_INTEGRATION") != "1" {
		t.Skip("requires the isolated Compose admin, API, PostGIS and Mailpit services")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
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

	adminEmail, adminID := f.staffAccount(t)
	// Bootstrap is covered by the staff suite. Provision a separate synthetic
	// grant so this suite can also run in a fresh Compose project by itself.
	f.exec(t, "INSERT INTO public.staff_grants (account_id, role) VALUES ($1, 'admin')", adminID)
	admin, adminFactor, _ := f.enrollStaff(t, adminEmail, adminID)
	region, disabled := f.createRegionalFixtures(t, admin, adminFactor)
	modEmail, modID := f.staffAccount(t)
	rolePath := "/staff/" + modID + "/roles"
	grant := decode[staffGrantFixture](t, f.staff(http.MethodPost, rolePath, map[string]any{
		"role": "moderator", "region_id": region.ID, "reason": regionalFixtureReason,
	}, admin, newID(t)), http.StatusCreated)
	moderator, modFactor, _ := f.enrollStaff(t, modEmail, modID)

	point := geo.Point{Lat: 10.223456, Lon: 20.223456}
	t.Run("public policy and polygon coverage", func(t *testing.T) {
		f.assertPublicRegion(t, region)
		f.assertPublicRegion(t, disabled)
		f.assertRegionalConfig(t, region.ID, disabled.ID)
		f.testRegionalValidation(t, region.ID, disabled.ID, point)
	})
	t.Run("PostGIS distance cap and private point projection", func(t *testing.T) {
		f.testSpatialPolicies(t, region.ID, point)
	})
	t.Run("guest and mobile geocoder behavior", func(t *testing.T) {
		f.testRegionalGeocoder(t, region.ID, point)
	})
	t.Run("provider deadline preserves coverage and shares the geocoding limit", func(t *testing.T) {
		f.testRegionalProviderTimeout(t, region.ID, point)
	})
	t.Run("scoped directory and contact lifecycle", func(t *testing.T) {
		f.testRegionalContacts(t, region, disabled, admin, moderator, modFactor, rolePath+"/"+grant.ID)
	})
	t.Run("reactivation resumes only missed current matching", func(t *testing.T) {
		f.testRegionReactivation(t, admin)
	})
	t.Run("disabling coverage and replay requires current authorization", func(t *testing.T) {
		body := map[string]any{"enabled": false, "reason": regionalFixtureReason}
		key := newID(t)
		path := "/regions/" + region.ID
		changed := decode[regionView](t, f.staff(http.MethodPatch, path, body, admin, key), http.StatusOK)
		if changed.Enabled || changed.ID != region.ID || !reflect.DeepEqual(changed.Polygon, region.Polygon) {
			t.Fatal("disabling a region changed unrelated settings")
		}
		f.staff(http.MethodPatch, path, body, admin, key).want(t, http.StatusOK)
		f.assertPublicRegion(t, changed)
		f.assertRegionalConfig(t, "", region.ID)
		wantError(t, f.api(http.MethodPost, "/geo/validate", map[string]any{"point": point}, "", ""), 400, "OUTSIDE_SERVICE_AREA")
		contacts := decode[regionalPage[contactView]](t, f.api(http.MethodGet, "/regional-contacts?region_id="+region.ID, nil, "", ""), 200)
		if len(contacts.Items) == 0 {
			t.Fatal("disabling coverage hid its published reference directory")
		}
		f.assertRegionalAudit(t, admin, "region", region.ID, region.ID, 3, region.Name)
		f.expireRegionalStepUp(t, admin)
		wantError(t, f.staff(http.MethodPatch, path, body, admin, key), 403, "STAFF_STEP_UP_REQUIRED")
	})
}

func (f staffAuthFixture) createRegionalFixtures(t *testing.T, admin staffCredentials, factor staffMFASetup) (regionView, regionView) {
	t.Helper()
	polygon := geo.Polygon{
		{{Lat: 10, Lon: 20}, {Lat: 10, Lon: 21}, {Lat: 11, Lon: 21}, {Lat: 11, Lon: 20}, {Lat: 10, Lon: 20}},
		{{Lat: 10.4, Lon: 20.4}, {Lat: 10.6, Lon: 20.4}, {Lat: 10.6, Lon: 20.6}, {Lat: 10.4, Lon: 20.6}, {Lat: 10.4, Lon: 20.4}},
	}
	hours := geo.Hours{{DayOfWeek: 1, OpensAt: "09:00", ClosesAt: "17:00"}}
	body := map[string]any{
		"name": "DEMO Synthetic Coverage", "polygon": polygon, "enabled": true,
		"timezone": "Etc/UTC", "locale": "en", "operator_hours": hours,
		"public_grid_m": 1000, "responder_radius_max_m": 2000, "reason": regionalFixtureReason,
	}
	wantError(t, f.staff(http.MethodPost, "/regions", body, admin, newID(t)), 403, "STAFF_STEP_UP_REQUIRED")
	f.regionalStepUp(t, admin, factor)
	wantError(t, f.staff(http.MethodPost, "/regions", body, staffCredentials{cookie: admin.cookie}, newID(t)), 403, "CSRF_INVALID")

	key := newID(t)
	// Both rings pass shape checks, but PostGIS rejects an exterior hole.
	body["polygon"] = geo.Polygon{
		polygon[0],
		{{Lat: 12, Lon: 22}, {Lat: 12, Lon: 23}, {Lat: 13, Lon: 23}, {Lat: 13, Lon: 22}, {Lat: 12, Lon: 22}},
	}
	wantError(t, f.staff(http.MethodPost, "/regions", body, admin, key), 400, "VALIDATION_FAILED")
	body["polygon"] = polygon
	// The rejected change did not consume the key or record a successful write.
	region := decode[regionView](t, f.staff(http.MethodPost, "/regions", body, admin, key), http.StatusCreated)
	replay := decode[regionView](t, f.staff(http.MethodPost, "/regions", body, admin, key), http.StatusCreated)
	if region.ID == "" || replay.ID != region.ID || !region.Enabled || region.GridM != 1000 || region.MaxRadiusM != 2000 ||
		!reflect.DeepEqual(region.Polygon, polygon) || !slices.Equal(region.Hours, hours) {
		t.Fatal("staff region creation or replay lost policy fields")
	}
	body["name"] = "DEMO Disabled Coverage"
	body["enabled"] = false
	wantError(t, f.staff(http.MethodPost, "/regions", body, admin, key), 409, "IDEMPOTENCY_KEY_REUSED")
	delete(body, "public_grid_m")
	delete(body, "responder_radius_max_m")
	disabledKey := newID(t)
	disabled := decode[regionView](t, f.staff(http.MethodPost, "/regions", body, admin, disabledKey), http.StatusCreated)
	body["public_grid_m"], body["responder_radius_max_m"] = 500, 50000
	defaultReplay := decode[regionView](t, f.staff(http.MethodPost, "/regions", body, admin, disabledKey), http.StatusCreated)
	if disabled.Enabled || disabled.ID == "" || disabled.ID == region.ID || disabled.GridM != 500 || disabled.MaxRadiusM != 50000 ||
		defaultReplay.ID != disabled.ID || defaultReplay.GridM != disabled.GridM || defaultReplay.MaxRadiusM != disabled.MaxRadiusM {
		t.Fatal("omitted defaults and explicit defaults did not produce the same replayed region")
	}

	hours = geo.Hours{{DayOfWeek: 2, OpensAt: "10:00", ClosesAt: "16:00"}}
	updated := decode[regionView](t, f.staff(http.MethodPatch, "/regions/"+region.ID, map[string]any{
		"operator_hours": hours, "reason": regionalFixtureReason,
	}, admin, newID(t)), 200)
	if updated.ID != region.ID || !updated.Enabled || !slices.Equal(updated.Hours, hours) ||
		updated.GridM != region.GridM || updated.MaxRadiusM != region.MaxRadiusM {
		t.Fatal("staff region patch did not apply its operator schedule")
	}
	return updated, disabled
}

func (f fixture) assertPublicRegion(t *testing.T, expected regionView) {
	t.Helper()
	reply := f.api(http.MethodGet, "/regions?limit=100", nil, "", "")
	page := decode[regionalPage[regionView]](t, reply, 200)
	for _, item := range page.Items {
		if item.ID == expected.ID {
			if item.Enabled != expected.Enabled || item.Name != expected.Name || !reflect.DeepEqual(item.Polygon, expected.Polygon) ||
				!slices.Equal(item.Hours, expected.Hours) {
				t.Fatal("public region did not reflect persisted geometry, schedule and enablement")
			}
			for _, field := range []string{`"policy_config"`, `"public_grid_m"`, `"responder_radius_max_m"`} {
				if bytes.Contains(reply.body, []byte(field)) {
					t.Fatal("public regions exposed an internal policy field")
				}
			}
			return
		}
	}
	t.Fatal("public regions omitted a configured region")
}

func (f fixture) assertRegionalConfig(t *testing.T, enabledID, disabledID string) {
	t.Helper()
	config := decode[struct {
		Mode    string          `json:"service_mode"`
		Message *string         `json:"service_message_key"`
		Enabled []string        `json:"enabled_region_ids"`
		Flags   map[string]bool `json:"flags"`
	}](t, f.api(http.MethodGet, "/config", nil, "", ""), 200)
	if config.Mode != "read_only" || config.Message == nil || *config.Message == "" ||
		slices.Contains(config.Enabled, disabledID) || (enabledID != "" && !slices.Contains(config.Enabled, enabledID)) {
		t.Fatal("config did not distinguish effective read-only mode from regional enablement")
	}
	for _, flag := range []string{"reports_enabled", "geocoding_enabled"} {
		if enabled, present := config.Flags[flag]; !present || enabled {
			t.Fatal("config did not report the effective feature flags")
		}
	}
}

func (f fixture) testRegionalValidation(t *testing.T, regionID, disabledID string, point geo.Point) {
	for _, tc := range []struct {
		name, region, errorCode string
		point                   any
	}{
		{name: "infer enabled region", point: point},
		{name: "matching requested region", region: regionID, point: point},
		{name: "outer boundary", region: regionID, point: geo.Point{Lat: 10, Lon: 20.25}},
		{name: "hole boundary", region: regionID, point: geo.Point{Lat: 10.4, Lon: 20.5}},
		{name: "hole interior", region: regionID, point: geo.Point{Lat: 10.5, Lon: 20.5}, errorCode: "OUTSIDE_SERVICE_AREA"},
		{name: "swapped latitude and longitude", region: regionID, point: geo.Point{Lat: point.Lon, Lon: point.Lat}, errorCode: "OUTSIDE_SERVICE_AREA"},
		{name: "disabled region", region: disabledID, point: point, errorCode: "OUTSIDE_SERVICE_AREA"},
		{name: "unknown region", region: newID(t), point: point, errorCode: "OUTSIDE_SERVICE_AREA"},
		{name: "missing longitude", point: map[string]int{"lat": 10}, errorCode: "VALIDATION_FAILED"},
		{name: "duplicate latitude", point: json.RawMessage(`{"lat":11,"lat":10.2,"lon":20.2}`), errorCode: "VALIDATION_FAILED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{"point": tc.point}
			if tc.region != "" {
				body["region_id"] = tc.region
			}
			reply := f.api(http.MethodPost, "/geo/validate", body, "", "")
			if tc.errorCode != "" {
				wantError(t, reply, 400, tc.errorCode)
				return
			}
			resolved := decode[map[string]string](t, reply, 200)
			if len(resolved) != 1 || resolved["region_id"] != regionID {
				t.Fatal("point validation returned the wrong coverage or exposed the point")
			}
		})
	}
}

func (f fixture) testSpatialPolicies(t *testing.T, regionID string, point geo.Point) {
	var id pgtype.UUID
	if err := id.Scan(regionID); err != nil {
		t.Fatal("invalid regional fixture ID")
	}
	near := geo.Point{Lat: point.Lat, Lon: point.Lon + 0.001}
	far := geo.Point{Lat: point.Lat, Lon: point.Lon + 0.01}
	for _, tc := range []struct {
		point  geo.Point
		radius int
		within bool
	}{
		{point: near, radius: 999},
		{point: near, radius: 1000, within: true},
		{point: far, radius: 1000},
		{point: far, radius: 2000, within: true},
		{point: far, radius: 2001},
	} {
		within, err := regions.Spatial(f.db).Within(f.ctx, value.ID(id), point, tc.point, tc.radius)
		if err != nil || within != tc.within {
			t.Fatalf("unexpected PostGIS result at radius %d meters", tc.radius)
		}
	}
	projected, err := regions.Spatial(f.db).PublicPoint(f.ctx, value.ID(id), point, false)
	if err != nil || projected == nil || *projected == point || !projected.Valid() {
		t.Fatal("regional projection exposed the exact point or returned an invalid point")
	}
	sameCell := geo.Point{Lat: point.Lat + 0.000001, Lon: point.Lon + 0.000001}
	projectedAgain, err := regions.Spatial(f.db).PublicPoint(f.ctx, value.ID(id), sameCell, false)
	if err != nil || projectedAgain == nil || *projectedAgain != *projected {
		t.Fatal("nearby points in the same privacy grid cell exposed different projections")
	}
	// The synthetic region starts at longitude 20. The nearest kilometre
	// grid point is just west of its boundary.
	edge := geo.Point{Lat: 10.25, Lon: 20.0001}
	spatial := regions.Spatial(f.db)
	if _, err := spatial.Region(f.ctx, edge, value.ID(id)); err != nil {
		t.Fatal("edge fixture outside coverage")
	}
	if p, err := spatial.PublicPoint(f.ctx, value.ID(id), edge, false); err != nil || p != nil {
		t.Fatal("projected point escaped coverage")
	}
	sensitive, err := regions.Spatial(f.db).PublicPoint(f.ctx, value.ID(id), point, true)
	if err != nil || sensitive != nil {
		t.Fatal("a sensitive location produced a public point")
	}
}

func (f fixture) testRegionalGeocoder(t *testing.T, regionID string, point geo.Point) {
	policy := decode[struct {
		Terms   string `json:"terms_version"`
		Privacy string `json:"privacy_version"`
	}](t, f.api(http.MethodGet, "/config", nil, "", ""), 200)
	if policy.Terms == "" || policy.Privacy == "" {
		t.Fatal("public config omitted the mobile sign-in policy")
	}
	f.terms, f.privacy = policy.Terms, policy.Privacy
	session := f.signIn(t, demoEmail(t), "")
	for _, path := range []string{"/geo/search", "/geo/reverse"} {
		wantError(t, f.api(http.MethodPost, path, map[string]any{}, "", ""), 401, "AUTH_REQUIRED")
	}
	search := map[string]any{"query": "DEMO synthetic square", "region_id": regionID, "locale": "en"}
	reverse := map[string]any{"point": point, "region_id": regionID, "locale": "en"}
	wantError(t, f.api(http.MethodPost, "/geo/search", search, session.Access, ""), 503, "PROVIDER_UNAVAILABLE")
	wantError(t, f.api(http.MethodPost, "/geo/reverse", reverse, session.Access, ""), 503, "PROVIDER_UNAVAILABLE")
	search["query"] = " a "
	wantError(t, f.api(http.MethodPost, "/geo/search", search, session.Access, ""), 400, "VALIDATION_FAILED")
	reverse["point"] = geo.Point{Lat: point.Lon, Lon: point.Lat}
	wantError(t, f.api(http.MethodPost, "/geo/reverse", reverse, session.Access, ""), 400, "OUTSIDE_SERVICE_AREA")
	f.api(http.MethodPost, "/auth/logout", nil, session.Access, "").want(t, 204)
	wantError(t, f.api(http.MethodPost, "/geo/reverse", reverse, session.Access, ""), 401, "AUTH_REQUIRED")
}

type waitingGeocoder struct {
	searchDeadline time.Duration
	searchError    error
	reverseCalls   int
}

func (g *waitingGeocoder) Search(ctx context.Context, _ string, _ string, _ geo.Bounds, _ int) ([]geo.Result, error) {
	deadline, _ := ctx.Deadline()
	g.searchDeadline = time.Until(deadline)
	<-ctx.Done()
	g.searchError = ctx.Err()
	return nil, errors.New("synthetic private provider failure")
}

func (g *waitingGeocoder) Reverse(_ context.Context, _ geo.Point, _ string) (*geo.Result, error) {
	g.reverseCalls++
	return nil, nil
}

func (f staffAuthFixture) testRegionalProviderTimeout(t *testing.T, regionID string, point geo.Point) {
	_, accountID := f.staffAccount(t)
	var account pgtype.UUID
	if err := account.Scan(accountID); err != nil {
		t.Fatal("invalid geocoding fixture account")
	}
	// Keep the fixture in the same quota bucket even if the clock crosses a
	// minute boundary between the timed-out search and the reverse request.
	f.exec(t, `
		INSERT INTO public.geocoding_limits (account_id, bucket_start, request_count)
		VALUES ($1, date_trunc('minute', statement_timestamp()) + interval '1 minute', 29)`, account)

	provider := &waitingGeocoder{}
	router := gin.New()
	regions.New(f.db, func(context.Context, identity.Credentials) (value.ID, error) {
		return value.ID(account), nil
	}, [32]byte{}, provider).Register(router.Group("/api/v1"))
	post := func(path string, body map[string]any) response {
		payload, err := json.Marshal(body)
		if err != nil {
			return response{err: err}
		}
		req := httptest.NewRequestWithContext(f.ctx, http.MethodPost, "/api/v1"+path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		reply := httptest.NewRecorder()
		router.ServeHTTP(reply, req)
		return response{status: reply.Code, header: reply.Header(), body: reply.Body.Bytes()}
	}

	query := "DEMO synthetic private search text"
	search := post("/geo/search", map[string]any{"query": query, "region_id": regionID, "locale": "en"})
	wantError(t, search, 503, "PROVIDER_UNAVAILABLE")
	if !errors.Is(provider.searchError, context.DeadlineExceeded) ||
		provider.searchDeadline <= 0 || provider.searchDeadline > 2*time.Second {
		t.Fatal("search did not receive the provider's shorter deadline")
	}
	if bytes.Contains(search.body, []byte(query)) || bytes.Contains(search.body, []byte("synthetic private provider failure")) {
		t.Fatal("provider timeout echoed private input or the provider error")
	}

	reverse := post("/geo/reverse", map[string]any{"point": point, "region_id": regionID, "locale": "en"})
	wantError(t, reverse, 429, "RATE_LIMITED")
	if reverse.header.Get("Retry-After") == "" || provider.reverseCalls != 0 {
		t.Fatal("reverse did not share the account's search quota")
	}
	resolved := decode[map[string]string](t, post("/geo/validate", map[string]any{"point": point}), 200)
	if resolved["region_id"] != regionID {
		t.Fatal("the provider timeout prevented independent pin validation")
	}
}

func (f staffAuthFixture) testRegionalContacts(
	t *testing.T, region, other regionView, admin, moderator staffCredentials, factor staffMFASetup, grantPath string,
) {
	regions := decode[regionalPage[regionView]](t, f.staff(http.MethodGet, "/regions?limit=1", nil, moderator, ""), 200)
	if len(regions.Items) != 1 || regions.Items[0].ID != region.ID || regions.Next != nil {
		t.Fatal("staff regions were paginated before scoping")
	}
	wantError(t, f.staff(http.MethodPatch, "/regions/"+region.ID, map[string]any{
		"enabled": false, "reason": regionalFixtureReason,
	}, moderator, newID(t)), 403, "ACCESS_DENIED")

	now := time.Now().UTC().Truncate(time.Second)
	hours := geo.Hours{{DayOfWeek: 4, OpensAt: "11:00", ClosesAt: "15:00"}}
	body := map[string]any{
		"region_id": region.ID, "category": "wildlife", "capabilities": []string{"wildlife_handling"},
		"name": "Synthetic Wildlife Directory Fixture", "organization_name": nil,
		"phone": nil, "url": regionalFixtureURL, "hours": hours,
		"verified_at": now.Add(-2 * time.Hour), "expires_at": now.Add(time.Hour),
		"reason": regionalFixtureReason,
	}
	createKey := newID(t)
	current := decode[contactView](t, f.staff(http.MethodPost, "/contacts", body, moderator, createKey), 201)
	if current.ID == "" || current.RegionID != region.ID || current.Verification != "current" ||
		current.IsDemo == nil || *current.IsDemo || !slices.Equal(current.Hours, hours) {
		t.Fatal("staff contact did not preserve its scope, hours and verification")
	}
	replay := decode[contactView](t, f.staff(http.MethodPost, "/contacts", body, moderator, createKey), 201)
	if replay.ID != current.ID {
		t.Fatal("contact creation replay did not resolve the original entry")
	}
	body["name"] = "Synthetic Expired Directory Fixture"
	body["expires_at"] = now.Add(-time.Hour)
	wantError(t, f.staff(http.MethodPost, "/contacts", body, moderator, createKey), 409, "IDEMPOTENCY_KEY_REUSED")
	expired := decode[contactView](t, f.staff(http.MethodPost, "/contacts", body, moderator, newID(t)), 201)
	body["name"] = "DEMO Excluded Directory Fixture"
	demo := decode[contactView](t, f.staff(http.MethodPost, "/contacts", body, moderator, newID(t)), 201)
	if demo.IsDemo == nil || !*demo.IsDemo {
		t.Fatal("staff response omitted the contact's DEMO status")
	}
	body["name"] = "Synthetic Transport Directory Fixture"
	body["category"], body["capabilities"] = "transport", []string{"transport"}
	transport := decode[contactView](t, f.staff(http.MethodPost, "/contacts", body, moderator, newID(t)), 201)
	body["region_id"] = other.ID
	wantError(t, f.staff(http.MethodPost, "/contacts", body, moderator, newID(t)), 403, "ACCESS_DENIED")
	foreign := decode[contactView](t, f.staff(http.MethodPost, "/contacts", body, admin, newID(t)), 201)

	wantError(t, f.staff(http.MethodGet, "/contacts?region_id="+other.ID, nil, moderator, ""), 403, "ACCESS_DENIED")
	scopedPath := "/contacts?category=transport&limit=1"
	scoped := decode[regionalPage[contactView]](t, f.staff(http.MethodGet, scopedPath, nil, moderator, ""), 200)
	if len(scoped.Items) != 1 || scoped.Items[0].ID != transport.ID || scoped.Next != nil {
		t.Fatal("staff directory scope and category were not applied before pagination")
	}

	publicPath := "/regional-contacts?region_id=" + region.ID
	filteredPath := publicPath + "&category=wildlife&capability=wildlife_handling&limit=1"
	first := decode[regionalPage[contactView]](t, f.api(http.MethodGet, filteredPath, nil, "", ""), 200)
	if len(first.Items) != 1 || first.Next == nil {
		t.Fatal("public contact pagination omitted the first item or cursor")
	}
	cursor := "&cursor=" + url.QueryEscape(*first.Next)
	second := decode[regionalPage[contactView]](t, f.api(http.MethodGet, filteredPath+cursor, nil, "", ""), 200)
	if len(second.Items) != 1 || second.Next != nil || first.Items[0].ID >= second.Items[0].ID {
		t.Fatal("public contact pagination repeated an item, skipped ordering or leaked another entry")
	}
	for _, item := range []contactView{first.Items[0], second.Items[0]} {
		if item.IsDemo != nil || item.RegionID != region.ID || !slices.Equal(item.Hours, hours) {
			t.Fatal("public contact exposed staff status or lost its public hours and scope")
		}
		switch item.ID {
		case current.ID:
			if item.Verification != "current" {
				t.Fatal("public contact omitted current verification")
			}
		case expired.ID:
			if item.Verification != "expired" {
				t.Fatal("public contact omitted expired verification")
			}
		default:
			t.Fatal("public directory included a DEMO or unrelated contact")
		}
	}
	mismatch := decode[regionalPage[contactView]](t, f.api(http.MethodGet, publicPath+"&category=wildlife&capability=transport", nil, "", ""), 200)
	if len(mismatch.Items) != 0 || mismatch.Next != nil {
		t.Fatal("the public directory ignored its capability filter")
	}
	wantError(t, f.api(http.MethodGet, publicPath+"&category=transport"+cursor, nil, "", ""), 400, "VALIDATION_FAILED")
	wantError(t, f.api(http.MethodGet, "/regional-contacts?region_id="+newID(t), nil, "", ""), 404, "NOT_FOUND")

	wantError(t, f.staff(http.MethodPatch, "/contacts/"+expired.ID, map[string]any{
		"expires_at": now.Add(time.Hour), "reason": regionalFixtureReason,
	}, moderator, newID(t)), 400, "VALIDATION_FAILED")
	path := "/contacts/" + current.ID
	wantError(t, f.staff(http.MethodPatch, path, map[string]any{
		"verified_at": now.Add(-3 * time.Hour), "expires_at": now.Add(2 * time.Hour),
		"reason": regionalFixtureReason,
	}, moderator, newID(t)), 400, "VALIDATION_FAILED")
	patch := map[string]any{"url": regionalUpdatedURL, "reason": regionalFixtureReason}
	wantError(t, f.staff(http.MethodPatch, path, patch, moderator, newID(t)), 400, "VALIDATION_FAILED")
	patch["verified_at"], patch["expires_at"] = now.Add(-time.Minute), now.Add(2*time.Hour)
	wantError(t, f.staff(http.MethodPatch, "/contacts/"+foreign.ID, patch, moderator, newID(t)), 404, "NOT_FOUND")
	updateKey := newID(t)
	patch["verified_at"] = now.Add(time.Hour)
	wantError(t, f.staff(http.MethodPatch, path, patch, moderator, updateKey), 400, "VALIDATION_FAILED")
	patch["verified_at"] = now.Add(-time.Minute)
	// A rejected future verification must not consume the idempotency key.
	updated := decode[contactView](t, f.staff(http.MethodPatch, path, patch, moderator, updateKey), 200)
	if updated.ID != current.ID || updated.RegionID != region.ID || updated.URL == nil || *updated.URL != regionalUpdatedURL ||
		!slices.Equal(updated.Hours, hours) {
		t.Fatal("contact patch did not preserve scope and untouched fields")
	}
	f.staff(http.MethodPatch, path, patch, moderator, updateKey).want(t, 200)
	published := decode[regionalPage[contactView]](t, f.api(http.MethodGet, publicPath, nil, "", ""), 200)
	if !slices.ContainsFunc(published.Items, func(item contactView) bool {
		return item.ID == current.ID && item.URL != nil && *item.URL == regionalUpdatedURL
	}) {
		t.Fatal("reverified contact details were not published")
	}

	removal := map[string]any{"confirm": true, "reason": regionalFixtureReason}
	removeKey := newID(t)
	wantError(t, f.staff(http.MethodDelete, path, removal, moderator, removeKey), 403, "STAFF_STEP_UP_REQUIRED")
	f.regionalStepUp(t, moderator, factor)
	f.staff(http.MethodDelete, path, removal, moderator, removeKey).want(t, 204)
	f.staff(http.MethodDelete, path, removal, moderator, removeKey).want(t, 204)
	wantError(t, f.staff(http.MethodPatch, path, patch, moderator, updateKey), 404, "NOT_FOUND")

	remainder := decode[regionalPage[contactView]](t, f.api(http.MethodGet, filteredPath, nil, "", ""), 200)
	if len(remainder.Items) != 1 || remainder.Items[0].ID != expired.ID || remainder.Next != nil {
		t.Fatal("removing a contact did not withdraw it from the public directory")
	}
	f.assertRegionalAudit(t, admin, "contact", current.ID, region.ID, 3, current.Name, regionalFixtureURL, regionalUpdatedURL)

	f.staff(http.MethodDelete, grantPath, removal, admin, newID(t)).want(t, 204)
	wantError(t, f.staff(http.MethodDelete, path, removal, moderator, removeKey), 401, "AUTH_REQUIRED")
}

func (f staffAuthFixture) regionalStepUp(t *testing.T, staff staffCredentials, factor staffMFASetup) {
	t.Helper()
	code := staffTOTP(t, factor.Secret, time.Now().Unix()/30)
	f.staff(http.MethodPost, "/auth/step-up", map[string]string{"code": code}, staff, "").want(t, 200)
}

func (f staffAuthFixture) expireRegionalStepUp(t *testing.T, staff staffCredentials) {
	t.Helper()
	digest := sha256.Sum256([]byte(staff.cookie.Value))
	f.exec(t, "UPDATE public.staff_sessions SET step_up_until = statement_timestamp() - interval '1 second' WHERE token_digest = $1", digest[:])
}

func (f staffAuthFixture) assertRegionalAudit(
	t *testing.T, admin staffCredentials, targetType, targetID, regionID string, count int, private ...string,
) {
	t.Helper()
	path := "/audit?action=change_config&target_type=" + targetType + "&target_id=" + targetID
	reply := f.staff(http.MethodGet, path, nil, admin, "")
	page := decode[staffAuditFixture](t, reply, 200)
	if len(page.Items) != count || page.Next != nil {
		t.Fatalf("expected %d audit events for successful writes, got %d", count, len(page.Items))
	}
	for _, event := range page.Items {
		if event.Action != "change_config" || event.RegionID == nil || *event.RegionID != regionID ||
			event.TargetID == nil || *event.TargetID != targetID || event.Reason == nil || *event.Reason == "" {
			t.Fatal("audit omitted scoped identifiers or a controlled reason")
		}
	}
	for _, value := range append(private, regionalFixtureReason, `"polygon"`, `"phone"`, `"url"`, `"lat"`, `"lon"`) {
		if bytes.Contains(reply.body, []byte(value)) {
			t.Fatal("audit exposed raw input")
		}
	}
}
