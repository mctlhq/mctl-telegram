package telegram

import (
	"errors"
	"testing"

	"github.com/gotd/td/tg"
)

// dialogPage is one getDialogs answer holding users from..to of total.
func dialogPage(from, to, total int) *tg.MessagesDialogsSlice {
	page := &tg.MessagesDialogsSlice{Count: total}
	for i := from; i <= to; i++ {
		id := int64(i)
		page.Dialogs = append(page.Dialogs, &tg.Dialog{Peer: &tg.PeerUser{UserID: id}, TopMessage: i})
		page.Users = append(page.Users, &tg.User{ID: id, AccessHash: 1, FirstName: "Alice"})
		if i == to {
			page.Users[len(page.Users)-1] = &tg.User{ID: id, AccessHash: 1, FirstName: "Bob"}
		}
		page.Messages = append(page.Messages, &tg.Message{ID: i, PeerID: &tg.PeerUser{UserID: id}, Date: 1000 - i})
	}
	return page
}

func TestListDialogsPaged(t *testing.T) {
	var calls int
	fetch := func(req *tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error) {
		calls++
		if calls == 1 {
			return dialogPage(1, 100, 150), nil
		}
		return dialogPage(101, 150, 150), nil
	}
	for _, tt := range []struct {
		name        string
		limit       int
		query       string
		want, calls int
		complete    bool
	}{
		{name: "one page is enough", limit: 50, want: 50, calls: 1},
		{name: "limit past the first page", limit: 200, want: 150, calls: 2, complete: true},
		{name: "query past the first page", limit: 10, query: "bob", want: 2, calls: 2, complete: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls = 0
			got, scan, err := listDialogsPaged(t.Context(), fetch, tt.limit, tt.query)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != tt.want || calls != tt.calls || scan.Complete != tt.complete {
				t.Errorf("got %d dialogs, %d calls, %+v", len(got), calls, scan)
			}
		})
	}
}

func TestListDialogsPagedLaterPageFailure(t *testing.T) {
	var calls int
	failure := errors.New("FLOOD_WAIT")
	fetch := func(*tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error) {
		if calls++; calls == 1 {
			return dialogPage(1, 100, 150), nil
		}
		return nil, failure
	}
	got, scan, err := listDialogsPaged(t.Context(), fetch, 200, "")
	if err != nil || len(got) != 100 || scan.Complete {
		t.Errorf("got %d dialogs, %+v, %v, want the first page marked incomplete", len(got), scan, err)
	}
	calls = 1
	if _, _, err := listDialogsPaged(t.Context(), fetch, 200, ""); !errors.Is(err, failure) {
		t.Errorf("first page failure: err = %v", err)
	}
}

// A dialog repeated on the next page does not count towards the total twice.
func TestListDialogsPagedRepeatedDialog(t *testing.T) {
	var calls int
	fetch := func(*tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error) {
		switch calls++; calls {
		case 1:
			return dialogPage(1, 100, 200), nil
		case 2:
			return dialogPage(100, 199, 200), nil
		}
		return dialogPage(200, 200, 200), nil
	}
	got, scan, err := listDialogsPaged(t.Context(), fetch, 200, "")
	if err != nil || len(got) != 200 || scan.Scanned != 200 || !scan.Complete {
		t.Errorf("got %d dialogs, %+v, %v, want all 200", len(got), scan, err)
	}
}
