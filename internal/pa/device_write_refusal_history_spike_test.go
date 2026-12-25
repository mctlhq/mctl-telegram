// Copyright 2025 MCTL Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package pa_test

// device_write_refusal_history_spike_test.go is a spike for #1527, in its
// own file so it does not collide with the dropped-request-notice work on
// #1762 or the operator-alert-counter work on #1761 (both in
// internal/pa/runloop_test.go).
//
// #1527: a device write refused before any card (device_not_listed, the
// card path's own check, S2-D2) leaves the run with nothing to say — job
// 108 in the report waited silently until its lease expired, same as
// #1521. The next message (job 109) started a fresh job claim, and the
// model, with no record of the refusal, told the principal a card had
// been sent when none had. This test asks one narrow question: on main,
// does the next job's claim carry any fragment of the refused call at
// all? If the answer is no, the model literally cannot know, whatever its
// own reasoning does with what it is given — the fragment list is the
// only history a fresh job's worker gets (runloop.go's claimResponse).
//
// This is a spike: it changes no behaviour, only answers the question
// with a test and this comment's conclusion.

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/db"
	"github.com/mctlhq/mctl-telegram/internal/pa/connector"
	"github.com/mctlhq/mctl-telegram/internal/pa/jobs"
)

// wireFragmentSpike mirrors internal/pa.wireFragment's JSON shape (that
// type is unexported and this file is package pa_test, like the rest of
// the dispatch acceptance tests).
type wireFragmentSpike struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// TestSpike1527_RefusedDeviceWriteLeavesNoRecordForTheNextJob reproduces
// the scenario in #1527 up to the point the issue stops at (it does not
// fix anything):
//
//  1. Job 1 is claimed. The model calls a device-write tool with a room
//     argument, refused before any card with device_not_listed — exactly
//     the #1527 report's trigger (room given next to device).
//  2. Job 1 is never replied to and its lease expires, as job 108 did
//     ("waited silently", same root as #1521).
//  3. The principal sends a second message. Job 2 is claimed.
//
// Conclusion (answers the owner's question): on main, job 2's claim
// carries no fragment of any kind for the refused call -- no tool-call
// fragment (none is ever sent; dispatch.go's connector protocol has no
// separate "call" fragment, only a result one), and no tool-result
// fragment, because RecordToolResult is only reached after
// Executor.Execute actually ran the call (dispatch.go's deferred
// recorder); the card path's own refusal (ref != nil, before Execute)
// returns straight from refuseWith's cardRefusalOutputs branch and never
// reaches that recorder. The refusal is told to the SAME job's worker as
// a tool_error on the HTTP answer alone (refusalResponse.ToolError), which
// is exactly why job 109 in the report had no idea: the next job's
// worker is rebuilt from pa_fragments (the claim's Fragments list) and
// that is the only thing it is rebuilt from. The two fragments job 2
// receives are the two user messages and nothing else.
func TestSpike1527_RefusedDeviceWriteLeavesNoRecordForTheNextJob(t *testing.T) {
	forEachDialect(t, func(t *testing.T, s *db.Store) {
		e := newDeviceWriteEnv(t, s)

		// 1. The trigger from the report: device id plus a room, refused
		// device_not_listed before any card.
		firstArgs := `{"brightness":40,"device":"` + deskLampID + `","room":"Study"}`
		e.refused("device id with a room", lightTool, firstArgs, http.StatusUnprocessableEntity, connector.ReasonDeviceNotListed)

		// 2. Job 1 is never replied to; its lease runs out, same as the
		// report's job 108.
		e.h.Advance(jobs.DefaultLease + 1)

		// 3. The next message. Claiming it also sweeps job 1's expired
		// lease (ClaimPAJob runs ExpirePAJobs first), so the claim below
		// is job 2's.
		e.h.Text(alice, "it still has not moved")
		body, token, code := e.h.ClaimRaw()
		if code != http.StatusOK || token == "" {
			t.Fatalf("claim job 2: %d", code)
		}
		var claim struct {
			JobID     int64               `json:"job_id"`
			Fragments []wireFragmentSpike `json:"fragments"`
		}
		if err := json.Unmarshal(body, &claim); err != nil {
			t.Fatalf("decode claim: %v (%s)", err, body)
		}

		var kinds []string
		for _, f := range claim.Fragments {
			kinds = append(kinds, f.Kind)
		}
		for _, f := range claim.Fragments {
			if f.Kind == "tool" {
				t.Fatalf("job 2's claim carries a tool fragment of the refused call: %+v (all kinds: %v)", f, kinds)
			}
		}
		want := []string{"text", "text"}
		if len(claim.Fragments) != len(want) {
			t.Fatalf("job 2's claim carries %d fragments %v, want exactly the two user messages %v -- "+
				"confirms #1527: the refused call (job 1) left no trace for this job's worker to read",
				len(claim.Fragments), kinds, want)
		}
		for i, k := range kinds {
			if k != want[i] {
				t.Fatalf("fragment %d kind = %q, want %q (kinds: %v)", i, k, want[i], kinds)
			}
		}
		if claim.Fragments[0].Text != "please send it" || claim.Fragments[1].Text != "it still has not moved" {
			t.Fatalf("fragment text = %q, %q, want the two literal user messages",
				claim.Fragments[0].Text, claim.Fragments[1].Text)
		}
	})
}
