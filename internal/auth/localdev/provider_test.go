package localdev

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/db"
)

func TestAuthenticate_BrokenStoreIsUnverifiable(t *testing.T) {
	conn, err := db.Open(context.Background(), "file:localdev-broken?mode=memory&cache=shared", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = New(&db.Store{DB: conn}, "dana").Authenticate(httptest.NewRequest(http.MethodGet, "/", nil))
	if !errors.Is(err, auth.ErrUnverifiable) {
		t.Fatalf("err = %v", err)
	}
}
