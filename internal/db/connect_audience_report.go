package db

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/audience"
)

const (
	// ConnectAudienceSuppressionThreshold is the smallest count a report
	// shows under its own value. Smaller ones are merged.
	ConnectAudienceSuppressionThreshold = 5
	// ConnectAudienceSuppressed is the value that carries the merged counts.
	ConnectAudienceSuppressed = "suppressed"

	// AudienceCollected marks a month the counters were running in.
	AudienceCollected = "collected"
	// AudienceNotCollected marks a month before the counters existed. It is
	// not a month with no sign-ins.
	AudienceNotCollected = "not_collected"
)

// AudienceValue is one country or language and its completed sign-ins.
type AudienceValue struct {
	Value string `json:"value"`
	Count int64  `json:"count"`
}

// AudienceMonth is one calendar month (UTC) of the report. Country and
// Language are nil for a month that was not collected, and empty for a
// collected month without sign-ins.
type AudienceMonth struct {
	Month  string `json:"month"`
	Status string `json:"status"`
	// Partial is true for the month collection began in and for the month
	// still running.
	Partial  bool            `json:"partial"`
	Country  []AudienceValue `json:"country"`
	Language []AudienceValue `json:"language"`
}

// AudienceReport is the suppressed view of connect_audience_monthly.
type AudienceReport struct {
	CollectionStartedAt time.Time
	Months              []AudienceMonth
}

// ConnectAudienceReport returns the last n months up to the month of now,
// oldest first, with n bounded to the retention window. Counts below the
// threshold never leave this function under their own value. A read that
// fails, or a missing collection stamp, is an error: it is never reported as
// an empty or not collected month.
func (s *Store) ConnectAudienceReport(ctx context.Context, now time.Time, n int) (AudienceReport, error) {
	n = max(1, min(n, connectAudienceMonths))
	var report AudienceReport
	if err := s.DB.QueryRowContext(ctx,
		`SELECT enabled_at FROM connect_audience_epoch WHERE id = 1`,
	).Scan(&report.CollectionStartedAt); err != nil {
		return AudienceReport{}, fmt.Errorf("connect audience report: collection start: %w", err)
	}
	report.CollectionStartedAt = report.CollectionStartedAt.UTC()
	started := report.CollectionStartedAt.Format(monthFormat)

	now = now.UTC()
	current := now.Format(monthFormat)
	// From the first of the month, as in SweepConnectAudience.
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -(n - 1), 0)
	index := make(map[string]int, n)
	for i := range n {
		month := first.AddDate(0, i, 0).Format(monthFormat)
		m := AudienceMonth{Month: month, Status: AudienceNotCollected}
		if month >= started {
			m.Status = AudienceCollected
			m.Partial = month == started || month == current
			m.Country, m.Language = []AudienceValue{}, []AudienceValue{}
		}
		index[month] = i
		report.Months = append(report.Months, m)
	}

	rows, err := s.DB.QueryContext(ctx,
		`SELECT month, dimension, value, count FROM connect_audience_monthly
		 WHERE month >= $1 AND month <= $2`,
		first.Format(monthFormat), current)
	if err != nil {
		return AudienceReport{}, fmt.Errorf("connect audience report: %w", err)
	}
	defer func() { _ = rows.Close() }()
	type key struct{ month, dimension string }
	hidden := map[key]int64{}
	shown := map[key][]AudienceValue{}
	for rows.Next() {
		var k key
		var v AudienceValue
		if err := rows.Scan(&k.month, &k.dimension, &v.Value, &v.Count); err != nil {
			return AudienceReport{}, fmt.Errorf("connect audience report: scan: %w", err)
		}
		if v.Count < ConnectAudienceSuppressionThreshold {
			hidden[k] += v.Count
		} else {
			shown[k] = append(shown[k], v)
		}
	}
	if err := rows.Err(); err != nil {
		return AudienceReport{}, fmt.Errorf("connect audience report: %w", err)
	}

	// values orders one list by count, then value, and appends the merged
	// small counts last.
	values := func(k key) []AudienceValue {
		out := append([]AudienceValue{}, shown[k]...)
		sort.Slice(out, func(i, j int) bool {
			if out[i].Count != out[j].Count {
				return out[i].Count > out[j].Count
			}
			return out[i].Value < out[j].Value
		})
		if c := hidden[k]; c > 0 {
			out = append(out, AudienceValue{Value: ConnectAudienceSuppressed, Count: c})
		}
		return out
	}
	for month, i := range index {
		if report.Months[i].Status != AudienceCollected {
			continue
		}
		report.Months[i].Country = values(key{month, audience.DimensionCountry})
		report.Months[i].Language = values(key{month, audience.DimensionLanguage})
	}
	return report, nil
}
