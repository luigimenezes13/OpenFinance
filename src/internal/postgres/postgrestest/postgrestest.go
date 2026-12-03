// Package postgrestest gives each test a database of its own.
package postgrestest

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/postgres"
)

// New returns a database with the current schema, dropped when the test ends.
func New(t testing.TB) *sql.DB {
	t.Helper()
	db := NewEmpty(t)
	if _, err := postgres.Migrate(t.Context(), db); err != nil {
		t.Fatalf("postgres.Migrate() error = %v", err)
	}
	return db
}

// NewEmpty returns a database without tables on the TEST_DATABASE_URL server.
// Without the variable the test is skipped, except in CI, where it fails.
func NewEmpty(t testing.TB) *sql.DB {
	t.Helper()
	server := os.Getenv("TEST_DATABASE_URL")
	if server == "" && os.Getenv("CI") != "" {
		t.Fatal("TEST_DATABASE_URL is not set")
	}
	if server == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	u, err := url.Parse(server)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	admin := open(t, server)

	name := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.ExecContext(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database %s: %v", name, err)
	}
	t.Cleanup(func() {
		// t.Context is already canceled during cleanup.
		if _, err := admin.ExecContext(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop database %s: %v", name, err)
		}
	})

	u.Path = "/" + name
	return open(t, u.String())
}

func open(t testing.TB, url string) *sql.DB {
	t.Helper()
	db, err := postgres.Open(t.Context(), url)
	if err != nil {
		t.Fatalf("postgres.Open() error = %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
