// Package schema implements the closed S1a JSON Schema subset: a load-time
// compiler that refuses everything outside the subset and a validator that
// reports only a JSON pointer and a keyword, never an instance value.
package schema

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// RuleOutsideSubset is the rule name of every compile refusal.
const RuleOutsideSubset = "schema_outside_subset"

// CompileError names the schema location and keyword, never a value.
type CompileError struct {
	Path    string
	Keyword string
}

func (e *CompileError) Error() string {
	return RuleOutsideSubset + " at " + e.Path + " keyword " + e.Keyword
}

// Violation is a validation failure: where and which keyword.
type Violation struct {
	Pointer string
	Keyword string
}

func (v *Violation) Error() string {
	return "schema violation at " + v.Pointer + " keyword " + v.Keyword
}

// Schema is a compiled, immutable schema.
type Schema struct {
	typ        string
	props      map[string]*Schema
	required   []string
	items      *Schema
	maxItems   int
	minItems   int
	maxLength  int
	hasMaxLen  bool
	minLength  int
	pattern    *regexp.Regexp
	enum       map[string]bool
	minimum    *float64
	maximum    *float64
	propNames  []string
	hasMaxItem bool
}

var allowedKeys = map[string]bool{
	"type": true, "properties": true, "required": true, "additionalProperties": true,
	"items": true, "maxItems": true, "minItems": true, "maxLength": true, "minLength": true,
	"pattern": true, "enum": true, "minimum": true, "maximum": true, "description": true,
}

var typeKeys = map[string]map[string]bool{
	"object":  {"properties": true, "required": true, "additionalProperties": true},
	"array":   {"items": true, "maxItems": true, "minItems": true},
	"string":  {"maxLength": true, "minLength": true, "pattern": true, "enum": true},
	"integer": {"minimum": true, "maximum": true},
	"number":  {"minimum": true, "maximum": true},
	"boolean": {},
}

// Compile compiles a schema decoded to the JSON data model.
func Compile(v any) (*Schema, error) { return compile(v, "") }

func bad(path, kw string) error { return &CompileError{Path: path, Keyword: kw} }

func ptr(path, seg string) string {
	seg = strings.ReplaceAll(strings.ReplaceAll(seg, "~", "~0"), "/", "~1")
	return path + "/" + seg
}

func intKeyword(m map[string]any, key, path string) (int, bool, error) {
	raw, ok := m[key]
	if !ok {
		return 0, false, nil
	}
	f, ok := raw.(float64)
	if !ok || f != math.Trunc(f) || f < 0 || f > 1<<31 {
		return 0, false, bad(path, key)
	}
	return int(f), true, nil
}

func compile(v any, path string) (*Schema, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, bad(path, "schema")
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !allowedKeys[k] {
			return nil, bad(path, k)
		}
	}
	t, ok := m["type"].(string)
	if !ok {
		return nil, bad(path, "type")
	}
	allowed, ok := typeKeys[t]
	if !ok {
		return nil, bad(path, "type")
	}
	for _, k := range keys {
		if k == "type" || k == "description" {
			continue
		}
		if !allowed[k] {
			return nil, bad(path, k)
		}
	}
	if d, ok := m["description"]; ok {
		if _, ok := d.(string); !ok {
			return nil, bad(path, "description")
		}
	}
	s := &Schema{typ: t}
	var err error
	switch t {
	case "object":
		if ap, ok := m["additionalProperties"]; !ok || ap != false {
			return nil, bad(path, "additionalProperties")
		}
		s.props = map[string]*Schema{}
		if raw, ok := m["properties"]; ok {
			pm, ok := raw.(map[string]any)
			if !ok {
				return nil, bad(path, "properties")
			}
			for name, sub := range pm {
				c, err := compile(sub, ptr(ptr(path, "properties"), name))
				if err != nil {
					return nil, err
				}
				s.props[name] = c
				s.propNames = append(s.propNames, name)
			}
			sort.Strings(s.propNames)
		}
		if raw, ok := m["required"]; ok {
			list, ok := raw.([]any)
			if !ok {
				return nil, bad(path, "required")
			}
			for _, e := range list {
				name, ok := e.(string)
				if !ok {
					return nil, bad(path, "required")
				}
				if _, declared := s.props[name]; !declared {
					return nil, bad(path, "required")
				}
				s.required = append(s.required, name)
			}
		}
	case "array":
		raw, ok := m["items"]
		if !ok {
			return nil, bad(path, "items")
		}
		if s.items, err = compile(raw, ptr(path, "items")); err != nil {
			return nil, err
		}
		var has bool
		if s.maxItems, has, err = intKeyword(m, "maxItems", path); err != nil || !has {
			return nil, bad(path, "maxItems")
		}
		s.hasMaxItem = true
		if s.minItems, _, err = intKeyword(m, "minItems", path); err != nil {
			return nil, err
		}
	case "string":
		if s.maxLength, s.hasMaxLen, err = intKeyword(m, "maxLength", path); err != nil {
			return nil, err
		}
		if s.minLength, _, err = intKeyword(m, "minLength", path); err != nil {
			return nil, err
		}
		if raw, ok := m["pattern"]; ok {
			p, ok := raw.(string)
			if !ok || !strings.HasPrefix(p, "^") || !strings.HasSuffix(p, "$") {
				return nil, bad(path, "pattern")
			}
			if s.pattern, err = regexp.Compile(p); err != nil {
				return nil, bad(path, "pattern")
			}
		}
		if raw, ok := m["enum"]; ok {
			list, ok := raw.([]any)
			if !ok || len(list) == 0 {
				return nil, bad(path, "enum")
			}
			s.enum = map[string]bool{}
			for _, e := range list {
				name, ok := e.(string)
				if !ok {
					return nil, bad(path, "enum")
				}
				s.enum[name] = true
			}
		}
		if !s.hasMaxLen && s.pattern == nil && s.enum == nil {
			return nil, bad(path, "maxLength")
		}
	case "integer", "number":
		for _, k := range []string{"minimum", "maximum"} {
			if raw, ok := m[k]; ok {
				f, ok := raw.(float64)
				if !ok {
					return nil, bad(path, k)
				}
				if k == "minimum" {
					s.minimum = &f
				} else {
					s.maximum = &f
				}
			}
		}
	}
	return s, nil
}

