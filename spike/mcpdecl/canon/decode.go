// Package canon decodes YAML and JSON to the closed JSON data model, encodes
// RFC 8785 (JCS) bytes and computes the three digests of the digest contract.
package canon

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Named refusal rules of the decoders.
const (
	RuleInvalidUTF8     = "invalid_utf8"
	RuleAnchorOrAlias   = "yaml_anchor_or_alias"
	RuleTag             = "yaml_tag"
	RuleMergeKey        = "yaml_merge_key"
	RuleNonStringKey    = "non_string_key"
	RuleDuplicateKey    = "duplicate_key"
	RuleNonJSONYAML     = "non_json_yaml"
	RuleNumberRange     = "number_out_of_range"
	RuleMultiDocument   = "multi_document"
	RuleSyntax          = "syntax"
	RuleTrailingData    = "trailing_data"
	RuleLoneSurrogate   = "unpaired_surrogate"
	maxIntegerMagnitude = 1<<53 - 1
)

// Error is a refusal naming the rule and a JSON pointer, never a value.
type Error struct {
	Rule string
	Path string
}

func (e *Error) Error() string { return "canon: " + e.Rule + " at " + e.Path }

func refuse(rule, path string) error { return &Error{Rule: rule, Path: path} }

func pointer(path string, seg string) string {
	seg = strings.ReplaceAll(seg, "~", "~0")
	seg = strings.ReplaceAll(seg, "/", "~1")
	return path + "/" + seg
}

// DecodeYAML decodes one YAML document restricted to the JSON data model.
// Values are map[string]any, []any, string, float64, bool and nil.
func DecodeYAML(data []byte) (any, error) {
	if !utf8.Valid(data) {
		return nil, refuse(RuleInvalidUTF8, "")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var root yaml.Node
	if err := dec.Decode(&root); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, refuse(RuleSyntax, "")
		}
		return nil, refuse(RuleSyntax, "")
	}
	// Only a clean end of stream is one document. A second document, valid
	// or not, is refused rather than ignored.
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, refuse(RuleMultiDocument, "")
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) != 1 {
		return nil, refuse(RuleSyntax, "")
	}
	return walkNode(root.Content[0], "")
}

func walkNode(n *yaml.Node, path string) (any, error) {
	if n.Kind == yaml.AliasNode {
		return nil, refuse(RuleAnchorOrAlias, path)
	}
	if n.Anchor != "" {
		return nil, refuse(RuleAnchorOrAlias, path)
	}
	if n.Style&yaml.TaggedStyle != 0 {
		return nil, refuse(RuleTag, path)
	}
	switch n.Kind {
	case yaml.MappingNode:
		out := make(map[string]any, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Kind != yaml.ScalarNode {
				return nil, refuse(RuleNonStringKey, path)
			}
			if k.Anchor != "" {
				return nil, refuse(RuleAnchorOrAlias, path)
			}
			if k.Style&yaml.TaggedStyle != 0 {
				return nil, refuse(RuleTag, path)
			}
			if k.Tag == "!!merge" {
				return nil, refuse(RuleMergeKey, path)
			}
			if k.ShortTag() != "!!str" {
				return nil, refuse(RuleNonStringKey, path)
			}
			if _, dup := out[k.Value]; dup {
				return nil, refuse(RuleDuplicateKey, pointer(path, k.Value))
			}
			val, err := walkNode(v, pointer(path, k.Value))
			if err != nil {
				return nil, err
			}
			out[k.Value] = val
		}
		return out, nil
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for i, c := range n.Content {
			val, err := walkNode(c, pointer(path, strconv.Itoa(i)))
			if err != nil {
				return nil, err
			}
			out = append(out, val)
		}
		return out, nil
	case yaml.ScalarNode:
		return scalar(n, path)
	}
	return nil, refuse(RuleNonJSONYAML, path)
}

