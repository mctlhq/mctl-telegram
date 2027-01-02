package oauth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/oauth/cimd"
	"golang.org/x/net/idna"
)

// CIMDResolver resolves an https URL client_id to its validated Client ID
// Metadata Document and verifies private_key_jwt client assertions against
// it. *cimd.Resolver satisfies it; tests inject a stub.
type CIMDResolver interface {
	Resolve(ctx context.Context, clientID string) (cimd.Document, error)
	VerifyAssertion(ctx context.Context, doc cimd.Document, assertion string, audiences []string) (cimd.Assertion, error)
}

// ClientAssertionTypeJWT is the only client_assertion_type accepted (RFC 7523
// section 2.2).
const ClientAssertionTypeJWT = "urn:ietf:params:oauth:client-assertion-type:jwt-bearer"

// maxClientIDBytes caps a client_id at /oauth/authorize and on every CIMD
// resolve.
const maxClientIDBytes = 256

// errCIMDRefused is the single answer a refused CIMD client gets. The reason
// (host not allowed, invalid document) goes to the WARN log only: it
// describes the client's own configuration and our allowlist, neither of
// which an anonymous caller needs.
var errCIMDRefused = errors.New("client metadata document could not be used for this client_id")

// errCIMDUnavailable is a document or key set that could not be fetched, or
// whose fetch was refused by the per-host rate limit. That observed nothing
// about the client, so it must never be answered as invalid_client, which
// tells a client its configuration is wrong: the token endpoint answers it
// as a retryable server error (mctl-api#694 reached the same rule).
var errCIMDUnavailable = errors.New("client metadata document is temporarily unavailable; retry later")

// Causes of a retryable CIMD refusal, the closed values of the reason
// label of mctl_oauth_cimd_unavailable_total. The two *_fetch causes are the client's
// own host failing to serve its document or key set: they are dependency
// failures, which docs/slo.md excludes from the OAuth availability SLI.
// rate_limited (our per-host fetch budget) and jti_store (our replay store)
// are this service's own components and stay inside the SLI.
const (
	cimdCauseDocumentFetch = "document_fetch"
	cimdCauseJWKSFetch     = "jwks_fetch"
	cimdCauseRateLimited   = "rate_limited"
	cimdCauseJTIStore      = "jti_store"
	cimdCauseOther         = "other"
)

// cimdUnavailableError is errCIMDUnavailable with the cause it is counted
// under. Its message is errCIMDUnavailable's, so the caller-facing answer
// does not change.
type cimdUnavailableError struct{ cause string }

func (e cimdUnavailableError) Error() string        { return errCIMDUnavailable.Error() }
func (e cimdUnavailableError) Is(target error) bool { return target == errCIMDUnavailable }

// What a failed CIMD step was reading, so a fetch failure is counted against
// the right dependency.
const (
	cimdStepDocument = "document"
	cimdStepJWKS     = "jwks"
	cimdStepOther    = ""
)

// errCIMDAuthFailed is a token request whose client authentication does not
// match what the client's document declares, including a replayed jti.
var errCIMDAuthFailed = errors.New("client authentication failed")

// errJTIStore is a replay store that could not be read or written. It is a
// server error, never a pass.
var errJTIStore = errors.New("could not record the client assertion; retry later")

// cimdEnabled reports whether URL client_ids are resolved as CIMD.
func (s *Server) cimdEnabled() bool { return s.cfg.CIMD != nil }

// cimdAdvertised reports whether discovery announces CIMD: only while it is
// resolved and CIMDAdvertise is on.
func (s *Server) cimdAdvertised() bool { return s.cimdEnabled() && s.cfg.CIMDAdvertise }

