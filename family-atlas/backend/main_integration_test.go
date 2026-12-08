package main

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Run with FAMILY_TEST_DATABASE_URL against a disposable database that has
// database/migrations/00001_family_atlas.sql applied. The test rolls back all
// writes and never uses the production connection unless explicitly supplied.
func TestFamilyMembershipAuthorizationIntegration(t *testing.T) {
	url := os.Getenv("FAMILY_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("FAMILY_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Ping(ctx); err != nil {
		t.Fatal(err)
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	var activeUser, inactiveUser, activeMembership string
	if err := tx.QueryRow(ctx, `SELECT gen_random_uuid()::text, gen_random_uuid()::text, gen_random_uuid()::text`).Scan(&activeUser, &inactiveUser, &activeMembership); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO family_memberships (id, erman_user_id, status, role) VALUES ($1::uuid, $2::uuid, 'active', 'family_admin'), (gen_random_uuid(), $3::uuid, 'suspended', 'family_viewer')`, activeMembership, activeUser, inactiveUser); err != nil {
		t.Fatal(err)
	}

	var gotMembership, gotRole string
	err = tx.QueryRow(ctx, `SELECT id::text, role::text FROM family_memberships WHERE erman_user_id=$1::uuid AND status='active'`, activeUser).Scan(&gotMembership, &gotRole)
	if err != nil || gotMembership != activeMembership || gotRole != "family_admin" {
		t.Fatalf("active membership lookup = (%q, %q), err=%v", gotMembership, gotRole, err)
	}
	if err := tx.QueryRow(ctx, `SELECT id::text FROM family_memberships WHERE erman_user_id=$1::uuid AND status='active'`, inactiveUser).Scan(new(string)); err != pgx.ErrNoRows {
		t.Fatalf("suspended membership lookup error = %v, want pgx.ErrNoRows", err)
	}
}
