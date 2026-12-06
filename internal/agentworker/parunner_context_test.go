package agentworker

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mctlhq/mctl-telegram/internal/pa/jobs"
)

// paNearlyFullClaim is a claim whose history leaves room bytes under the
// ceiling.
func paNearlyFullClaim(room int) *PAClaim {
	c := paToolClaim(time.Now())
	c.Limits.MaxContextTokens = PAMaxContextTokens
	c.Limits.MaxToolOutputBytes = jobs.MaxToolOutputBytes
	c.Fragments = []paFragment{{Kind: "text", Provenance: "user", Text: "hi"}}
	tools, _, err := paClaimTools(c)
	if err != nil {
		panic(err)
	}
	msgs := paMessages(c.Fragments)
	msgs[0].Content = paSystemPromptFor(c)
	free := PAMaxContextTokens*4 - paContextBytes(msgs, tools)
	c.Fragments[0].Text = strings.Repeat("a", free-room+len("hi"))
	return c
}

// TestPAWorker_ToolOutputFitsContext: an output that would pass the context
// ceiling is cut to fit, the model is then offered no tools, and the run
// replies instead of ending with context_limit (#1585).
func TestPAWorker_ToolOutputFitsContext(t *testing.T) {
	for _, tc := range []struct{ name, output string }{
		{"plain", strings.Repeat("x", jobs.MaxToolOutputBytes)},
		{"escaped", strings.Repeat("<&>", jobs.MaxToolOutputBytes/3)},
		{"multibyte", strings.Repeat("щ", jobs.MaxToolOutputBytes/2)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, srv := newPAFake(t)
			f.on(PARouteTool, toolOK(tc.output))
			m := &paScriptModel{f: f, results: []*ChatResult{
				toolCalls(10, 1, callOf("a", "tg__get_messages", `{}`)),
				answer("partial", 1, 1),
			}}
			if out, err := newTestPAWorker(srv, m).Run(context.Background(), paNearlyFullClaim(8<<10)); out != PAReplied || err != nil {
				t.Fatalf("run = %s, %v", out, err)
			}
			if len(m.inputs) != 2 || len(m.tools[1]) != 0 {
				t.Fatalf("model calls %d, tools offered to the last: %d", len(m.inputs), len(m.tools[len(m.tools)-1]))
			}
			if n := paContextTokens(m.inputs[1], m.tools[1]); n > PAMaxContextTokens {
				t.Fatalf("last call of %d tokens", n)
			}
			tm := toolMessages(m.inputs[1])
			if len(tm) != 1 || !strings.HasSuffix(tm[0].Content, "</external_data>\n"+paToolCutForRoom) ||
				len(tm[0].Content) < 4<<10 || !utf8.ValidString(tm[0].Content) {
				t.Fatalf("tool message of %d bytes", len(tm[0].Content))
			}
		})
	}
}

// TestPAWorker_ContextFullSkipsLaterCalls: once one result of a batch
// filled the context, the rest of the batch is not dispatched.
func TestPAWorker_ContextFullSkipsLaterCalls(t *testing.T) {
	f, srv := newPAFake(t)
	f.on(PARouteTool, toolOK(strings.Repeat("x", jobs.MaxToolOutputBytes)))
	m := &paScriptModel{f: f, results: []*ChatResult{
		toolCalls(10, 1,
			callOf("a", "tg__get_messages", `{}`),
			callOf("b", "tg__list_dialogs", `{}`),
			callOf("c", "tg__list_dialogs", `{}`)),
		answer("partial", 1, 1),
	}}
	if out, err := newTestPAWorker(srv, m).Run(context.Background(), paNearlyFullClaim(8<<10)); out != PAReplied || err != nil {
		t.Fatalf("run = %s, %v", out, err)
	}
	if len(f.toolReqs) != 1 {
		t.Fatalf("dispatched %d calls", len(f.toolReqs))
	}
	tm := toolMessages(m.inputs[1])
	if len(tm) != 3 || tm[1].Content != paToolNoRoom || tm[2].Content != paToolNoRoom {
		t.Fatalf("tool messages = %d", len(tm))
	}
	if n := paContextTokens(m.inputs[1], m.tools[1]); n > PAMaxContextTokens {
		t.Fatalf("last call of %d tokens", n)
	}
}

// TestPAWorker_NoRoomNothingDispatched: with no room for a result worth
// reading, the call is not sent, and a model that asks again anyway ends
// the run.
func TestPAWorker_NoRoomNothingDispatched(t *testing.T) {
	call := func() *ChatResult { return toolCalls(10, 1, callOf("a", "tg__list_dialogs", `{}`)) }
	t.Run("answers", func(t *testing.T) {
		f, srv := newPAFake(t)
		m := &paScriptModel{f: f, results: []*ChatResult{call(), answer("no room", 1, 1)}}
		if out, err := newTestPAWorker(srv, m).Run(context.Background(), paNearlyFullClaim(paMinToolRoom/2)); out != PAReplied || err != nil {
			t.Fatalf("run = %s, %v", out, err)
		}
		if len(f.toolReqs) != 0 || len(m.tools[1]) != 0 {
			t.Fatalf("dispatched %d, offered %d", len(f.toolReqs), len(m.tools[1]))
		}
	})
	t.Run("asks again", func(t *testing.T) {
		f, srv := newPAFake(t)
		m := &paScriptModel{f: f, results: []*ChatResult{call(), call(), answer("late", 1, 1)}}
		out, err := newTestPAWorker(srv, m).Run(context.Background(), paNearlyFullClaim(paMinToolRoom/2))
		if out != PAAbandoned || paFailureReason(err) != jobs.FailureContextLimit || len(f.toolReqs) != 0 {
			t.Fatalf("run = %s, %v", out, err)
		}
	})
}

// TestPAWorker_RoomNotesNameTheCause: both notes about a full context tell
// the model why nothing more is read, so that it does not blame the
// service, and what the user can do.
func TestPAWorker_RoomNotesNameTheCause(t *testing.T) {
	for name, note := range map[string]string{"cut": paToolCutForRoom, "not run": paToolNoRoom} {
		for _, want := range []string{"size of this conversation", "not a limit of the service", "/new"} {
			if !strings.Contains(note, want) {
				t.Errorf("%s note does not say %q", name, want)
			}
		}
	}
}
