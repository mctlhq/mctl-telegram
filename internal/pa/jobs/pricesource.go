package jobs

import "regexp"

var priceSourcePattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)

// ValidPriceSource reports whether a price provenance label is acceptable.
// The worker checks it at startup and the server on every usage report.
func ValidPriceSource(s string) bool { return priceSourcePattern.MatchString(s) }
