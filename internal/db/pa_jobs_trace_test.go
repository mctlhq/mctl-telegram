package db

import (
	"context"
	"database/sql"
	"errors"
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

// traceStores runs body on SQLite and on a fresh per-test Postgres schema
// (never the shared default schema, #1579).
func traceStores(t *testing.T, body func(t *testing.T, s *Store)) {
	t.Helper()
	t.Run("sqlite", func(t *testing.T) { body(t, newTestStore(t)) })
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("TEST_DATABASE_URL")
		if dsn == "" {
			t.Skip("TEST_DATABASE_URL not set")
		}
		conn := emptyPostgresSchema(t, dsn)
		if err := MigrateCached(context.Background(), conn); err != nil {
			t.Fatal(err)
		}
		body(t, &Store{DB: conn})
	})
}

// TestPAJobNoticesCarryTraceContext (AC27): every notice that cancels a job
// carries the job's stored trace context.
func TestPAJobNoticesCarryTraceContext(t *testing.T) {
	const tc = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"
	traceStores(t, func(t *testing.T, s *Store) {
		ctx := context.Background()
		f := newPAFixture(t, s)
		enqueue := func() {
			t.Helper()
			tx, err := s.DB.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			if _, err := s.EnqueuePAJob(ctx, tx, jobs.EnqueueRequest{
				Principal: paAlice, ConversationID: "c1", UpdateID: 1, ConsentVersion: "pa-data-flow/v1", Now: f.now, TraceContext: tc,
			}); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
		}
		failing := func(err error) jobs.Build {
			return func(context.Context, *sql.Tx, jobs.Job, int64) ([]byte, string, []string, error) {
				return nil, "", nil, err
			}
		}
		claimWith := func(b jobs.Build) jobs.ClaimResult {
			t.Helper()
			r, err := s.ClaimPAJob(ctx, jobs.ClaimRequest{Now: f.now, Lease: time.Minute, Budget: f.b, Gate: okGate, Build: b})
			if err != nil {
				t.Fatal(err)
			}
			return r
		}
		only := func(name string, ns []jobs.Notice) {
			t.Helper()
			if len(ns) != 1 || ns[0].TraceContext != tc {
				t.Fatalf("%s: notices = %+v, want one carrying %q", name, ns, tc)
			}
		}

		t.Run("claim failure cap", func(t *testing.T) {
			paReset(t, s)
			enqueue()
			var last jobs.ClaimResult
			for i := 1; i <= jobs.MaxClaimFailures; i++ {
				last = claimWith(failing(errors.New("resolver timed out")))
				f.now = f.now.Add(jobs.ClaimBackoff(i) + time.Second)
			}
			only("cap", last.Notices)
		})
		t.Run("deterministic claim failure", func(t *testing.T) {
			paReset(t, s)
			enqueue()
			only("deterministic", claimWith(failing(fmt.Errorf("%w: write tool offered", jobs.ErrInvalid))).Notices)
		})
		t.Run("release cancel", func(t *testing.T) {
			paReset(t, s)
			enqueue()
			r := claimWith(paBuild())
			if r.Outcome != jobs.ClaimClaimed {
				t.Fatalf("claim = %+v", r)
			}
			n, err := s.ReleasePAClaim(ctx, ref(r.Job), jobs.ReleaseCancel, f.now)
			if err != nil || n == nil || n.TraceContext != tc {
				t.Fatalf("release = %+v, %v; want a notice carrying %q", n, err, tc)
			}
		})
	})
}
