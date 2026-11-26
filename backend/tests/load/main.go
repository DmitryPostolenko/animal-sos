// Command pilot drives only the dedicated, private Compose project in compose.yaml.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	clients = 50
	rounds  = 30
	region  = "30000000-0000-4000-8000-000000000001"
	api     = "http://api:8080/api/v1"
)

var httpClient = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{MaxIdleConns: clients, MaxIdleConnsPerHost: clients},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func caseID(n int) string  { return fmt.Sprintf("20000000-0000-4000-8000-%012d", n) }
func actorID(n int) string { return fmt.Sprintf("10000000-0000-4000-8000-%012d", n+1) }
func newID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6], b[8] = b[6]&15|64, b[8]&63|128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func sessions(ctx context.Context, db *pgx.Conn) ([]string, error) {
	tokens := make([]string, clients)
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		for i := range tokens {
			var secret [32]byte
			rand.Read(secret[:])
			tokens[i] = base64.RawURLEncoding.EncodeToString(secret[:])
			digest := sha256.Sum256([]byte(tokens[i]))
			_, err := tx.Exec(ctx, `WITH family AS (
                INSERT INTO identity_families(account_id) VALUES ($1) RETURNING id)
                INSERT INTO identity_sessions(family_id,access_digest,refresh_digest,access_expires_at,refresh_expires_at)
                SELECT id,$2,sha256(uuid_send(gen_random_uuid())),now()+interval '10 minutes',now()+interval '20 minutes' FROM family`,
				actorID(i), digest[:])
			if err != nil {
				return err
			}
		}
		return nil
	})
	return tokens, err
}

type reply struct {
	status  int
	body    []byte
	cache   string
	latency time.Duration
	ended   time.Time
}

func call(ctx context.Context, method, path, token, ifMatch string, body any) (reply, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return reply{}, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, api+path, reader)
	if err != nil {
		return reply{}, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if method == "POST" {
		req.Header.Set("Idempotency-Key", newID())
	}
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	start := time.Now()
	res, err := httpClient.Do(req)
	if err != nil {
		return reply{}, errors.New("local HTTP request failed")
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	end := time.Now()
	return reply{res.StatusCode, data, res.Header.Get("Cache-Control"), end.Sub(start), end}, err
}
func (r reply) expect(status int) error {
	if r.status == status {
		return nil
	}
	var problem struct{ Error struct{ Code string } }
	json.Unmarshal(r.body, &problem)
	return fmt.Errorf("HTTP %d (%s), want %d", r.status, problem.Error.Code, status)
}
func publication() any {
	return map[string]any{"client_request_id": newID(), "ugc_rules_version": "demo-ugc-v1", "animal_type": "dog", "situation": "injured",
		"observed_at": time.Now().UTC().Add(-time.Minute), "observations": []string{"cannot_stand"}, "urgency": "standard",
		"location":         map[string]any{"lat": -37.50321, "lon": -144.50234, "source": "manual"},
		"private_landmark": "DEMO private landmark", "description": "DEMO private observation", "reporter_is_nearby": true}
}

func p95(values []time.Duration) time.Duration {
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	return values[(95*len(values)+99)/100-1]
}
func latencyGate(name string, values []time.Duration, expected int, limit time.Duration) error {
	if len(values) != expected {
		return fmt.Errorf("%s samples=%d want=%d", name, len(values), expected)
	}
	p := p95(values)
	fmt.Printf("%s samples=%d p95_ms=%.3f limit_ms=%d\n", name, len(values), float64(p)/float64(time.Millisecond), limit.Milliseconds())
	if p >= limit {
		return fmt.Errorf("%s p95 threshold exceeded", name)
	}
	return nil
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if len(os.Args) != 2 || (os.Args[1] != "foreground" && os.Args[1] != "stress" && os.Args[1] != "claims") {
		return errors.New("expected foreground, stress or claims")
	}
	db, err := pgx.Connect(ctx, "postgres://animalsos:animalsos-local-dev@postgres:5432/asos_load?sslmode=disable")
	if err != nil {
		return err
	}
	defer db.Close(ctx)
	var total, open, profiles int
	err = db.QueryRow(ctx, `SELECT count(*),count(*) FILTER (WHERE status='open'),(SELECT count(*) FROM responder_profiles) FROM cases`).Scan(&total, &open, &profiles)
	if err != nil {
		return err
	}
	if os.Args[1] != "claims" && (total != 10000 || open != 1000 || profiles != 500) {
		return errors.New("unexpected initial case/responder counts")
	}
	tokens, err := sessions(ctx, db)
	if err != nil {
		return err
	}
	if os.Args[1] == "claims" {
		return raceClaims(ctx, db, tokens)
	}
	fmt.Printf("initial cases=%d open=%d responder_profiles=%d\n", total, open, profiles)
	return workload(ctx, db, tokens, os.Args[1])
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