// resolveCIMDClient reports whether clientID is handled as a CIMD client and,
// if so, resolves it. isCIMD is false when CIMD is off or clientID is not
// URL-shaped: the caller then takes its unchanged DCR/pre-registered path. A
// CIMD client that cannot be used returns isCIMD=true and errCIMDRefused, and
// never falls through to that path. A fetch that failed or was rate-limited
// returns errCIMDUnavailable instead.
func (s *Server) resolveCIMDClient(ctx context.Context, clientID, where string) (doc cimd.Document, isCIMD bool, err error) {
	if !s.cimdEnabled() || !cimd.IsCIMDURL(clientID) {
		return cimd.Document{}, false, nil
	}
	if len(clientID) > maxClientIDBytes {
		// The same cap /oauth/authorize applies, enforced here so the token
		// grants cannot resolve a client_id no authorization could have used.
		s.logger().Warn("oauth: cimd client refused", "where", where, "err", "client_id exceeds 256 bytes")
		return cimd.Document{}, true, errCIMDRefused
	}
	doc, err = s.cfg.CIMD.Resolve(ctx, clientID)
	if err == nil && doc.AuthMethod != cimd.AuthMethodNone && doc.AuthMethod != cimd.AuthMethodPrivateKeyJWT {
		err = fmt.Errorf("%w: unsupported token_endpoint_auth_method %q", cimd.ErrInvalidDocument, doc.AuthMethod)
	}
	if err != nil {
		return cimd.Document{}, true, s.cimdFailure(where, clientID, cimdStepDocument, err)
	}
	if doc.StaleErr != nil {
		// Served from the last copy that validated because the refetch failed
		// transiently (stale-if-error, see cimd.Resolver.Resolve). Logged and
		// counted on every use so a client host outage stays visible while
		// it is masked.
		s.logger().Warn("oauth: cimd document served stale", "where", where, "client_id", clientID, "err", doc.StaleErr)
		if s.metrics != nil {
			s.metrics.CountOAuthCIMDStaleServed(where)
		}
	}
	return doc, true, nil
}

// cimdFailure logs err with its reason and maps it to the caller-facing
// error, which never carries the reason. step says what was being read, so a
// fetch failure carries the dependency it is counted against.
func (s *Server) cimdFailure(where, clientID, step string, err error) error {
	s.logger().Warn("oauth: cimd client refused", "where", where, "client_id", clientID, "err", err)
	switch {
	case errors.Is(err, cimd.ErrRateLimited):
		return cimdUnavailableError{cause: cimdCauseRateLimited}
	case errors.Is(err, cimd.ErrFetch):
		switch step {
		case cimdStepDocument:
			return cimdUnavailableError{cause: cimdCauseDocumentFetch}
		case cimdStepJWKS:
			return cimdUnavailableError{cause: cimdCauseJWKSFetch}
		}
		return cimdUnavailableError{cause: cimdCauseOther}
	case errors.Is(err, errJTIStore):
		return errJTIStore
	case errors.Is(err, cimd.ErrAssertion), errors.Is(err, errCIMDAuthFailed):
		return errCIMDAuthFailed
	}
	return errCIMDRefused
}

// authenticateCIMDClient resolves a CIMD client at the token endpoint and
// checks the client authentication its document declares: none must send no
// client assertion, private_key_jwt must send a valid one on every request,
// with a jti not seen before. isCIMD=false leaves a non-CIMD client on its
// unchanged public-client path.
func (s *Server) authenticateCIMDClient(r *http.Request, clientID, where string) (doc cimd.Document, isCIMD bool, err error) {
	doc, isCIMD, err = s.resolveCIMDClient(r.Context(), clientID, where)
	if !isCIMD || err != nil {
		return doc, isCIMD, err
	}
	assertionType := r.FormValue("client_assertion_type")
	assertion := r.FormValue("client_assertion")
	switch doc.AuthMethod {
	case cimd.AuthMethodNone:
		if assertionType != "" || assertion != "" {
			return doc, true, s.cimdFailure(where, clientID, cimdStepOther,
				fmt.Errorf("%w: client declares none and must not send a client assertion", errCIMDAuthFailed))
		}
		return doc, true, nil
	case cimd.AuthMethodPrivateKeyJWT:
		if assertionType != ClientAssertionTypeJWT || assertion == "" {
			return doc, true, s.cimdFailure(where, clientID, cimdStepOther,
				fmt.Errorf("%w: private_key_jwt client must send client_assertion_type %s and client_assertion", errCIMDAuthFailed, ClientAssertionTypeJWT))
		}
		a, err := s.cfg.CIMD.VerifyAssertion(r.Context(), doc, assertion, s.assertionAudiences())
		if err != nil {
			return doc, true, s.cimdFailure(where, clientID, cimdStepJWKS, err)
		}
		if err := s.consumeJTI(r.Context(), clientID, a); err != nil {
			return doc, true, s.cimdFailure(where, clientID, cimdStepOther, err)
		}
		return doc, true, nil
	}
	return doc, true, s.cimdFailure(where, clientID, cimdStepOther,
		fmt.Errorf("%w: unsupported token_endpoint_auth_method %q", errCIMDAuthFailed, doc.AuthMethod))
}

