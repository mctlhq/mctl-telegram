package paserver

import (
	"errors"
	"net/http"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/pa/connection"
)

// paKEKConfig completes the parsed KEK configuration for the server: a
// transit KEK gets the Vault client, which the config package does not
// build. Any other mode is returned as it is.
func paKEKConfig(kc connection.KEKConfig) connection.KEKConfig {
	if kc.Mode == connection.KEKModeTransit {
		kc.Transit.HTTPClient = newVaultClient()
	}
	return kc
}

// vaultTimeout bounds one Vault call (login, encrypt or decrypt).
const vaultTimeout = 10 * time.Second

// newVaultClient is the HTTP client of the PA transit KEK. Vault is an
// in-cluster service, not a catalog server, so the T9 egress client (which
// refuses private addresses) does not fit it. It uses no proxy and follows
// no redirect: a redirect would carry the Vault token or a DEK elsewhere.
func newVaultClient() *http.Client {
	return &http.Client{
		Timeout: vaultTimeout,
		Transport: &http.Transport{
			Proxy:                 nil,
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: vaultTimeout,
			MaxIdleConns:          4,
			IdleConnTimeout:       90 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("vault redirect refused")
		},
	}
}
