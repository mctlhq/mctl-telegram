// Package pgtest gives each test binary a Postgres schema of its own.
//
// CI runs `go test ./...` against one Postgres database, and the test
// packages run in parallel. Most Postgres-backed tests open
// TEST_DATABASE_URL directly and migrate it, so before this package every
// package migrated and wrote the same default schema at the same time. A
// Migrate ALTER TABLE in one package then queued an ACCESS EXCLUSIVE lock
// behind a transaction that a test in another package held open. That
// transaction's next statement queued behind the ALTER, and nothing timed
// out until the 20 minute package timeout (mctl-telegram#1579).
//
// Main points TEST_DATABASE_URL at a schema created for this one process and
// drops it afterwards. Tables that tests share inside one package stay
// shared, as before. Packages no longer share tables. Advisory locks are
// database-wide, not per schema, so they are still shared: Migrate's lock
// (internal/db/migrate_lock.go) still runs migrations from different
// packages one at a time. That is only a wait, because their DDL now touches
// different tables. Helpers that already create a schema per test keep
// working: they take this URL and override its search_path.
package pgtest

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver
)

// EnvVar is the variable the Postgres-backed tests read.
const EnvVar = "TEST_DATABASE_URL"

var unsafe = regexp.MustCompile(`[^a-z0-9_]+`)

// Main runs m with EnvVar pointing at a fresh schema, then drops the schema
// and exits with m's code. label names the package in the schema name, so a
// schema left behind by a killed run says where it came from.
//
// If EnvVar is unset, Main just runs m. If the server cannot be reached,
// Main runs m with EnvVar unchanged, and the tests skip or fail exactly as
// they did before this package existed. Main never makes a reachable
// database look unreachable.
func Main(m *testing.M, label string) {
	dsn := os.Getenv(EnvVar)
	if dsn == "" || !isPostgres(dsn) {
		os.Exit(m.Run())
	}
	scoped, drop, err := isolate(dsn, label)
	if err != nil {
		fmt.Fprintf(os.Stderr, "pgtest: %v; running against %s unchanged\n", err, EnvVar)
		os.Exit(m.Run())
	}
	if err := os.Setenv(EnvVar, scoped); err != nil {
		fmt.Fprintf(os.Stderr, "pgtest: set %s: %v\n", EnvVar, err)
		drop()
		os.Exit(1)
	}
	code := m.Run()
	drop()
	os.Exit(code)
}

func isPostgres(dsn string) bool {
	return strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://")
}

// isolate creates the schema and returns the DSN that selects it, plus the
// function that drops it.
func isolate(dsn, label string) (string, func(), error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", nil, fmt.Errorf("parse %s: %w", EnvVar, err)
	}
	schema := SchemaName(label, os.Getpid(), time.Now())

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		return "", nil, fmt.Errorf("open: %w", err)
	}
	if _, err := admin.ExecContext(ctx, `CREATE SCHEMA `+schema); err != nil {
		_ = admin.Close()
		return "", nil, fmt.Errorf("create schema %s: %w", schema, err)
	}
	drop := func() {
		dctx, dcancel := context.WithTimeout(context.Background(), time.Minute)
		defer dcancel()
		if _, err := admin.ExecContext(dctx, `DROP SCHEMA `+schema+` CASCADE`); err != nil {
			fmt.Fprintf(os.Stderr, "pgtest: drop schema %s: %v\n", schema, err)
		}
		_ = admin.Close()
	}

	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String(), drop, nil
}

// SchemaName is the schema Main creates: a valid unquoted identifier of at
// most 63 bytes (Postgres truncates longer names, which could make two
// processes collide).
func SchemaName(label string, pid int, now time.Time) string {
	l := unsafe.ReplaceAllString(strings.ToLower(label), "_")
	if len(l) > 24 {
		l = l[:24]
	}
	return fmt.Sprintf("pkgtest_%s_%d_%d", l, pid, now.UnixNano())
}
