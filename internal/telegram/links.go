package telegram

import (
	"net/url"
	"strings"
	"unicode/utf16"

	"github.com/gotd/td/tg"
	"github.com/mctlhq/mctl-telegram/internal/sanitize"
)

// Link is a hyperlink hidden behind message text (a text-URL entity): the
// words a reader sees and where they lead. Plain URLs typed into the text are
// already in Message.Text and are not repeated here.
type Link struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

const (
	maxLinksPerMessage = 20
	maxLinkURLLength   = 2048
	maxLinkTextRunes   = 100
)

// DecodeLinks returns the text-URL entities of a message.
//
// Both fields are sender-controlled and leave the tool OUTSIDE the
// <telegram-content> wrapper, so they are narrowed hard:
//   - https only, a host, no user info;
//   - the query and fragment are dropped: bots put per-recipient tokens there
//     (start parameters, login and tracking ids), and the reader of a tool
//     result may not be the account owner;
//   - the visible text is sanitized like a name, capped at 100 runes (the
//     cap of from and peer_title), and passed through the same code/IP
//     redaction as message text; a label with nothing visible is empty.
//
// The path is kept, as for a URL typed into the text, which Message.Text
// already returns in full. Messages from Telegram's service account carry
// login links, so messageLinks returns none for them.
//
// Entity offsets and lengths count UTF-16 code units (Telegram API), not bytes
// or runes. An entity that does not fit the text is skipped.
func DecodeLinks(text string, entities []tg.MessageEntityClass) []Link {
	if len(entities) == 0 {
		return nil
	}
	var units []uint16
	var out []Link
	for _, e := range entities {
		te, ok := e.(*tg.MessageEntityTextURL)
		if !ok {
			continue
		}
		u := cleanLinkURL(te.URL)
		if u == "" {
			continue
		}
		if units == nil {
			units = utf16.Encode([]rune(text))
		}
		if te.Offset < 0 || te.Length <= 0 || te.Offset+te.Length > len(units) {
			continue
		}
		label := sanitize.Name(string(utf16.Decode(units[te.Offset:te.Offset+te.Length])), maxLinkTextRunes)
		if label == emptyNamePlaceholder {
			label = ""
		}
		label = sanitize.SensitiveTelegramContent(label)
		out = append(out, Link{Text: label, URL: u})
		if len(out) >= maxLinksPerMessage {
			break
		}
	}
	return out
}

// emptyNamePlaceholder is what sanitize.Name returns for text with nothing visible.
const emptyNamePlaceholder = "[empty]"

// telegramServiceUserID is the account that sends login codes and links.
const telegramServiceUserID = 777000

// messageLinks is DecodeLinks for a whole message: none from the service account.
func messageLinks(msg *tg.Message) []Link {
	for _, p := range []tg.PeerClass{msg.FromID, msg.PeerID} {
		if u, ok := p.(*tg.PeerUser); ok && u.UserID == telegramServiceUserID {
			return nil
		}
	}
	return DecodeLinks(msg.Message, msg.Entities)
}

func cleanLinkURL(raw string) string {
	if len(raw) > maxLinkURLLength || strings.ContainsAny(raw, " \t\r\n") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
		return ""
	}
	clean := url.URL{Scheme: "https", Host: strings.ToLower(u.Host), Path: u.Path, RawPath: u.RawPath}
	return clean.String()
}
