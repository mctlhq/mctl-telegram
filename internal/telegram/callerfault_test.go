package telegram

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gotd/td/tg"
)

func TestIsCallerRefusal_NamedThingIsNotThere(t *testing.T) {
	for _, kind := range []error{ErrPeerNotInDialogs, ErrMessageNotFound, ErrMessageNotInPeer, ErrFetchRejected} {
		err := fmt.Errorf("wrapped: %w", newCallerFault(kind, "message %d", 7))
		if !errors.Is(err, kind) || !IsCallerRefusal(err) {
			t.Errorf("%v: not a caller refusal", kind)
		}
		if err.Error() != "wrapped: message 7" {
			t.Errorf("text = %q", err.Error())
		}
	}
	// A lookup that failed is not an answer that the thing is missing.
	for _, err := range []error{
		fmt.Errorf("peer %q carries no access hash: %w", "user:1", fmt.Errorf("MessagesGetDialogs: %w", context.DeadlineExceeded)),
		errors.New("file_url returned HTTP 502"),
	} {
		if IsCallerRefusal(err) {
			t.Errorf("%v: counted as the caller's fault", err)
		}
	}
}

// The sites that raise them, over the fake Telegram API.
func TestCallerFaultSites(t *testing.T) {
	ctx := context.Background()
	f, api := newFake()
	f.dialogs = &tg.MessagesDialogs{}
	if _, err := findPeerInDialogs(ctx, api, "user:404"); !errors.Is(err, ErrPeerNotInDialogs) {
		t.Errorf("empty dialog list: err = %v, want ErrPeerNotInDialogs", err)
	}
	_, _, err := prepareMediaRefWith(ctx, api, "channel:team", &tg.InputPeerChannel{ChannelID: bcTeamID, AccessHash: 3}, 7, BroadcastContentAllowed)
	if !errors.Is(err, ErrMessageNotFound) {
		t.Errorf("empty lookup: err = %v, want ErrMessageNotFound", err)
	}
	f.byID = []tg.MessageClass{&tg.Message{ID: 7, PeerID: &tg.PeerUser{UserID: bcAliceID + 1}}}
	_, _, err = prepareMediaRefWith(ctx, api, "user:alice", &tg.InputPeerUser{UserID: bcAliceID, AccessHash: 1}, 7, BroadcastContentAllowed)
	if !errors.Is(err, ErrMessageNotInPeer) {
		t.Errorf("message of another chat: err = %v, want ErrMessageNotInPeer", err)
	}
}

// Only a 4xx from the file_url server is the caller's mistake.
func TestFetchGuardedURL_StatusClass(t *testing.T) {
	for status, caller := range map[int]bool{
		http.StatusNotFound: true, http.StatusTooManyRequests: true,
		http.StatusInternalServerError: false, http.StatusServiceUnavailable: false,
	} {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
		}))
		_, _, err := fetchGuardedURL(context.Background(), "https://allowed.example/f.jpg", 1024, 5*time.Second, fakeResolver, dialToAddr(tlsServerAddr(srv)), insecureTestTLSConfig)
		srv.Close()
		if err == nil || IsCallerRefusal(err) != caller {
			t.Errorf("status %d: err = %v, caller refusal = %v, want %v", status, err, IsCallerRefusal(err), caller)
		}
	}
}
