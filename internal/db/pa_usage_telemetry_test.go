package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"
)

// TestPAUsageTelemetryMigration: pa_usage from before the telemetry columns
// takes them on Migrate, an old row reads empty/NULL (not reported, never
// zero), and a second Migrate changes nothing.
func TestPAUsageTelemetryMigration(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		conn, err := Open(context.Background(), fmt.Sprintf("file:pa_usage_tel_%d?mode=memory&cache=shared", time.Now().UnixNano()), 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		checkUsageTelemetryMigration(t, conn)
	})
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("TEST_DATABASE_URL")
		if dsn == "" {
			t.Skip("TEST_DATABASE_URL not set")
		}
		checkUsageTelemetryMigration(t, emptyPostgresSchema(t, dsn))
	})
}

func checkUsageTelemetryMigration(t *testing.T, conn *sql.DB) {
	t.Helper()
	ctx := context.Background()
	if err := Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	for _, col := range []string{"model", "input_tokens", "output_tokens", "usage_coverage", "cost_basis", "price_source"} {
		if _, err := conn.ExecContext(ctx, `ALTER TABLE pa_usage DROP COLUMN `+col); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO pa_usage(job_id, attempt, principal, reserved_usd, status, created_at_ms, updated_at_ms)
		 VALUES(1, 1, 7001, 0.25, 'settled', 1000, 1000)`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := Migrate(ctx, conn); err != nil {
			t.Fatalf("migrate %d: %v", i+1, err)
		}
	}
	s := &Store{DB: conn}
	rows, err := s.PAUsageTelemetryFor(ctx, 7001)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows = %v, %v", rows, err)
	}
	if r := rows[0]; r.Model != "" || r.InputTokens.Valid || r.OutputTokens.Valid || r.Coverage != "" || r.Basis != "" || r.Source != "" {
		t.Fatalf("old row = %+v, want empty and NULL", r)
	}
}