func scalar(n *yaml.Node, path string) (any, error) {
	switch n.ShortTag() {
	case "!!str":
		return n.Value, nil
	case "!!null":
		return nil, nil
	case "!!bool":
		var b bool
		if err := n.Decode(&b); err != nil {
			return nil, refuse(RuleNonJSONYAML, path)
		}
		return b, nil
	case "!!int":
		var v any
		if err := n.Decode(&v); err != nil {
			return nil, refuse(RuleNumberRange, path)
		}
		switch x := v.(type) {
		case int:
			return checkInt(int64(x), path)
		case int64:
			return checkInt(x, path)
		default:
			return nil, refuse(RuleNumberRange, path)
		}
	case "!!float":
		var f float64
		if err := n.Decode(&f); err != nil {
			return nil, refuse(RuleNumberRange, path)
		}
		if math.IsInf(f, 0) || math.IsNaN(f) {
			return nil, refuse(RuleNumberRange, path)
		}
		return f, nil
	}
	return nil, refuse(RuleNonJSONYAML, path)
}

func checkInt(x int64, path string) (any, error) {
	if x > maxIntegerMagnitude || x < -maxIntegerMagnitude {
		return nil, refuse(RuleNumberRange, path)
	}
	return float64(x), nil
}

// DecodeJSON decodes one JSON document to the same data model, refusing
// duplicate keys, trailing data, invalid UTF-8 and unpaired surrogate
// escapes.
func DecodeJSON(data []byte) (any, error) {
	if !utf8.Valid(data) {
		return nil, refuse(RuleInvalidUTF8, "")
	}
	if hasLoneSurrogate(data) {
		return nil, refuse(RuleLoneSurrogate, "")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := jsonValue(dec, "")
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, refuse(RuleTrailingData, "")
	}
	return v, nil
}

func jsonValue(dec *json.Decoder, path string) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, refuse(RuleSyntax, path)
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			out := map[string]any{}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, refuse(RuleSyntax, path)
				}
				key, ok := kt.(string)
				if !ok {
					return nil, refuse(RuleNonStringKey, path)
				}
				if _, dup := out[key]; dup {
					return nil, refuse(RuleDuplicateKey, pointer(path, key))
				}
				val, err := jsonValue(dec, pointer(path, key))
				if err != nil {
					return nil, err
				}
				out[key] = val
			}
			if _, err := dec.Token(); err != nil {
				return nil, refuse(RuleSyntax, path)
			}
			return out, nil
		case '[':
			out := []any{}
			for dec.More() {
				val, err := jsonValue(dec, pointer(path, strconv.Itoa(len(out))))
				if err != nil {
					return nil, err
				}
				out = append(out, val)
			}
			if _, err := dec.Token(); err != nil {
				return nil, refuse(RuleSyntax, path)
			}
			return out, nil
		}
		return nil, refuse(RuleSyntax, path)
	case json.Number:
		s := t.String()
		if !strings.ContainsAny(s, ".eE") {
			i, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return nil, refuse(RuleNumberRange, path)
			}
			return checkInt(i, path)
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
			return nil, refuse(RuleNumberRange, path)
		}
		return f, nil
	case string, bool, nil:
		return t, nil
	}
	return nil, fmt.Errorf("canon: unexpected token")
}

// hasLoneSurrogate reports whether a string in data carries a \uXXXX escape
// for a surrogate code point that is not part of a high-low pair.
// encoding/json replaces such an escape with U+FFFD, so "\ud800" and
// "\ufffd" would otherwise decode to the same string and the same digest.
// The input is already valid UTF-8, so only ASCII escapes need scanning;
// malformed escapes are left to the decoder, which refuses them as syntax.
func hasLoneSurrogate(data []byte) bool {
	inString := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if !inString {
			if c == '"' {
				inString = true
			}
			continue
		}
		switch c {
		case '"':
			inString = false
		case '\\':
			if i+1 >= len(data) {
				return false
			}
			if data[i+1] != 'u' {
				i++
				continue
			}
			r, ok := hex4(data, i+2)
			if !ok {
				return false
			}
			i += 5
			switch {
			case r >= 0xDC00 && r <= 0xDFFF:
				return true
			case r >= 0xD800 && r <= 0xDBFF:
				if i+6 >= len(data) || data[i+1] != '\\' || data[i+2] != 'u' {
					return true
				}
				lo, ok := hex4(data, i+3)
				if !ok || lo < 0xDC00 || lo > 0xDFFF {
					return true
				}
				i += 6
			}
		}
	}
	return false
}

func hex4(data []byte, at int) (rune, bool) {
	if at+4 > len(data) {
		return 0, false
	}
	v, err := strconv.ParseUint(string(data[at:at+4]), 16, 32)
	if err != nil {
		return 0, false
	}
	return rune(v), true
}