// assertionAudiences are the aud values a client assertion may carry: the
// issuer or the token endpoint URL, compared as exact strings.
func (s *Server) assertionAudiences() []string {
	return []string{s.cfg.Issuer, s.cfg.Issuer + "/oauth/token"}
}

// maxInMemoryJTIs caps the single-process jti map. Each entry needs a verified
// assertion from an allowlisted host and lives at most the assertion lifetime
// (5 minutes plus skew), so the cap is far above legitimate use.
const maxInMemoryJTIs = 10000

// consumeJTI records a's jti for its remaining lifetime and refuses one
// already recorded. With Postgres the record is shared by every replica;
// without it the in-memory map serves the single process.
func (s *Server) consumeJTI(ctx context.Context, clientID string, a cimd.Assertion) error {
	ttl := max(a.RememberFor, time.Second)
	now := s.clock()
	if s.useDB {
		fresh, err := s.store.RecordClientAssertionJTI(ctx, clientID, a.JTI, ttl)
		if err != nil {
			return fmt.Errorf("%w: %v", errJTIStore, err)
		}
		if !fresh {
			return fmt.Errorf("%w: client assertion jti was already used", errCIMDAuthFailed)
		}
		return nil
	}
	key := clientID + "\x00" + a.JTI
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, seen := s.jtis[key]
	if seen && now.Before(exp) {
		return fmt.Errorf("%w: client assertion jti was already used", errCIMDAuthFailed)
	}
	if !seen && len(s.jtis) >= maxInMemoryJTIs {
		// Bounded like the other in-memory OAuth maps. A full map refuses
		// with a retryable error rather than forgetting a live jti, which
		// would reopen replay; rewriting an expired record does not grow
		// it, so that is still allowed. The map is per process, not per
		// client, so a client that fills it delays every private_key_jwt
		// client until the next sweep. That needs a key on an allowlisted
		// host, and production records jtis in Postgres instead.
		return fmt.Errorf("%w: in-memory jti store is full", errJTIStore)
	}
	s.jtis[key] = now.Add(ttl)
	return nil
}

// sweepJTIs drops expired in-memory jti records.
func (s *Server) sweepJTIs(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, exp := range s.jtis {
		if !now.Before(exp) {
			delete(s.jtis, k)
		}
	}
}

// sharedTenantCallbackHost serves one OAuth callback for all Cloudflare
// accounts (MCP server portals). The MCP portal's client metadata document
// lists it, but anyone with a Cloudflare account can configure their own
// portal to send this server's users there under that client_id. Portal users
// sign in through the portal's own /servers-callback, which is per hostname.
const sharedTenantCallbackHost = "oauth-callbacks.cloudflareaccess.com"

// callbackHostProfile maps a host name the way a browser does before looking
// it up (UTS 46). Underscores and the like stay allowed, as browsers allow
// them.
var callbackHostProfile = idna.New(idna.MapForLookup(), idna.StrictDomainName(false))

