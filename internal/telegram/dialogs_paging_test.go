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

// A query reads no more than dialogQueryScan dialogs, repeats and extra
// pinned ones included.
func TestListDialogsPagedQueryBudget(t *testing.T) {
	next := 1
	fetch := func(*tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error) {
		page := dialogPage(next, next+99, 900)
		next += 99 // the last dialog comes back on the next page
		return page, nil
	}
	_, scan, err := listDialogsPaged(t.Context(), fetch, 10, "no such chat")
	if err != nil || scan.Scanned != dialogQueryScan || scan.Complete {
		t.Errorf("%+v, %v, want %d read and incomplete", scan, err, dialogQueryScan)
	}
}

// A chat deleted between pages must not make the shorter total end the listing.
func TestListDialogsPagedShrinkingTotal(t *testing.T) {
	var calls int
	fetch := func(*tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error) {
		switch calls++; calls {
		case 1:
			return dialogPage(1, 100, 201), nil
		case 2:
			return dialogPage(101, 200, 200), nil
		}
		return dialogPage(201, 201, 200), nil
	}
	got, scan, err := listDialogsPaged(t.Context(), fetch, 10, "bob")
	if err != nil || calls != 3 || len(got) != 3 || !scan.Complete {
		t.Errorf("got %d dialogs in %d calls, %+v, %v", len(got), calls, scan, err)
	}
}

// A hidden chat does not take a place in the result and is not counted.
func TestListDialogsPagedHiddenChat(t *testing.T) {
	next := 1
	fetch := func(req *tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error) {
		page := dialogPage(next, next+req.Limit-1, 250)
		next += req.Limit
		return page, nil
	}
	got, scan, err := listDialogsPaged(hiddenCtx("user:5"), fetch, 200, "")
	if err != nil || len(got) != 200 || scan.Scanned != 200 || scan.Complete {
		t.Errorf("got %d dialogs, %+v, %v, want 200 visible", len(got), scan, err)
	}
}

// Message ids repeat across channels, so two pages ending on the same id still
// move the cursor. A page with nothing new ends the listing.
func TestListDialogsPagedCursor(t *testing.T) {
	var calls int
	same := func(page *tg.MessagesDialogsSlice) *tg.MessagesDialogsSlice {
		last := page.Dialogs[len(page.Dialogs)-1].(*tg.Dialog)
		last.TopMessage = 42
		page.Messages[len(page.Messages)-1].(*tg.Message).ID = 42
		return page
	}
	fetch := func(*tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error) {
		switch calls++; calls {
		case 1:
			return same(dialogPage(1, 100, 250)), nil
		case 2:
			return same(dialogPage(101, 200, 250)), nil
		}
		return dialogPage(201, 250, 250), nil
	}
	_, scan, err := listDialogsPaged(t.Context(), fetch, 10, "no such chat")
	if err != nil || calls != 3 || scan.Scanned != 250 || !scan.Complete {
		t.Errorf("%+v, %v after %d calls, want all 250", scan, err, calls)
	}
	calls = 0
	stalled := func(*tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error) {
		calls++
		return dialogPage(1, 100, 250), nil
	}
	if _, scan, err := listDialogsPaged(t.Context(), stalled, 200, ""); err != nil || calls != 2 || scan.Complete {
		t.Errorf("%+v, %v after %d calls, want a stop at the repeated page", scan, err, calls)
	}
}
