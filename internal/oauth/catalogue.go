package oauth

import (
	"slices"

	"github.com/mctlhq/mctl-telegram/internal/oauth/cimd"
)

// A catalogue-only grant lets an MCP portal's admin registration list the
// tool catalogue with a token that can call nothing (docs/cloudflare-portal-compat.md).
// Its only redirect_uri is Cloudflare's callback shared between all
// accounts, so anyone with a Cloudflare account could phish a sign-in to it:
// the grant is therefore worthless to whoever receives it.

// sharedTenantCallbackURL is the one redirect_uri the catalogue client may
// use on sharedTenantCallbackHost, compared byte for byte.
const sharedTenantCallbackURL = "https://" + sharedTenantCallbackHost + "/cdn-cgi/access/outbound-oauth-callback"

// catalogueScope is the single nominal scope of a catalogue grant. It grants
// nothing. It is deliberately not empty: a build without catalogue grants
// that refreshes such a family bounds its grant to nothing and, because the
// family once held a scope, refuses it with invalid_grant instead of minting
// an unprofiled token.
const catalogueScope = "catalogue"

// catalogueNotAdminDescription refuses a code exchange or a refresh of a
// catalogue grant whose identity is no longer in AdminTelegramIDs.
const catalogueNotAdminDescription = "this grant requires a platform admin"

// isCatalogueGrant reports whether a grant for clientID with this stored
// redirect_uri is catalogue-only. Every CIMD grant whose redirect is on the
// shared callback host is, whatever the configuration says now: turning
// OAUTH_CIMD_CATALOGUE_CLIENT_ID (or OAUTH_CIMD_ACCEPT) off must never widen
// an existing refresh-token family.
//
// "CIMD grant" means an https URL client_id: how the client was registered is
// configuration too, so a pre-registered client with such an id on that
// callback is catalogue-only as well.
func isCatalogueGrant(clientID, redirectURI string) bool {
	return cimd.IsCIMDURL(clientID) && isSharedTenantCallback(redirectURI)
}

// catalogueGrant is the groups and scopes of a catalogue grant.
func catalogueGrant() (groups, scopes []string) {
	return nil, []string{catalogueScope}
}

// catalogueRedirectAllowed reports whether the configured catalogue client
// may be authorized for redirectURI, a URI on the shared callback host.
func (s *Server) catalogueRedirectAllowed(doc cimd.Document, redirectURI string) bool {
	return s.cfg.CIMDCatalogueClientID != "" &&
		doc.ClientID == s.cfg.CIMDCatalogueClientID &&
		redirectURI == sharedTenantCallbackURL &&
		slices.Contains(doc.RedirectURIs, redirectURI)
}
