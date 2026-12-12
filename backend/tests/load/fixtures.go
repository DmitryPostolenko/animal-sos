package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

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

func publication() any {
	return map[string]any{"client_request_id": newID(), "ugc_rules_version": "demo-ugc-v1", "animal_type": "dog", "situation": "injured",
		"observed_at": time.Now().UTC().Add(-time.Minute), "observations": []string{"cannot_stand"}, "urgency": "standard",
		"location":         map[string]any{"lat": -37.50321, "lon": -144.50234, "source": "manual"},
		"private_landmark": "DEMO private landmark", "description": "DEMO private observation", "reporter_is_nearby": true}
}