// isSharedTenantCallback reports whether uri is on sharedTenantCallbackHost,
// however the host is spelled: it is compared in the ASCII form a browser
// would visit, which maps U+3002 to "." and fullwidth letters to ASCII ones.
// An unparsable uri, or a host with no such form, counts as shared: it must
// not be accepted on the strength of this check.
func isSharedTenantCallback(uri string) bool {
	u, err := url.Parse(uri)
	if err != nil {
		return true
	}
	host, err := callbackHostProfile.ToASCII(u.Hostname())
	if err != nil {
		return true
	}
	return strings.EqualFold(strings.TrimRight(host, "."), sharedTenantCallbackHost)
}

// validateCIMDRedirect checks redirectURI against a resolved document. The
// match is exact, except for an http redirect on 127.0.0.1, [::1] or
// localhost, where any port is accepted (RFC 8252 section 7.3).
func (s *Server) validateCIMDRedirect(doc cimd.Document, redirectURI string) error {
	// A document can name a callback every account of a hosting provider
	// shares, so the document vouching for it says nothing about who
	// receives the code.
	// The one exception is the configured catalogue client, whose grant can
	// call nothing (catalogue.go).
	if isSharedTenantCallback(redirectURI) {
		if s.catalogueRedirectAllowed(doc, redirectURI) {
			return nil
		}
		s.logger().Warn("oauth: cimd redirect_uri is a callback shared between tenants",
			"client_id", doc.ClientID, "shared_host", sharedTenantCallbackHost)
		return errCIMDRefused
	}
	if cimd.RedirectAllowed(doc.RedirectURIs, redirectURI) {
		return nil
	}
	// The detail goes to the log only: the caller gets the same refusal as
	// for any other unusable document.
	s.logger().Warn("oauth: cimd redirect_uri not in document",
		"client_id", doc.ClientID, "redirect_uri", redirectURI,
		"dropped_redirect_uris", doc.DroppedRedirectURIs)
	return errCIMDRefused
}

// writeCIMDTokenError answers a token request whose CIMD client could not be
// used: a retryable 503 server_error when nothing about the client could be
// observed or recorded, invalid_client otherwise. Every 503 is counted with
// its cause (see the cimdCause* constants).
func (s *Server) writeCIMDTokenError(w http.ResponseWriter, err error) {
	if errors.Is(err, errCIMDUnavailable) || errors.Is(err, errJTIStore) {
		s.countCIMDUnavailable(tokenRoute, err)
		w.Header().Set("Retry-After", "30")
		writeTokenError(w, "server_error", err.Error(), http.StatusServiceUnavailable)
		return
	}
	writeTokenError(w, "invalid_client", err.Error(), http.StatusBadRequest)
}

// Routes mctl_oauth_cimd_unavailable_total is labelled with.
const (
	tokenRoute     = "/oauth/token"
	authorizeRoute = "/oauth/authorize"
)

// The closed label values of the two CIMD counters, exported at zero by
// WithMetrics.
var (
	cimdCounterRoutes = []string{tokenRoute, authorizeRoute}
	cimdCauses        = []string{cimdCauseDocumentFetch, cimdCauseJWKSFetch, cimdCauseRateLimited, cimdCauseJTIStore, cimdCauseOther}
	cimdStages        = []string{"authorize", "display_name", "token_code", "token_refresh"}
)

// cimdUnavailableCause is the counter cause for a retryable CIMD refusal.
func cimdUnavailableCause(err error) string {
	var u cimdUnavailableError
	switch {
	case errors.As(err, &u):
		return u.cause
	case errors.Is(err, errJTIStore):
		return cimdCauseJTIStore
	}
	return cimdCauseOther
}

// countCIMDUnavailable increments mctl_oauth_cimd_unavailable_total for one
// retryable refusal on route.
func (s *Server) countCIMDUnavailable(route string, err error) {
	if s.metrics != nil {
		s.metrics.CountOAuthCIMDUnavailable(route, cimdUnavailableCause(err))
	}
}
