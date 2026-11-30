package connector

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"sort"

	"github.com/mctlhq/mctl-telegram/internal/pa/connection"
	"github.com/mctlhq/mctl-telegram/internal/pa/jobs"
)

// modelResult is what the model reads of a tools/call result, and what the
// conversation records (#1594). shortened reports that messages were left
// out to fit jobs.MaxToolOutputBytes.
//
// A server may send one value twice: as JSON in a single text block and as
// structuredContent. Only when the two decode to the same value, nothing
// else is in the result and the call did not fail, the value alone is
// returned, compactly: nothing the model could read is lost. Every other
// result is returned as it came, for TruncateToolOutput to cap.
//
// A tg get_messages page that is still too long loses whole messages from
// its old end, and next_before_id is moved to the oldest one kept, so that
// the next read continues there. Cutting its bytes instead would drop the
// cursor, which follows the messages.
//
// The result stays external whatever it holds (T5).
func modelResult(server, tool string, raw []byte) (out []byte, shortened bool) {
	obj, ok := duplicatedValue(raw)
	if !ok {
		return raw, false
	}
	whole, ok := encodeResult(obj)
	if !ok {
		return raw, false
	}
	if len(whole) <= jobs.MaxToolOutputBytes || server != string(connection.ServerTG) || tool != "get_messages" {
		return whole, false
	}
	if page, ok := shortenPage(obj); ok {
		return page, true
	}
	return whole, false
}

// duplicatedValue returns the object a successful result carries both as
// its only text block and as structuredContent.
func duplicatedValue(raw []byte) (map[string]any, bool) {
	var env map[string]json.RawMessage
	if json.Unmarshal(raw, &env) != nil {
		return nil, false
	}
	for k, v := range env {
		switch k {
		case "content", "structuredContent":
		case "isError":
			if string(v) != "false" {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	var content []map[string]any
	if json.Unmarshal(env["content"], &content) != nil || len(content) != 1 {
		return nil, false
	}
	text, isText := content[0]["text"].(string)
	if !isText || content[0]["type"] != "text" || len(content[0]) != 2 {
		return nil, false
	}
	structured, ok := decodeExact(env["structuredContent"])
	if !ok {
		return nil, false
	}
	fromText, ok := decodeExact([]byte(text))
	if !ok || !reflect.DeepEqual(structured, fromText) {
		return nil, false
	}
	obj, ok := structured.(map[string]any)
	return obj, ok
}

// decodeExact decodes exactly one JSON value, keeping numbers as written:
// a Telegram id does not survive a float64.
func decodeExact(b []byte) (any, bool) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return nil, false
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, false
	}
	return v, true
}

// encodeResult writes obj without indentation and without HTML escaping,
// its plain members before its lists and objects, so that the notice and
// the cursor of a page come before its messages.
func encodeResult(obj map[string]any) ([]byte, bool) {
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	nested := func(k string) bool {
		switch obj[k].(type) {
		case []any, map[string]any:
			return true
		}
		return false
	}
	sort.Slice(keys, func(i, j int) bool {
		if a, b := nested(keys[i]), nested(keys[j]); a != b {
			return b
		}
		return keys[i] < keys[j]
	})
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	write := func(v any) bool {
		if enc.Encode(v) != nil {
			return false
		}
		buf.Truncate(buf.Len() - 1) // the encoder's newline
		return true
	}
	buf.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		if !write(k) {
			return nil, false
		}
		buf.WriteByte(':')
		if !write(obj[k]) {
			return nil, false
		}
	}
	buf.WriteByte('}')
	return buf.Bytes(), true
}

// shortenPage keeps the most messages of a newest-first page that fit, and
// at least one. It refuses a page whose ids are not strictly descending:
// there no cursor would say what was left out.
func shortenPage(obj map[string]any) ([]byte, bool) {
	msgs, ok := obj["messages"].([]any)
	if !ok || len(msgs) < 2 {
		return nil, false
	}
	ids := make([]json.Number, len(msgs))
	var last int64
	for i, m := range msgs {
		fields, ok := m.(map[string]any)
		if !ok {
			return nil, false
		}
		n, ok := fields["id"].(json.Number)
		if !ok {
			return nil, false
		}
		id, err := n.Int64()
		if err != nil || id <= 0 || (i > 0 && id >= last) {
			return nil, false
		}
		ids[i], last = n, id
	}
	page := func(n int) ([]byte, bool) {
		cut := make(map[string]any, len(obj)+1)
		for k, v := range obj {
			cut[k] = v
		}
		cut["messages"] = msgs[:n]
		cut["next_before_id"] = ids[n-1]
		return encodeResult(cut)
	}
	// The first count that does not fit; one less does.
	n := sort.Search(len(msgs), func(n int) bool {
		b, ok := page(n + 1)
		return !ok || len(b) > jobs.MaxToolOutputBytes
	})
	// With not even one message fitting, the byte cap cuts that one.
	return page(max(n, 1))
}
