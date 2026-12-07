package schema

import (
	"strings"
	"testing"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/canon"
)

func compileJSON(t *testing.T, s string) (*Schema, error) {
	t.Helper()
	v, err := canon.DecodeJSON([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return Compile(v)
}

const good = `{"type":"object","required":["n"],"additionalProperties":false,
 "properties":{"n":{"type":"string","maxLength":5},
 "p":{"type":"string","pattern":"^[a-z]{1,3}$"},
 "e":{"type":"string","enum":["x","y"]},
 "i":{"type":"integer","minimum":1,"maximum":9},
 "b":{"type":"boolean"},
 "a":{"type":"array","maxItems":2,"minItems":1,"items":{"type":"number"}}}}`

func TestValidate(t *testing.T) {
	s, err := compileJSON(t, good)
	if err != nil {
		t.Fatal(err)
	}
	ok := []string{`{"n":"abc"}`, `{"n":"a","p":"ab","e":"x","i":3,"b":true,"a":[1.5]}`}
	for _, in := range ok {
		v, _ := canon.DecodeJSON([]byte(in))
		if viol := s.Validate(v); viol != nil {
			t.Errorf("%s: %v", in, viol)
		}
	}
	bad := map[string]string{
		`{}`:                    "required",
		`{"n":1}`:               "type",
		`{"n":"abcdef"}`:        "maxLength",
		`{"n":"a","z":1}`:       "additionalProperties",
		`{"n":"a","p":"A"}`:     "pattern",
		`{"n":"a","e":"q"}`:     "enum",
		`{"n":"a","i":0}`:       "minimum",
		`{"n":"a","i":10}`:      "maximum",
		`{"n":"a","i":1.5}`:     "type",
		`{"n":"a","a":[]}`:      "minItems",
		`{"n":"a","a":[1,2,3]}`: "maxItems",
		`{"n":"a","b":"t"}`:     "type",
	}
	for in, kw := range bad {
		v, _ := canon.DecodeJSON([]byte(in))
		viol := s.Validate(v)
		if viol == nil || viol.Keyword != kw {
			t.Errorf("%s: got %v want keyword %s", in, viol, kw)
		}
	}
}

func TestViolationHasNoValue(t *testing.T) {
	s, _ := compileJSON(t, good)
	v, _ := canon.DecodeJSON([]byte(`{"n":"SENTINEL-VALUE-123"}`))
	viol := s.Validate(v)
	if viol == nil || strings.Contains(viol.Error(), "SENTINEL") {
		t.Fatalf("violation %v", viol)
	}
	v, _ = canon.DecodeJSON([]byte(`{"n":"a","SENTINEL-KEY":1}`))
	viol = s.Validate(v)
	if viol == nil || viol.Keyword != "additionalProperties" {
		t.Fatalf("violation %v", viol)
	}
}

func TestRefusals(t *testing.T) {
	cases := []string{
		`{"$ref":"#/x"}`, `{"$ref":"https://x.test/s.json"}`, `{"$id":"x","type":"string","maxLength":1}`,
		`{"$schema":"x","type":"string","maxLength":1}`, `{"$defs":{},"type":"string","maxLength":1}`,
		`{"allOf":[]}`, `{"anyOf":[]}`, `{"oneOf":[]}`, `{"not":{}}`, `{"if":{}}`,
		`{"type":"string","maxLength":1,"format":"uri"}`,
		`{"type":"object","additionalProperties":false,"patternProperties":{}}`,
		`{"type":"object","additionalProperties":true}`,
		`{"type":"object","additionalProperties":{"type":"string","maxLength":1}}`,
		`{"type":"object"}`,
		`true`,
		`{"type":"string"}`,
		`{"type":"array","items":{"type":"boolean"}}`,
		`{"type":"string","pattern":"abc"}`,
		`{"type":"string","pattern":"^(abc$"}`,
		`{"type":"string","enum":[1]}`,
		`{"type":"null"}`,
		`{"type":"string","maxLength":1,"minimum":1}`,
		`{"type":"object","additionalProperties":false,"required":["x"]}`,
	}
	for _, c := range cases {
		v, err := canon.DecodeJSON([]byte(c))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Compile(v); err == nil {
			t.Errorf("accepted %s", c)
		} else if ce, ok := err.(*CompileError); !ok || !strings.Contains(ce.Error(), RuleOutsideSubset) {
			t.Errorf("%s: wrong error %v", c, err)
		}
	}
}
