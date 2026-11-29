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
	maxLinkTextRunes   = 200
)

// DecodeLinks returns the text-URL entities of a message.
//
// Both fields are sender-controlled and leave the tool OUTSIDE the
// <telegram-content> wrapper, so they are narrowed hard:
//   - https only, a host, no user info;
//   - the query and fragment are dropped: bots put per-recipient tokens there
//     (start parameters, login and tracking ids), and the reader of a tool
//     result may not be the account owner;
//   - the visible text is sanitized like a name, capped at 200 runes, and
//     passed through the same code/IP redaction as message text.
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
		label := sanitize.SensitiveTelegramContent(sanitize.Name(string(utf16.Decode(units[te.Offset:te.Offset+te.Length])), maxLinkTextRunes))
		out = append(out, Link{Text: label, URL: u})
		if len(out) >= maxLinksPerMessage {
			break
		}
	}
	return out
}

func cleanLinkURL(raw string) string {
	if len(raw) > maxLinkURLLength || strings.ContainsAny(raw, " \t\r\n") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" || u.User != nil || u.Opaque != "" {
		return ""
	}
	clean := url.URL{Scheme: "https", Host: strings.ToLower(u.Host), Path: u.Path, RawPath: u.RawPath}
	return clean.String()
}
