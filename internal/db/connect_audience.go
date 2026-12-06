package db

import (
	"context"
	"fmt"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/audience"
)

// connectAudienceMonths is how many calendar months of counters are kept,
// including the current one.
const connectAudienceMonths = 25

const monthFormat = "2006-01"

// RecordConnectAudience adds one completed sign-in to the month of at, once
// per dimension, in one transaction. The rows carry no account, client, or
// timestamp (docs/design/connect-audience-counters.md). country and language
// must already be reduced by the audience package.
func (s *Store) RecordConnectAudience(ctx context.Context, at time.Time, country, language string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("connect audience: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	month := at.UTC().Format(monthFormat)
	for _, row := range [2][2]string{
		{audience.DimensionCountry, country},
		{audience.DimensionLanguage, language},
	} {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO connect_audience_monthly(month, dimension, value, count)
			 VALUES($1,$2,$3,1)
			 ON CONFLICT (month, dimension, value)
			 DO UPDATE SET count = connect_audience_monthly.count + 1`,
			month, row[0], row[1],
		); err != nil {
			return fmt.Errorf("connect audience: upsert %s: %w", row[0], err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("connect audience: commit: %w", err)
	}
	return nil
}

// SweepConnectAudience deletes the months that have left the retention window
// as of now and returns how many rows it removed.
func (s *Store) SweepConnectAudience(ctx context.Context, now time.Time) (int64, error) {
	now = now.UTC()
	// From the first of the month: subtracting months from a late day
	// normalizes into the following month.
	oldest := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).
		AddDate(0, -(connectAudienceMonths - 1), 0).Format(monthFormat)
	res, err := s.DB.ExecContext(ctx, `DELETE FROM connect_audience_monthly WHERE month < $1`, oldest)
	if err != nil {
		return 0, fmt.Errorf("sweep connect audience: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}
