package connection_test

import (
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/pgtest"
)

// TestMain gives this package's Postgres-backed tests a schema of their own,
// so they never share tables or DDL locks with another package running at the
// same time (#1579).
func TestMain(m *testing.M) { pgtest.Main(m, "pa_connection") }
