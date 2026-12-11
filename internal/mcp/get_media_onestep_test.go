package mcp

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/bridge"
)

// get_media works without a confirmation_id: for a Local Bridge account the
// server asks the device for the lookup handle first, then downloads with
// it, so older daemons that still require a handle keep working.
func TestGetMedia_WithoutConfirmationID_LocalBridge(t *testing.T) {
	store := newToolsTestStore(t)
	uid := seedLocalAccount(t, store, 912)
	hub := bridge.NewHub()
	send := hub.Register(uid, "dev-media")
	srv := &Server{Store: store, Hub: hub, Confirms: NewConfirmStore(), MediaStore: NewMediaStore()}
	mcpSrv := srv.newMCPServer()
	id := &auth.Identity{UserID: uid, Scopes: []string{"telegram:messages:read"}}

	tools := make(chan string, 2)
	go func() {
		for i := 0; i < 2; i++ {
			env := <-send
			var args map[string]any
			_ = json.Unmarshal(env.Args, &args)
			switch env.Tool {
			case "prepare_get_media":
				tools <- env.Tool
				hub.Deliver(uid, bridge.EncodeResponse(env.ID, json.RawMessage(`{"confirmation_id":"local-c1","message_id":7}`)))
			case "get_media":
				tools <- env.Tool + ":" + args["confirmation_id"].(string)
				hub.Deliver(uid, bridge.EncodeResponse(env.ID, json.RawMessage(`{"media_type":"photo","mime_type":"image/jpeg","file_name":"","size":3,"data":"YWJj"}`)))
			default:
				tools <- "unexpected:" + env.Tool
				hub.Deliver(uid, bridge.EncodeError(env.ID, "unexpected"))
			}
		}
	}()

	res := callTool(t, auth.With(context.Background(), id), mcpSrv, "get_media",
		map[string]any{"peer": "chat:42", "message_id": 7})
	if res.IsError {
		t.Fatalf("get_media without confirmation_id: %s", contentText(res))
	}
	if got := <-tools; got != "prepare_get_media" {
		t.Fatalf("first bridge call = %q, want prepare_get_media", got)
	}
	if got := <-tools; got != "get_media:local-c1" {
		t.Fatalf("second bridge call = %q, want get_media with the device's handle", got)
	}
}
