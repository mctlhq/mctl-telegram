package auth

import "errors"

// ErrUnverifiable marks an authentication failure in which nothing was
// decided about the credential: state the decision depends on could not be
// read (the revocation denylist, the user row, signing keys). The request is
// still refused, but as a retryable 503 and never as a 401, which clients
// read as "this credential is bad" and stop using (the PA worker exits).
// A provider wraps it only around a failed read. A revoked, expired or badly
// signed token must never carry it.
var ErrUnverifiable = errors.New("credential could not be verified")

// RetryAfterUnverifiable is the Retry-After value, in seconds, of a response
// refused with ErrUnverifiable.
const RetryAfterUnverifiable = "5"

// ReasonUnverifiable is the mctl_auth_failures_total reason of a request
// refused with ErrUnverifiable.
const ReasonUnverifiable = "unverifiable"
