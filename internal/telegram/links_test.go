package telegram

import (
	"reflect"
	"testing"

	"github.com/gotd/td/tg"
)

func TestDecodeLinks(t *testing.T) {
	// "🙂 " is three UTF-16 units: offsets count UTF-16, not bytes or runes.
	text := "🙂 Senior Go developer @ Acme Cloud"
	ents := []tg.MessageEntityClass{
		&tg.MessageEntityBold{Offset: 0, Length: 2},
		&tg.MessageEntityTextURL{Offset: 3, Length: 19, URL: "https://Jobs.Example.com/vacancies/42-senior-go?utm_source=tg&uid=123#apply"},
		&tg.MessageEntityTextURL{Offset: 25, Length: 10, URL: "https://jobs.example.com/companies/acme"},
	}
	got := DecodeLinks(text, ents)
	want := []Link{
		{Text: "Senior Go developer", URL: "https://jobs.example.com/vacancies/42-senior-go"},
		{Text: "Acme Cloud", URL: "https://jobs.example.com/companies/acme"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
}

func TestDecodeLinks_RefusesUnsafe(t *testing.T) {
	text := "click here please"
	for _, u := range []string{
		"http://jobs.example.com/x",
		"javascript:alert(1)",
		"tg://resolve?domain=x",
		"https://user:pw@jobs.example.com/x",
		"https:///nohost",
		"https://:443/x",
		"https://jobs.example.com/a b",
	} {
		if got := DecodeLinks(text, []tg.MessageEntityClass{&tg.MessageEntityTextURL{Offset: 0, Length: 5, URL: u}}); got != nil {
			t.Errorf("%q: got %#v, want nothing", u, got)
		}
	}
	// An entity past the end of the text is skipped, not sliced.
	if got := DecodeLinks(text, []tg.MessageEntityClass{&tg.MessageEntityTextURL{Offset: 10, Length: 50, URL: "https://ok.example.com/"}}); got != nil {
		t.Errorf("out of range: got %#v", got)
	}
}

func TestDecodeLinks_Cap(t *testing.T) {
	ents := make([]tg.MessageEntityClass, 0, 30)
	for i := 0; i < 30; i++ {
		ents = append(ents, &tg.MessageEntityTextURL{Offset: 0, Length: 1, URL: "https://ok.example.com/"})
	}
	if n := len(DecodeLinks("x", ents)); n != maxLinksPerMessage {
		t.Fatalf("got %d links, want %d", n, maxLinksPerMessage)
	}
}

func TestDecodeMessagesRaw_CarriesLinks(t *testing.T) {
	r := &tg.MessagesMessages{Messages: []tg.MessageClass{&tg.Message{
		ID: 7, Message: "Go developer @ Acme", Date: 1,
		Entities: []tg.MessageEntityClass{&tg.MessageEntityTextURL{Offset: 0, Length: 12, URL: "https://jobs.example.com/v/1?t=secret"}},
	}}}
	out, _ := decodeMessagesRaw(r, &Dialog{ID: "user:1001", Title: "Alice"}, nil, nil, 10)
	if len(out) != 1 || !reflect.DeepEqual(out[0].Links, []Link{{Text: "Go developer", URL: "https://jobs.example.com/v/1"}}) {
		t.Fatalf("got %#v", out)
	}
}

func TestDecodeLinks_EmptyLabel(t *testing.T) {
	// A link over a zero-width space has nothing visible: the label is empty, never "[empty]".
	got := DecodeLinks("​", []tg.MessageEntityClass{&tg.MessageEntityTextURL{Offset: 0, Length: 1, URL: "https://ok.example.com/"}})
	if len(got) != 1 || got[0].Text != "" {
		t.Fatalf("got %#v", got)
	}
}

func TestMessageLinks_NoneFromServiceAccount(t *testing.T) {
	ents := []tg.MessageEntityClass{&tg.MessageEntityTextURL{Offset: 0, Length: 5, URL: "https://ok.example.com/auth/abc"}}
	svc := &tg.Message{Message: "login", PeerID: &tg.PeerUser{UserID: telegramServiceUserID}, Entities: ents}
	if got := messageLinks(svc); got != nil {
		t.Fatalf("service account: got %#v", got)
	}
	other := &tg.Message{Message: "login", PeerID: &tg.PeerUser{UserID: 1001}, Entities: ents}
	if got := messageLinks(other); len(got) != 1 {
		t.Fatalf("other sender: got %#v", got)
	}
}

func TestDecodeGlobalSearchMessages_CarriesLinks(t *testing.T) {
	r := &tg.MessagesMessages{Messages: []tg.MessageClass{&tg.Message{
		ID: 8, Message: "Go developer @ Acme", Date: 1, PeerID: &tg.PeerUser{UserID: 1001},
		Entities: []tg.MessageEntityClass{&tg.MessageEntityTextURL{Offset: 0, Length: 12, URL: "https://jobs.example.com/v/2#x"}},
	}}}
	out := decodeGlobalSearchMessages(r, nil, nil, 10, false)
	if len(out) != 1 || !reflect.DeepEqual(out[0].Links, []Link{{Text: "Go developer", URL: "https://jobs.example.com/v/2"}}) {
		t.Fatalf("got %#v", out)
	}
}
