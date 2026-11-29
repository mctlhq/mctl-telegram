package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/pa/jobs"
)

// TestPAJobsTraceContextMigration: pa_jobs from before trace_context took
// the column on Migrate, its rows read an empty context, a second Migrate
// changes nothing, and a new job stores the context it was queued with.
func TestPAJobsTraceContextMigration(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		conn, err := Open(context.Background(), fmt.Sprintf("file:pa_jobs_trace_%d?mode=memory&cache=shared", time.Now().UnixNano()), 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		checkTraceContextMigration(t, conn)
	})
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("TEST_DATABASE_URL")
		if dsn == "" {
			t.Skip("TEST_DATABASE_URL not set")
		}
		checkTraceContextMigration(t, emptyPostgresSchema(t, dsn))
	})
}

func checkTraceContextMigration(t *testing.T, conn *sql.DB) {
	t.Helper()
	ctx := context.Background()
	if err := Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	// An old table: the column is not there, and a row was queued.
	if _, err := conn.ExecContext(ctx, `ALTER TABLE pa_jobs DROP COLUMN trace_context`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO pa_jobs(principal, conversation_id, update_id, consent_version, status, created_at_ms, updated_at_ms)
		 VALUES(7001, 'conv-old', 1, 'v1', 'pending', 1000, 1000)`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := Migrate(ctx, conn); err != nil {
			t.Fatalf("migrate %d: %v", i+1, err)
		}
	}
	var old string
	if err := conn.QueryRowContext(ctx, `SELECT trace_context FROM pa_jobs WHERE principal = 7001`).Scan(&old); err != nil || old != "" {
		t.Fatalf("old row trace_context = %q, %v; want empty", old, err)
	}
	s := &Store{DB: conn}
	const tc = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-00"
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.EnqueuePAJob(ctx, tx, jobs.EnqueueRequest{
		Principal: 7002, ConversationID: "conv-new", UpdateID: 2, ConsentVersion: "v1", Now: time.UnixMilli(2000), TraceContext: tc,
	}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := conn.QueryRowContext(ctx, `SELECT id FROM pa_jobs WHERE principal = 7002`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	j, err := scanPAJob(conn.QueryRowContext(ctx, `SELECT `+paJobColumns+` FROM pa_jobs WHERE id = $1`, id))
	if err != nil {
		t.Fatal(err)
	}
	if j.TraceContext != tc {
		t.Fatalf("stored trace context = %q, want %q", j.TraceContext, tc)
	}
}
