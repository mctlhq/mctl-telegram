// Package poolname holds the one rule for a pool token's name. It imports
// nothing of the service, so configuration can use it without depending on
// the token verifier and the database under it.
package poolname

import "regexp"

var re = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,62}$")

// Valid reports whether name is an acceptable pool name.
func Valid(name string) bool { return re.MatchString(name) }
