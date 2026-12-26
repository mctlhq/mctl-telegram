package mcp

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/gotd/td/tgerr"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/mctlhq/mctl-telegram/internal/metrics"
)

func TestFloodSleep(t *testing.T) {
	short, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	long, cancelLong := context.WithTimeout(context.Background(), time.Hour)
	defer cancelLong()

	for _, tc := range []struct {
		name string
		ctx  context.Context
		wait int
		want time.Duration
		fits bool
	}{
		{"short wait, no deadline", context.Background(), 30, 30 * time.Second, true},
		{"at the cap, no deadline", context.Background(), 60, time.Minute, true},
		{"over the cap", context.Background(), 61, 0, false},
		{"hours, long deadline", long, 24000, 0, false},
		{"fits the deadline", short, 5, 5 * time.Second, true},
		{"outlasts the deadline", short, 30, 0, false},
		{"would overflow a Duration", context.Background(), math.MaxInt, 0, false},
	} {
		got, fits := floodSleep(tc.ctx, tc.wait)
		if got != tc.want || fits != tc.fits {
			t.Errorf("%s: floodSleep(%d) = (%v, %v), want (%v, %v)", tc.name, tc.wait, got, fits, tc.want, tc.fits)
		}
	}
}

// A wait the request cannot sit out must come back as the flood wait itself,
// after one call, and not as the request's deadline a minute later.
func TestRetryFloodWait_LongWaitFailsFast(t *testing.T) {
	reg := metrics.New()
	srv := &Server{Metrics: reg}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	flood := tgerr.New(420, "FLOOD_WAIT_24000")
	calls := 0

	err := srv.retryFloodWait(ctx, "send_message", func() error { calls++; return flood })

	if !errors.As(err, new(floodNotSleptError)) {
		t.Errorf("err = %v, want it marked as not slept", err)
	}
	if !errors.Is(err, flood) || calls != 1 {
		t.Fatalf("err = %v after %d calls, want the flood wait after 1", err, calls)
	}
	if got := testutil.ToFloat64(reg.TelegramFloodWaitEventsTotal.WithLabelValues("send_message", "false")); got != 1 {
		t.Errorf("events{waited=false} = %v, want 1", got)
	}
}

func TestRetryFloodWait_ShortWaitIsRetried(t *testing.T) {
	reg := metrics.New()
	srv := &Server{Metrics: reg}
	calls := 0

	err := srv.retryFloodWait(context.Background(), "send_message", func() error {
		calls++
		if calls == 1 {
			return tgerr.New(420, "FLOOD_WAIT_1")
		}
		return nil
	})

	if err != nil || calls != 2 {
		t.Fatalf("err = %v after %d calls, want nil after 2", err, calls)
	}
}

// A short wait that does not fit the time left is as final as a long one.
func TestRetryFloodWait_WaitPastDeadlineIsMarkedNotSlept(t *testing.T) {
	srv := &Server{}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err := srv.retryFloodWait(ctx, "get_messages", func() error { return tgerr.New(420, "FLOOD_WAIT_30") })

	if !errors.As(err, new(floodNotSleptError)) {
		t.Fatalf("err = %v, want it marked as not slept", err)
	}
}
