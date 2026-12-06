package pa_test

// Which refused calls the worker's model is told about (#1521): the route
// adds a fixed tool_error sentence to a card refusal that is about the
// call's content or an unreadable target, and to no other refusal.

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/db"
	"github.com/mctlhq/mctl-telegram/internal/pa/connector"
)

// answered makes one call with the run's full call budget and returns the
// answer.
func (e *disclosureEnv) answered(tool, args string) answer {
	e.t.Helper()
	e.freshCalls()
	return e.call(e.token, toolCall(tool, args))
}

// explained asserts a call refused with code and reason that the model is
// told about, and returns the sentence.
func (e *disclosureEnv) explained(name, tool, args string, code int, reason string) string {
	e.t.Helper()
	a := e.answered(tool, args)
	if a.code != code || a.Stop != reason || a.Status != "" || a.Output != "" {
		e.t.Fatalf("%s: answer %+v, want %d %s", name, a, code, reason)
	}
	if !strings.HasPrefix(a.ToolError, "Refused, nothing was changed and no approval card was sent: ") ||
		len(a.ToolError) > connector.MaxRefusalOutputBytes {
		e.t.Fatalf("%s: tool_error %q", name, a.ToolError)
	}
	// No device, name or room of the listing, and nothing of the call.
	for _, leak := range []string{kitchenID, bedroomID, deskLampID, "Kitchen", "Bedroom", "Alice home", "jazz", "injected"} {
		if strings.Contains(a.ToolError, leak) {
			e.t.Fatalf("%s: tool_error holds %q: %q", name, leak, a.ToolError)
		}
	}
	return a.ToolError
}

// ends asserts a refusal with code and reason that ends the run.
func (e *disclosureEnv) ends(name, tool, args string, code int, reason string) {
	e.t.Helper()
	a := e.answered(tool, args)
	if a.code != code || a.Stop != reason || a.ToolError != "" || strings.Contains(a.raw, "tool_error") {
		e.t.Fatalf("%s: answer %s, want %d %s and no tool_error", name, a.raw, code, reason)
	}
}

func TestCardRefusal_ContentAndUnreadableTargetsAreExplained(t *testing.T) {
	forEachDialect(t, func(t *testing.T, s *db.Store) {
		e := newDeviceWriteEnv(t, s)
		volume := `{"device":"` + kitchenID + `","level":5}`
		notListed := e.explained("a room as the device", volumeTool, `{"device":"Kitchen","level":5}`,
			http.StatusUnprocessableEntity, connector.ReasonDeviceNotListed)
		if !strings.Contains(notListed, "alice_list_devices") {
			t.Fatalf("device_not_listed does not say where ids come from: %q", notListed)
		}
		e.explained("a level out of range", volumeTool, `{"device":"`+kitchenID+`","level":55}`,
			http.StatusUnprocessableEntity, connector.ReasonValueNotAllowed)
		e.explained("no level", volumeTool, `{"device":"`+kitchenID+`"}`, http.StatusBadRequest, connector.ReasonBadRequest)
		e.explained("a command as music", musicTool, musicArgs(kitchenID, "стоп"),
			http.StatusUnprocessableEntity, connector.ReasonQueryNotAllowed)
		e.speakers.set(nil, fmt.Errorf("%w: injected", connector.ErrSpeakersUnreadable))
		for name, call := range map[string][2]string{"volume": {volumeTool, volume}, "music": {musicTool, musicArgs(kitchenID, "jazz")}} {
			got := e.explained(name+" with an unreadable list", call[0], call[1],
				http.StatusServiceUnavailable, connector.ReasonDevicesUnreadable)
			if !strings.Contains(got, "could not be read") || !strings.Contains(got, "does not mean that the device does not exist") {
				t.Fatalf("devices_unreadable reads as an absent device: %q", got)
			}
		}
		e.lights.set(nil, connector.ErrSpeakersUnreadable)
		e.explained("a light with an unreadable list", lightTool, `{"device":"`+deskLampID+`","state":"on"}`,
			http.StatusServiceUnavailable, connector.ReasonDevicesUnreadable)
		e.nothingWritten()
		if msgs := e.sentCards(alice); len(msgs) != 0 {
			t.Fatalf("cards for refused calls: %+v", msgs)
		}
	})
}

