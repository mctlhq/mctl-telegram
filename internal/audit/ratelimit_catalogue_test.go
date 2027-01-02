package audit

import (
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/toolprofile"
)

// Draining a catalogue token's bucket leaves the admin it names untouched.
func TestRateLimiter_CatalogueTokenHasItsOwnBucket(t *testing.T) {
	r := NewRateLimiter(1)
	admin := &auth.Identity{UserID: 7, Subject: "tg:500100101"}
	catalogue := &auth.Identity{UserID: 7, Subject: "tg:500100101", Profile: toolprofile.CatalogueOnly}
	if !r.allow(identityKey(catalogue)) || r.allow(identityKey(catalogue)) {
		t.Fatal("want the catalogue bucket drained after one request")
	}
	if !r.allow(identityKey(admin)) {
		t.Fatal("the catalogue token drained the admin's bucket")
	}
}
