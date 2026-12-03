package paserver

// A refused tool call, through the shipped write path and the agent worker
// (#1521).

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/agentworker"
	"github.com/mctlhq/mctl-telegram/internal/db"
	"github.com/mctlhq/mctl-telegram/internal/pa/output/safetext"
)

// jobStatuses is the statuses of Carol's jobs, oldest first.
func (e *paEval) jobStatuses() string {
	t := e.t
	t.Helper()
	rows, err := e.conn.QueryContext(context.Background(), `SELECT status FROM pa_jobs WHERE principal = $1 ORDER BY id`, e.user)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(out, ",")
}

// refusedResult asserts the one tool result the model was given is the
// server's sentence about a refusal, with nothing of the upstream in it.
func refusedResult(t *testing.T, got []string, want string) {
	t.Helper()
	if len(got) == 0 || !strings.HasPrefix(got[0], "<external_data kind=\"tool_error\">\nRefused, nothing was changed") ||
		!strings.Contains(got[0], want) || strings.Contains(got[0], paUpstreamMarker) || strings.Contains(got[0], "Kitchen speaker") {
		t.Fatalf("tool results = %q, want a refusal holding %q", got, want)
	}
}

func TestPARefusal_UnreadableDevicesReachTheModel(t *testing.T) {
	t.Run("the model answers", func(t *testing.T) {
		forEachPAStore(t, func(t *testing.T, store *db.Store, conn *sql.DB) {
			e := newPAEval(t, store, conn)
			e.alice.failReads.Store(1)
			reads := len(e.alice.read())
			out, m := e.turn("volume 6", paAsk(paVolumeTool, paVolume("6")))
			if out != agentworker.PAReplied {
				t.Fatalf("outcome %q", out)
			}
			refusedResult(t, m.results, "could not be read")
			// One read: the server does not retry it.
			if got := e.alice.read()[reads:]; !slices.Equal(got, []string{"alice_list_devices"}) {
				t.Fatalf("reads %v", got)
			}
			if n := len(e.approvalCards()); n != 0 || e.count(`SELECT COUNT(*) FROM pa_approvals WHERE principal = $1`, e.user) != 0 {
				t.Fatalf("%d cards for a refused call", n)
			}
			e.noWrite("after a refused call")
			// The job is over at once, with the model's answer: nothing
			// waits for the lease, and the next message runs.
			if got := e.jobStatuses(); got != "done" || e.last().text != "Done." {
				t.Fatalf("jobs %q, last message %q", got, e.last().text)
			}
			e.oneCard("volume 6 again", paVolumeTool, paVolume("6"))
		})
	})
	t.Run("the model calls again", func(t *testing.T) {
		forEachPAStore(t, func(t *testing.T, store *db.Store, conn *sql.DB) {
			e := newPAEval(t, store, conn)
			e.alice.failReads.Store(1)
			out, _ := e.turn("volume 6", paAsk(paVolumeTool, paVolume("6")), paAsk(paVolumeTool, paVolume("6")))
			if out != agentworker.PAReplied || len(e.approvalCards()) != 1 {
				t.Fatalf("outcome %q, %d cards", out, len(e.approvalCards()))
			}
			e.noWrite("before the tap")
		})
	})
}

func TestPARefusal_UnlistedDeviceIsCorrectedInTheRun(t *testing.T) {
	forEachPAStore(t, func(t *testing.T, store *db.Store, conn *sql.DB) {
		e := newPAEval(t, store, conn)
		byName := `{"device":"Kitchen speaker","level":6}`
		out, m := e.turn("volume 6", paAsk(paVolumeTool, byName))
		if out != agentworker.PAReplied || len(e.approvalCards()) != 0 {
			t.Fatalf("outcome %q, %d cards", out, len(e.approvalCards()))
		}
		refusedResult(t, m.results, "alice_list_devices")
		e.noWrite("after a refused call")
		out, _ = e.turn("volume 6", paAsk(paVolumeTool, byName), paAsk(paVolumeTool, paVolume("6")))
		if out != agentworker.PAReplied || len(e.approvalCards()) != 1 {
			t.Fatalf("outcome %q, %d cards", out, len(e.approvalCards()))
		}
		e.noWrite("before the tap")
		if got := e.jobStatuses(); got != "done,done" {
			t.Fatalf("jobs %q", got)
		}
	})
}

// A refusal that ends the run ends the job then, with the run-failed
// notice: the worker's loop reports it and the lease is not waited for.
func TestPARefusal_EndingRefusalEndsTheJobAtOnce(t *testing.T) {
	forEachPAStore(t, func(t *testing.T, store *db.Store, conn *sql.DB) {
		e := newPAEval(t, store, conn)
		e.alice.drifted.Store(true)
		e.text("play jazz on the kitchen speaker")
		w := &agentworker.PAWorker{
			BaseURL: e.srv.URL, PoolToken: e.pool, HTTP: e.srv.Client(),
			Model:        &paEvalModel{steps: []agentworker.ChatMessage{paAsk(paPlayTool, paPlaySent)}},
			Prices:       agentworker.Prices{InputUSDPerMTok: 1, OutputUSDPerMTok: 1},
			PollInterval: 10 * time.Millisecond,
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- w.Loop(ctx) }()
		notice := safetext.ServerText(safetext.TextRunFailed).String()
		told := func() bool {
			return slices.ContainsFunc(e.sent.get()[e.base:], func(s paSend) bool { return s.text == notice })
		}
		for deadline := time.Now().Add(10 * time.Second); !told() && time.Now().Before(deadline); {
			time.Sleep(10 * time.Millisecond)
		}
		cancel()
		if err := <-done; err != nil {
			t.Fatalf("loop = %v", err)
		}
		e.settle()
		if !told() || e.jobStatuses() != "cancelled" {
			t.Fatalf("jobs %q, sent %+v", e.jobStatuses(), e.sent.get()[e.base:])
		}
		if len(e.approvalCards()) != 0 {
			t.Fatal("a card for a drifted tool")
		}
		e.noWrite("after a refused call")
	})
}
