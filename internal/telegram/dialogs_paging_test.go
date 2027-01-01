package telegram

import (
	"errors"
	"fmt"
	"slices"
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
		{name: "limit past the first page", limit: 200, want: 150, calls: 3, complete: true},
		{name: "query past the first page", limit: 10, query: "bob", want: 2, calls: 3, complete: true},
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
	if err != nil || calls != 4 || len(got) != 3 || !scan.Complete {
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
	if err != nil || calls != 4 || scan.Scanned != 250 || !scan.Complete {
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

// A chat that appears while the pages are read can be made up for in the count
// by a deleted one. The second look at the top catches it.
func TestListDialogsPagedListChanged(t *testing.T) {
	for _, tt := range []struct {
		name string
		top  func() (tg.MessagesDialogsClass, error)
	}{
		{name: "new chat on top", top: func() (tg.MessagesDialogsClass, error) { return dialogPage(900, 900, 150), nil }},
		{name: "list grew below the top", top: func() (tg.MessagesDialogsClass, error) { return dialogPage(1, 100, 151), nil }},
		{name: "second look fails", top: func() (tg.MessagesDialogsClass, error) { return nil, errors.New("FLOOD_WAIT") }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls int
			fetch := func(*tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error) {
				switch calls++; calls {
				case 1:
					return dialogPage(1, 100, 150), nil
				case 2:
					return dialogPage(101, 150, 150), nil
				}
				return tt.top()
			}
			got, scan, err := listDialogsPaged(t.Context(), fetch, 200, "")
			if err != nil || len(got) != 150 || scan.Complete {
				t.Errorf("got %d dialogs, %+v, %v, want 150 marked incomplete", len(got), scan, err)
			}
		})
	}
}

func TestListDialogsPagedCallBound(t *testing.T) {
	var calls int
	fetch := func(*tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error) {
		calls++
		return dialogPage((calls-1)*100+1, calls*100, 5000), nil
	}
	hidden := make([]string, 0, 2000)
	for i := 1; i <= 2000; i++ {
		hidden = append(hidden, fmt.Sprintf("user:%d", i))
	}
	got, scan, err := listDialogsPaged(hiddenCtx(hidden...), fetch, 50, "")
	if err != nil || calls != maxDialogPages || len(got) != 0 || scan.Complete {
		t.Errorf("got %d dialogs in %d calls, %+v, %v", len(got), calls, scan, err)
	}
}

// Telegram can answer with no dialogs while reporting some: not an error, and
// not a complete listing.
func TestListDialogsPagedEmptyFirstPage(t *testing.T) {
	fetch := func(*tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error) {
		return &tg.MessagesDialogsSlice{Count: 150}, nil
	}
	got, scan, err := listDialogsPaged(t.Context(), fetch, 50, "")
	if err != nil || len(got) != 0 || scan.Complete {
		t.Errorf("got %d dialogs, %+v, %v", len(got), scan, err)
	}
}

// liveList serves a list that can change between calls, paged by the offset peer
// as Telegram pages it.
func liveList(ids *[]int) func(*tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error) {
	return func(req *tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error) {
		from := 0
		if p, ok := req.OffsetPeer.(*tg.InputPeerUser); ok {
			from = slices.Index(*ids, int(p.UserID)) + 1
		}
		page := &tg.MessagesDialogsSlice{Count: len(*ids)}
		for _, id := range (*ids)[from:min(from+req.Limit, len(*ids))] {
			one := dialogPage(id, id, 0)
			page.Dialogs = append(page.Dialogs, one.Dialogs...)
			page.Users = append(page.Users, one.Users...)
			page.Messages = append(page.Messages, one.Messages...)
		}
		return page, nil
	}
}

// One chat read on the first page is deleted and a new one appears above the
// cursor before the second page: the count still matches, the listing is not
// complete. Tried at every place above the cursor the new chat can take.
func TestListDialogsPagedDeleteAndCreateBetweenPages(t *testing.T) {
	for at := range 99 {
		ids := make([]int, 150)
		for i := range ids {
			ids[i] = i + 1
		}
		list := liveList(&ids)
		var calls int
		fetch := func(req *tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error) {
			if calls++; calls == 2 {
				ids = slices.Insert(slices.Delete(ids, 4, 5), at, 900)
			}
			return list(req)
		}
		got, scan, err := listDialogsPaged(t.Context(), fetch, 200, "")
		if err != nil || len(got) != 150 || scan.Scanned != 150 || calls != 3 {
			t.Fatalf("at %d: got %d dialogs in %d calls, %+v, %v", at, len(got), calls, scan, err)
		}
		if scan.Complete {
			t.Fatalf("at %d: complete, but the new chat was never read", at)
		}
	}
}

// A dialog the reply cannot name takes no place in the result.
func TestListDialogsPagedUnnamedDialog(t *testing.T) {
	ids := make([]int, 150)
	for i := range ids {
		ids[i] = i + 1
	}
	list := liveList(&ids)
	fetch := func(req *tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error) {
		res, err := list(req)
		page := res.(*tg.MessagesDialogsSlice)
		page.Users = slices.DeleteFunc(page.Users, func(u tg.UserClass) bool { return u.GetID() == 5 })
		return page, err
	}
	got, scan, err := listDialogsPaged(t.Context(), fetch, 120, "")
	if err != nil || len(got) != 120 || scan.Scanned != 120 {
		t.Errorf("got %d dialogs, %+v, %v, want 120", len(got), scan, err)
	}
	// Asking past the end of the list: the unnamed one is missing, so the
	// listing is not complete.
	got, scan, err = listDialogsPaged(t.Context(), fetch, 200, "")
	if err != nil || len(got) != 149 || scan.Complete {
		t.Errorf("got %d dialogs, %+v, %v, want 149 incomplete", len(got), scan, err)
	}
}

// On a list of three pages a chat at rank 120 is deleted after page two and a
// new one appears on top: the pages still add up to the total, so only the
// confirming read keeps the empty answer from being called complete.
func TestListDialogsPagedDeleteAndCreateAfterSecondPage(t *testing.T) {
	ids := make([]int, 250)
	for i := range ids {
		ids[i] = i + 1
	}
	list := liveList(&ids)
	var calls int
	fetch := func(req *tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error) {
		if calls++; calls == 3 {
			ids = slices.Insert(slices.Delete(ids, 119, 120), 0, 900)
		}
		return list(req)
	}
	got, scan, err := listDialogsPaged(t.Context(), fetch, 10, "no such chat")
	if err != nil || len(got) != 0 || calls != 4 || scan.Scanned != 250 || scan.Complete {
		t.Errorf("got %d, %+v, %v after %d calls, want 250 read and incomplete", len(got), scan, err, calls)
	}
}

// Hidden chats ahead of the visible one must not shrink the pages and use up
// the page allowance.
func TestListDialogsPagedSmallLimitHiddenFirst(t *testing.T) {
	ids := make([]int, 150)
	hidden := make([]string, 0, 10)
	for i := range ids {
		ids[i] = i + 1
		if i < 10 {
			hidden = append(hidden, fmt.Sprintf("user:%d", i+1))
		}
	}
	got, scan, err := listDialogsPaged(hiddenCtx(hidden...), liveList(&ids), 1, "")
	if err != nil || len(got) != 1 || got[0].ID != "user:11" || scan.Complete {
		t.Errorf("got %+v, %+v, %v, want user:11 of an incomplete list", got, scan, err)
	}
}
