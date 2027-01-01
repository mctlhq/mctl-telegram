package k8ssa

import (
	"context"
	"errors"
	"testing"

	"github.com/go-jose/go-jose/v4"

	"github.com/mctlhq/mctl-telegram/internal/auth"
)

type brokenStore struct{}

func (brokenStore) EnsureUserByTelegramID(context.Context, int64, string, string) (int64, error) {
	return 0, errors.New("store down")
}

func TestAuthenticate_FailedReadsAreUnverifiable(t *testing.T) {
	k := newKey(t, "k1")
	token := sign(t, k, defaults())

	noKeys, _, _ := newProvider(t, &fakeKeys{err: errors.New("apiserver down")})
	if _, err := noKeys.Authenticate(req(token)); !errors.Is(err, auth.ErrUnverifiable) {
		t.Errorf("keys unreadable: %v", err)
	}
	p, _, _ := newProvider(t, &fakeKeys{sets: []*jose.JSONWebKeySet{k.public()}})
	p.cfg.Store = brokenStore{}
	if _, err := p.Authenticate(req(token)); !errors.Is(err, auth.ErrUnverifiable) {
		t.Errorf("store unreadable: %v", err)
	}
}
