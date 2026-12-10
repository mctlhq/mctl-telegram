package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	tg "github.com/mctlhq/mctl-telegram/internal/telegram"
)

// A Telegram call that is handed no peer cache reads the dialog list again for
// every peer named by id. The calls need a live MTProto client, so the source
// is what shows that each one gets the daemon's cache.
func TestDispatch_EveryPeerCallGetsTheDaemonCache(t *testing.T) {
	src, err := os.ReadFile("daemon.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), "nil, 0") {
		t.Error("daemon.go passes a nil peer cache to a Telegram call")
	}
	if got := strings.Count(string(src), "bridgePeers, userID"); got != 9 {
		t.Errorf("calls with the daemon cache = %d, want 9; update the count when a peer call is added or removed", got)
	}
}

func TestSweepPeers_StopsWithTheContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		sweepPeers(ctx, tg.NewPeerCache(), time.Millisecond)
		close(done)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("sweepPeers did not stop")
	}
}
