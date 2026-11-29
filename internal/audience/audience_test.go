package audience

import (
	"strings"
	"testing"
)

func TestCountry(t *testing.T) {
	for in, want := range map[string]string{
		"ME": "ME", "me": "ME", " DE ": "DE",
		"": Unknown, "XX": Unknown,
		"T1": Other, "ZZ": Other, "DEU": Other, "<script>": Other, strings.Repeat("A", 10000): Other,
	} {
		if got := Country(in); got != want {
			t.Errorf("Country(%.20q) = %q, want %q", in, got, want)
		}
	}
}

func TestLanguage(t *testing.T) {
	for in, want := range map[string]string{
		"ru":                       "ru",
		"en-US,en;q=0.9":           "en",
		"en;q=0.5, RU-ru;q=0.9":    "ru",
		"fr, de":                   "fr",
		"de;q=0, es;q=0.1":         "es",
		"haw":                      Other,
		"qq-QQ":                    Other,
		"":                         Unknown,
		"*":                        Unknown,
		"de;q=0":                   Unknown,
		"de;q=2":                   Unknown,
		"de;q=NaN":                 Unknown,
		"de;level=1":               Unknown,
		"12, ;;;, <script>":        Unknown,
		strings.Repeat("x", 10000): Unknown,
		// A tag the length limit cuts through is dropped, not read short.
		"de;q=0.1," + strings.Repeat(" ", 245) + "ru-RU": "de",
		// A tag beyond the limit is not read.
		"de;q=0.1," + strings.Repeat(" ", 300) + ",ru": "de",
	} {
		if got := Language(in); got != want {
			t.Errorf("Language(%.40q) = %q, want %q", in, got, want)
		}
	}
}
