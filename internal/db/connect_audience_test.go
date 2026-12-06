package db

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"
)

func audienceRows(t *testing.T, s *Store) []string {
	t.Helper()
	rows, err := s.DB.Query(`SELECT month, dimension, value, count FROM connect_audience_monthly ORDER BY month, dimension, value`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var m, d, v string
		var n int64
		if err := rows.Scan(&m, &d, &v, &n); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%s %s %s %d", m, d, v, n))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestConnectAudience(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) { testConnectAudience(t, newTestStore(t)) })
	t.Run("postgres", func(t *testing.T) { testConnectAudience(t, newFreshSchemaPostgresStore(t)) })
}

func testConnectAudience(t *testing.T, s *Store) {
	ctx := context.Background()
	record := func(at time.Time, country, language string) {
		t.Helper()
		if err := s.RecordConnectAudience(ctx, at, country, language); err != nil {
			t.Fatal(err)
		}
	}
	// 23:30 at UTC-1 is already the next month in UTC.
	record(time.Date(2030, 1, 31, 23, 30, 0, 0, time.FixedZone("west", -3600)), "ME", "ru")
	record(time.Date(2030, 2, 15, 0, 0, 0, 0, time.UTC), "ME", "en")
	want := []string{"2030-02 country ME 2", "2030-02 language en 1", "2030-02 language ru 1"}
	if got := audienceRows(t, s); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows = %q, want %q", got, want)
	}

	// 25 months including the current one: from 2030-02 the oldest kept
	// month at 2032-02 is 2030-02, and at 2032-03 it is gone. The 31st
	// checks that month arithmetic does not spill into the next month.
	record(time.Date(2030, 3, 1, 0, 0, 0, 0, time.UTC), "NL", "nl")
	for _, step := range []struct {
		now     time.Time
		deleted int64
	}{
		{time.Date(2032, 2, 29, 12, 0, 0, 0, time.UTC), 0},
		{time.Date(2032, 3, 31, 12, 0, 0, 0, time.UTC), 3},
	} {
		n, err := s.SweepConnectAudience(ctx, step.now)
		if err != nil {
			t.Fatal(err)
		}
		if n != step.deleted {
			t.Fatalf("sweep at %s deleted %d, want %d", step.now.Format(time.DateOnly), n, step.deleted)
		}
	}
	want = []string{"2030-03 country NL 1", "2030-03 language nl 1"}
	if got := audienceRows(t, s); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows after sweep = %q, want %q", got, want)
	}
}

// The epoch is what lets a report call an earlier month not collected rather
// than zero, so a later migration must not move it.
func TestConnectAudienceEpochIsStampedOnce(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) { testConnectAudienceEpoch(t, newTestStore(t)) })
	t.Run("postgres", func(t *testing.T) { testConnectAudienceEpoch(t, newFreshSchemaPostgresStore(t)) })
}

func testConnectAudienceEpoch(t *testing.T, s *Store) {
	ctx := context.Background()
	epoch := func() (rows int, at time.Time) {
		t.Helper()
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM connect_audience_epoch`).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		if err := s.DB.QueryRow(`SELECT enabled_at FROM connect_audience_epoch WHERE id = 1`).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return rows, at
	}
	if rows, _ := epoch(); rows != 1 {
		t.Fatalf("rows after the first migration = %d, want 1", rows)
	}
	first := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if _, err := s.DB.Exec(`UPDATE connect_audience_epoch SET enabled_at = $1`, first); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, s.DB); err != nil {
		t.Fatal(err)
	}
	if rows, at := epoch(); rows != 1 || !at.Equal(first) {
		t.Fatalf("after a second migration rows=%d enabled_at=%s, want 1 and %s", rows, at, first)
	}
}
