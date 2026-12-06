package db

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/pgtest"
)

// TestMain gives this package's Postgres-backed tests a schema of their own,
// so they never share tables or DDL locks with another package running at the
// same time (#1579).
func TestMain(m *testing.M) { pgtest.Main(m, "db") }

// TestPostgresRunsInPackageSchema fails if TestMain stops isolating this
// package: the store tests would then migrate the shared default schema
// again, where #1579's cross-package lock queue can form.
func TestPostgresRunsInPackageSchema(t *testing.T) {
	dsn := os.Getenv(pgtest.EnvVar)
	if dsn == "" {
		t.Skip(pgtest.EnvVar + " not set")
	}
	conn, err := Open(context.Background(), dsn, 1, 1)
	if err != nil {
		t.Skipf("postgres not available: %v", err)
	}
	defer conn.Close()
	var schema string
	if err := conn.QueryRow(`SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(schema, "pkgtest_db_") {
		t.Fatalf("current_schema() = %q, want this package's pkgtest_db_* schema", schema)
	}
}
