package telegram

import (
	"context"
	"errors"
	"fmt"
	"testing"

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
}