// A refusal the model is told about still counts toward the run's call cap
// (T10), so a model that keeps getting it is stopped by the cap, which
// ends the run.
func TestCardRefusal_ExplainedRefusalsCountTowardTheCap(t *testing.T) {
	e := newDeviceWriteEnv(t, sqliteStore(t))
	body := toolCall(volumeTool, `{"device":"Kitchen","level":5}`)
	var explained int
	for range 20 {
		a := e.call(e.token, body)
		if a.ToolError == "" {
			if a.Stop != connector.ReasonToolCap || explained == 0 || e.toolCalls(e.job) != explained {
				t.Fatalf("after %d explained refusals (%d counted): %+v", explained, e.toolCalls(e.job), a)
			}
			e.nothingWritten()
			return
		}
		explained++
	}
	t.Fatal("explained refusals are not capped")
}

func TestCardRefusal_EverythingElseEndsTheRun(t *testing.T) {
	volume := `{"device":"` + kitchenID + `","level":5}`
	t.Run("other card refusals", func(t *testing.T) {
		e := newDisclosureEnv(t, sqliteStore(t))
		e.ends("a link", sayTool, `{"device":"`+kitchenID+`","phrase":"see example.com"}`,
			http.StatusUnprocessableEntity, connector.ReasonTextHasLink)
		long := `{"device":"` + kitchenID + `","phrase":"` + strings.Repeat("a", 1001) + `"}`
		e.ends("too long", sayTool, long, http.StatusRequestEntityTooLarge, connector.ReasonTextTooLong)
		if got := e.splitOffers(); len(got) != 1 {
			t.Fatalf("split offers %v, want one", got)
		}
		e.nothingWritten()
	})
	t.Run("a request the route cannot read", func(t *testing.T) {
		e := newDeviceWriteEnv(t, sqliteStore(t))
		a := e.call(e.token, `{"server":"tg","tool":"`+volumeTool+`","arguments":[]}`)
		if a.Stop != connector.ReasonBadRequest || a.ToolError != "" {
			t.Fatalf("answer %+v", a)
		}
	})
	t.Run("writes off", func(t *testing.T) {
		e := newDeviceWriteEnv(t, sqliteStore(t))
		flags := *e.flags.Load()
		flags.Writes = false
		e.flags.Store(&flags)
		e.ends("writes off", volumeTool, volume, http.StatusForbidden, connector.ReasonWritesOff)
		e.nothingWritten()
	})
	t.Run("the refusal cannot be audited", func(t *testing.T) {
		e := newDeviceWriteEnv(t, sqliteStore(t))
		e.sink.fail.Store(true)
		e.ends("audit down", volumeTool, `{"device":"`+kitchenID+`","level":55}`,
			http.StatusUnprocessableEntity, connector.ReasonValueNotAllowed)
		e.nothingWritten()
	})
	for name, tool := range map[string][2]string{
		"speaker": {volumeTool, volume},
		"music":   {musicTool, musicArgs(kitchenID, "jazz")},
		"light":   {lightTool, `{"device":"` + deskLampID + `","state":"on"}`},
	} {
		t.Run("the device read cannot be audited: "+name, func(t *testing.T) {
			e := newDeviceWriteEnv(t, sqliteStore(t))
			// What AliceDevices.Devices returns when the entry before
			// the read cannot be written.
			failed := fmt.Errorf("%w: %w", connector.ErrSpeakersUnreadable, connector.ErrAuditUnavailable)
			e.speakers.set(nil, failed)
			e.lights.set(nil, failed)
			e.ends(name, tool[0], tool[1], http.StatusServiceUnavailable, connector.ReasonAuditUnavailable)
			e.nothingWritten()
		})
	}
	t.Run("the job stopped during the device read", func(t *testing.T) {
		e := newDeviceWriteEnv(t, sqliteStore(t))
		e.speakers.onRead = func() {
			if _, err := e.store.DB.Exec(`UPDATE pa_jobs SET status = 'cancelled' WHERE id = $1`, e.job); err != nil {
				t.Error(err)
			}
		}
		e.speakers.set(nil, connector.ErrSpeakersUnreadable)
		e.ends("job cancelled", volumeTool, volume, http.StatusServiceUnavailable, connector.ReasonDevicesUnreadable)
		e.nothingWritten()
	})
	t.Run("the connection ended during the device read", func(t *testing.T) {
		e := newDeviceWriteEnv(t, sqliteStore(t))
		e.speakers.onRead = func() {
			if _, err := e.mgr.Disconnect(context.Background(), alice, e.connA.ID); err != nil {
				t.Error(err)
			}
		}
		e.speakers.set(testSpeakers()[1:], nil)
		e.ends("disconnected", volumeTool, volume, http.StatusUnprocessableEntity, connector.ReasonDeviceNotListed)
		e.nothingWritten()
	})
}