func fail(path, kw string) *Violation { return &Violation{Pointer: path, Keyword: kw} }

// Validate checks v (JSON data model) and returns nil or the first violation.
func (s *Schema) Validate(v any) *Violation { return s.validate(v, "") }

func (s *Schema) validate(v any, path string) *Violation {
	switch s.typ {
	case "object":
		m, ok := v.(map[string]any)
		if !ok {
			return fail(path, "type")
		}
		extra := make([]string, 0)
		for k := range m {
			if _, ok := s.props[k]; !ok {
				extra = append(extra, k)
			}
		}
		if len(extra) > 0 {
			sort.Strings(extra)
			return fail(ptr(path, extra[0]), "additionalProperties")
		}
		for _, r := range s.required {
			if _, ok := m[r]; !ok {
				return fail(path, "required")
			}
		}
		for _, name := range s.propNames {
			if val, ok := m[name]; ok {
				if viol := s.props[name].validate(val, ptr(path, name)); viol != nil {
					return viol
				}
			}
		}
	case "array":
		a, ok := v.([]any)
		if !ok {
			return fail(path, "type")
		}
		if len(a) > s.maxItems {
			return fail(path, "maxItems")
		}
		if len(a) < s.minItems {
			return fail(path, "minItems")
		}
		for i, e := range a {
			if viol := s.items.validate(e, ptr(path, strconv.Itoa(i))); viol != nil {
				return viol
			}
		}
	case "string":
		str, ok := v.(string)
		if !ok {
			return fail(path, "type")
		}
		n := utf8.RuneCountInString(str)
		if s.hasMaxLen && n > s.maxLength {
			return fail(path, "maxLength")
		}
		if n < s.minLength {
			return fail(path, "minLength")
		}
		if s.pattern != nil && !s.pattern.MatchString(str) {
			return fail(path, "pattern")
		}
		if s.enum != nil && !s.enum[str] {
			return fail(path, "enum")
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return fail(path, "type")
		}
	case "integer", "number":
		f, ok := v.(float64)
		if !ok {
			return fail(path, "type")
		}
		if s.typ == "integer" && f != math.Trunc(f) {
			return fail(path, "type")
		}
		if s.minimum != nil && f < *s.minimum {
			return fail(path, "minimum")
		}
		if s.maximum != nil && f > *s.maximum {
			return fail(path, "maximum")
		}
	}
	return nil
}

// Type reports the schema's type keyword.
func (s *Schema) Type() string { return s.typ }

// Property returns the compiled schema of a declared object property.
func (s *Schema) Property(name string) (*Schema, bool) {
	p, ok := s.props[name]
	return p, ok
}

// Property2 returns the declared property schema or nil.
func (s *Schema) Property2(name string) *Schema { return s.props[name] }

// PropertyNames returns the declared property names, sorted.
func (s *Schema) PropertyNames() []string { return s.propNames }

// RequiredProperty reports whether name is in required.
func (s *Schema) RequiredProperty(name string) bool {
	for _, r := range s.required {
		if r == name {
			return true
		}
	}
	return false
}

// Items returns the item schema of an array schema.
func (s *Schema) Items() *Schema { return s.items }

// MaxItems returns the maxItems bound of an array schema.
func (s *Schema) MaxItems() int { return s.maxItems }

// StringConstraints reports the string keywords: minLength, maxLength
// (with whether it is set) and whether a pattern or enum restricts values.
func (s *Schema) StringConstraints() (minLen, maxLen int, hasMax, restricted bool) {
	return s.minLength, s.maxLength, s.hasMaxLen, s.pattern != nil || s.enum != nil
}

// String describes the schema type for diagnostics (no values).
func (s *Schema) String() string { return fmt.Sprintf("schema(%s)", s.typ) }
