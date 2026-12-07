package canon

import (
	"os"
	"testing"
)

func TestNumberVectors(t *testing.T) {
	// RFC 8785 appendix B vectors (IEEE-754 bit patterns rendered to text).
	cases := map[float64]string{
		0:                      "0",
		9007199254740991:       "9007199254740991",
		-9007199254740991:      "-9007199254740991",
		5e-324:                 "5e-324",
		1.7976931348623157e308: "1.7976931348623157e+308",
		4.5:                    "4.5",
		2e-3:                   "0.002",
		0.000001:               "0.000001",
		1e-7:                   "1e-7",
		1e21:                   "1e+21",
		1e20:                   "100000000000000000000",
		333333333.3333332:      "333333333.3333332",
		9.999999999999997e22:   "9.999999999999997e+22",
		1e23:                   "1e+23",
		295147905179352830000:  "295147905179352830000",
		-0.5:                   "-0.5",
	}
	for f, want := range cases {
		got, err := formatNumber(f)
		if err != nil || got != want {
			t.Errorf("formatNumber(%v) = %q, %v; want %q", f, got, err, want)
		}
	}
}

func TestJCSSectionExample(t *testing.T) {
	// RFC 8785 section 3.2.3 example.
	in := `{"numbers":[333333333.33333329,1E30,4.50,2e-3,0.000000000000000000000000001],"string":"\u20ac$\u000F\u000aA'\u0042\u0022\u005c\\\"/","literals":[null,true,false]}`
	v, err := DecodeJSON([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	b, err := JCS(v)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\"literals\":[null,true,false],\"numbers\":[333333333.3333333,1e+30,4.5,0.002,1e-27],\"string\":\"\u20ac$\\u000f\\nA'B\\\"\\\\\\\\\\\"/\"}"
	if string(b) != want {
		t.Fatalf("got %s\nwant %s", b, want)
	}
}

func TestKeyOrderUTF16(t *testing.T) {
	// RFC 8785 section 3.2.3: sorting by UTF-16 code units.
	v, err := DecodeJSON([]byte("{\"\\ud83d\\ude00\":1,\"\\ufb33\":2,\"a\":3,\"\\u20ac\":4}"))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := JCS(v)
	want := "{\"a\":3,\"\u20ac\":4,\"\U0001F600\":1,\"\ufb33\":2}"
	if string(b) != want {
		t.Fatalf("got %s want %s", b, want)
	}
}

func TestKeyOrderAndWhitespaceIrrelevant(t *testing.T) {
	a, err := DecodeYAML([]byte("b: 1\na: [1, 2]\n"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := DecodeJSON([]byte(" {\"a\" : [1,\n2], \"b\":1}"))
	if err != nil {
		t.Fatal(err)
	}
	da, _ := DigestOf(a)
	db, _ := DigestOf(b)
	if da != db {
		t.Fatalf("digests differ: %s %s", da, db)
	}
}

func TestYAMLRefusals(t *testing.T) {
	cases := map[string]struct{ in, rule string }{
		"anchor":                    {"a: &x 1\n", RuleAnchorOrAlias},
		"alias":                     {"a: &x 1\nb: *x\n", RuleAnchorOrAlias},
		"tag":                       {"a: !!str 1\n", RuleTag},
		"custom tag":                {"a: !foo 1\n", RuleTag},
		"merge":                     {"a: &x {k: 1}\nb:\n  <<: *x\n", RuleAnchorOrAlias},
		"merge only":                {"b:\n  <<: {k: 1}\n", RuleMergeKey},
		"int key":                   {"1: a\n", RuleNonStringKey},
		"null key":                  {"~: a\n", RuleNonStringKey},
		"duplicate":                 {"a: 1\na: 2\n", RuleDuplicateKey},
		"dup flow":                  {"{a: 1, a: 2}\n", RuleDuplicateKey},
		"timestamp":                 {"a: 2001-12-14\n", RuleNonJSONYAML},
		"binary":                    {"a: !!binary aGk=\n", RuleTag},
		"huge int":                  {"a: 9007199254740993\n", RuleNumberRange},
		"inf":                       {".inf\n", RuleNumberRange},
		"multi doc":                 {"a: 1\n---\nb: 2\n", RuleMultiDocument},
		"multi doc, invalid second": {"a: 1\n---\n[\n", RuleMultiDocument},
		"bad utf8":                  {"a: \xff\n", RuleInvalidUTF8},
		"complex key":               {"? [a]\n: 1\n", RuleNonStringKey},
		"lone high surrogate":       {"a: \"\\ud800\"\n", RuleSyntax},
		"lone low surrogate":        {"a: \"\\udfff\"\n", RuleSyntax},
	}
	for name, c := range cases {
		_, err := DecodeYAML([]byte(c.in))
		ce, ok := err.(*Error)
		if !ok || ce.Rule != c.rule {
			t.Errorf("%s: got %v, want rule %s", name, err, c.rule)
		}
	}
}

func TestJSONRefusals(t *testing.T) {
	cases := map[string]struct{ in, rule string }{
		"duplicate": {`{"a":1,"a":2}`, RuleDuplicateKey},
		"trailing":  {`{"a":1} 2`, RuleTrailingData},
		"huge":      {`9007199254740993`, RuleNumberRange},
		"overflow":  {`1e999`, RuleNumberRange},
		"utf8":      {"\"\xff\"", RuleInvalidUTF8},
		"syntax":    {`{"a":`, RuleSyntax},
		// encoding/json turns these into U+FFFD; they must not share a
		// digest with "\ufffd".
		"lone high":            {`"\ud800"`, RuleLoneSurrogate},
		"lone low":             {`"\udfff"`, RuleLoneSurrogate},
		"high then text":       {`"\ud800x"`, RuleLoneSurrogate},
		"high then non-low":    {`"\ud800\u0041"`, RuleLoneSurrogate},
		"high then high":       {`"\ud800\ud800"`, RuleLoneSurrogate},
		"reversed pair":        {`"\udc00\ud800"`, RuleLoneSurrogate},
		"lone in key":          {`{"\udfff":1}`, RuleLoneSurrogate},
		"lone at end of input": {`"\ud800`, RuleLoneSurrogate},
	}
	for name, c := range cases {
		_, err := DecodeJSON([]byte(c.in))
		ce, ok := err.(*Error)
		if !ok || ce.Rule != c.rule {
			t.Errorf("%s: got %v, want rule %s", name, err, c.rule)
		}
	}
}

func TestJSONSurrogatesAccepted(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"pair":             {`"\ud83d\ude00"`, "\U0001F600"},
		"escaped slash":    {`"\\ud800"`, `\ud800`},
		"replacement char": {`"\ufffd"`, "\uFFFD"},
		"bmp":              {`"\u00e9"`, "\u00e9"},
	}
	for name, c := range cases {
		v, err := DecodeJSON([]byte(c.in))
		if err != nil || v != c.want {
			t.Errorf("%s: got %q, %v; want %q", name, v, err, c.want)
		}
	}
}

func TestNormativeDigests(t *testing.T) {
	want := map[string][3]string{
		"catalog-a": {
			"sha256:c380028a14cffb32ca5afb1d954b4479843aa13d3fa9b6f4370ff200fbe3c1b2",
			"sha256:7935734da8f2d0cd2c674b62843dd094b06570a9e70f327fe63e9cfad73d2017",
			"sha256:60b71bca089469eaa89aaaa936e4bccc8a97e004a23a9a4d2d4d793afd4973d0",
		},
		"catalog-b": {
			"sha256:a157744c9597efcc810b41489f98c00a9bc85f7a343c79ee0c1ddf8eb4c67c43",
			"sha256:cb9d68f9072f0cc4ef9135dac647a67da6167426901d36fcf8676d19d373e060",
			"sha256:74c482aaff6e790f9ded4ade4529609c1b1c4548c442a192c8848853dba7d459",
		},
	}
	for name, w := range want {
		dir := "../fixtures/" + name + "/"
		snapB, _ := os.ReadFile(dir + "snapshot.json")
		defB, _ := os.ReadFile(dir + "definition.yaml")
		snap, err := DecodeJSON(snapB)
		if err != nil {
			t.Fatal(err)
		}
		def, err := DecodeYAML(defB)
		if err != nil {
			t.Fatal(err)
		}
		content, _ := DigestOf(snap)
		rev, _ := DigestOf(def)
		m := def.(map[string]any)
		stripped := map[string]any{}
		for k, v := range m {
			if k != "provenance" {
				stripped[k] = v
			}
		}
		ci, _ := DigestOf(stripped)
		if content != w[0] || ci != w[1] || rev != w[2] {
			t.Errorf("%s: got %s %s %s", name, content, ci, rev)
		}
	}
}
