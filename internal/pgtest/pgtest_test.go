package pgtest

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestSchemaNameIsAShortPlainIdentifier(t *testing.T) {
	ident := regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)
	now := time.Unix(1_900_000_000, 123456789)
	for _, label := range []string{"db", "cmd/server", "PA-Connection", strings.Repeat("x", 200)} {
		got := SchemaName(label, 4194304, now)
		if !ident.MatchString(got) || len(got) > 63 {
			t.Errorf("SchemaName(%q) = %q (%d bytes), want an unquoted identifier of at most 63 bytes", label, got, len(got))
		}
	}
	if a, b := SchemaName("db", 1, now), SchemaName("db", 2, now); a == b {
		t.Errorf("two processes got the same schema %q", a)
	}
}
