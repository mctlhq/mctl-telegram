package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/auth"
)

type refusingProvider struct{ err error }

func (p refusingProvider) Authenticate(*http.Request) (*auth.Identity, error) { return nil, p.err }

// A provider that could not verify outranks another's refusal, in any order.
func TestChainProvider_UnverifiableOutranksRefusal(t *testing.T) {
	bad := refusingProvider{errors.New("wrong audience")}
	unread := refusingProvider{auth.ErrUnverifiable}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	for name, chain := range map[string]chainProvider{"later": {bad, unread}, "first": {unread, bad}} {
		if _, err := chain.Authenticate(r); !errors.Is(err, auth.ErrUnverifiable) {
			t.Errorf("%s: %v", name, err)
		}
	}
	anonymous := refusingProvider{}
	if id, err := (chainProvider{unread, anonymous}).Authenticate(r); id != nil || !errors.Is(err, auth.ErrUnverifiable) {
		t.Errorf("anonymous after unverifiable: %+v, %v", id, err)
	}
}
