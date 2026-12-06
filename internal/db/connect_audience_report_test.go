package db

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func TestConnectAudienceReport(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) { testConnectAudienceReport(t, newTestStore(t)) })
	t.Run("postgres", func(t *testing.T) { testConnectAudienceReport(t, newFreshSchemaPostgresStore(t)) })
}

func testConnectAudienceReport(t *testing.T, s *Store) {
	ctx := context.Background()
	started := time.Date(2030, 2, 10, 8, 0, 0, 0, time.UTC)
	if _, err := s.DB.Exec(`UPDATE connect_audience_epoch SET enabled_at = $1`, started); err != nil {
		t.Fatal(err)
	}
	record := func(month time.Month, country, language string, times int) {
		t.Helper()
		for range times {
			if err := s.RecordConnectAudience(ctx, time.Date(2030, month, 15, 0, 0, 0, 0, time.UTC), country, language); err != nil {
				t.Fatal(err)
			}
		}
	}
	// February: ME and NL reach the threshold, RS and unknown do not.
	record(2, "ME", "ru", 6)
	record(2, "NL", "en", 5)
	record(2, "RS", "en", 4)
	record(2, "unknown", "sr", 1)
	// April has one sign-in; March has none; May is after "now".
	record(4, "ME", "ru", 1)
	record(5, "NL", "nl", 9)

	// The 31st checks that the month arithmetic does not skip a short month.
	got, err := s.ConnectAudienceReport(ctx, time.Date(2030, 4, 30, 23, 0, 0, 0, time.UTC), 4)
	if err != nil {
		t.Fatal(err)
	}
	if !got.CollectionStartedAt.Equal(started) {
		t.Errorf("collection start = %s, want %s", got.CollectionStartedAt, started)
	}
	none := []AudienceValue{}
	want := []AudienceMonth{
		{Month: "2030-01", Status: AudienceNotCollected},
		{Month: "2030-02", Status: AudienceCollected, Partial: true,
			Country:  []AudienceValue{{"ME", 6}, {"NL", 5}, {"suppressed", 5}},
			Language: []AudienceValue{{"en", 9}, {"ru", 6}, {"suppressed", 1}}},
		{Month: "2030-03", Status: AudienceCollected, Country: none, Language: none},
		{Month: "2030-04", Status: AudienceCollected, Partial: true,
			Country:  []AudienceValue{{"suppressed", 1}},
			Language: []AudienceValue{{"suppressed", 1}}},
	}
	if !reflect.DeepEqual(got.Months, want) {
		t.Fatalf("months = %+v\nwant     %+v", got.Months, want)
	}

	t.Run("range is bounded", func(t *testing.T) {
		now := time.Date(2030, 3, 31, 0, 0, 0, 0, time.UTC)
		for n, wantLen := range map[int]int{-1: 1, 0: 1, 2: 2, 25: 25, 400: 25} {
			r, err := s.ConnectAudienceReport(ctx, now, n)
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Months) != wantLen || r.Months[len(r.Months)-1].Month != "2030-03" {
				t.Errorf("n=%d: %d months ending %s, want %d ending 2030-03",
					n, len(r.Months), r.Months[len(r.Months)-1].Month, wantLen)
			}
		}
	})

	t.Run("a missing collection stamp is an error", func(t *testing.T) {
		if _, err := s.DB.Exec(`DELETE FROM connect_audience_epoch`); err != nil {
			t.Fatal(err)
		}
		if r, err := s.ConnectAudienceReport(ctx, started, 1); err == nil {
			t.Fatalf("report = %+v, want an error", r)
		}
	})

	t.Run("a failed read is an error", func(t *testing.T) {
		if _, err := s.DB.Exec(`INSERT INTO connect_audience_epoch(id, enabled_at) VALUES(1, $1)`, started); err != nil {
			t.Fatal(err)
		}
		if _, err := s.DB.Exec(`DROP TABLE connect_audience_monthly`); err != nil {
			t.Fatal(err)
		}
		if r, err := s.ConnectAudienceReport(ctx, started, 1); err == nil {
			t.Fatalf("report = %+v, want an error", r)
		}
	})
}
