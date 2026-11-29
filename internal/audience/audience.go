// Package audience reduces the request headers of a sign-in to the bounded
// values the connect audience counters may store. See
// docs/design/connect-audience-counters.md.
package audience

import (
	"strconv"
	"strings"
)

// Dimensions of the counters. They are counted independently and never joined.
const (
	DimensionCountry  = "country"
	DimensionLanguage = "language"
)

// Values that are not a code.
const (
	// Unknown means the request did not say.
	Unknown = "unknown"
	// Other means the request said something outside the fixed lists.
	Other = "other"
)

// maxAcceptLanguage bounds how much of the header is read.
const maxAcceptLanguage = 256

// Country maps a CF-IPCountry header value to an ISO 3166-1 alpha-2 code,
// Other, or Unknown.
func Country(header string) string {
	v := strings.ToUpper(strings.TrimSpace(header))
	switch {
	case v == "" || v == "XX":
		return Unknown
	case countries[v]:
		return v
	default:
		return Other
	}
}

// Language maps an Accept-Language header to the ISO 639-1 primary subtag of
// its highest-weighted tag, Other, or Unknown. Ties go to the earlier tag.
func Language(header string) string {
	if len(header) > maxAcceptLanguage {
		// Drop the tag the cut went through, so a truncated tag is never read.
		header = header[:maxAcceptLanguage]
		header = header[:max(strings.LastIndexByte(header, ','), 0)]
	}
	best, bestQ := "", 0.0
	for _, part := range strings.Split(header, ",") {
		tag, params, _ := strings.Cut(part, ";")
		primary, _, _ := strings.Cut(strings.TrimSpace(tag), "-")
		if !isSubtag(primary) {
			continue
		}
		q, ok := weight(params)
		if !ok || q <= bestQ {
			continue
		}
		best, bestQ = strings.ToLower(primary), q
	}
	switch {
	case best == "":
		return Unknown
	case languages[best]:
		return best
	default:
		return Other
	}
}

func isSubtag(s string) bool {
	if len(s) == 0 || len(s) > 8 {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return true
}

// weight reads the q parameter; a tag without one weighs 1.
func weight(params string) (float64, bool) {
	params = strings.TrimSpace(params)
	if params == "" {
		return 1, true
	}
	name, value, found := strings.Cut(params, "=")
	if !found || !strings.EqualFold(strings.TrimSpace(name), "q") {
		return 0, false
	}
	q, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	// The negated range also refuses NaN.
	if err != nil || !(q >= 0 && q <= 1) {
		return 0, false
	}
	return q, true
}

func set(codes string) map[string]bool {
	m := map[string]bool{}
	for _, c := range strings.Fields(codes) {
		m[c] = true
	}
	return m
}
