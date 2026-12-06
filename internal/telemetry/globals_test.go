package telemetry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// AC15: no code outside cmd/glovo-mcp installs a global provider or
// propagator or uses otelhttp, so every non-PA span site keeps the global
// no-op provider.
func TestNoGlobalTracingInstalled(t *testing.T) {
	root := filepath.Join("..", "..")
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		if strings.Contains(filepath.ToSlash(path), "cmd/glovo-mcp/") {
			return nil
		}
		b, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		for _, banned := range []string{"otel.SetTracerProvider(", "otel.SetTextMapPropagator(", "otelhttp"} {
			// The package comment names them; code may not call them.
			for _, line := range strings.Split(string(b), "\n") {
				if strings.Contains(line, banned) && !strings.HasPrefix(strings.TrimSpace(line), "//") {
					t.Errorf("%s uses %s", path, banned)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
