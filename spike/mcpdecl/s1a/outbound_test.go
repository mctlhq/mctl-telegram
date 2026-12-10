package s1a

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/definition"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/resolver"
)

type refuser struct{ n atomic.Int64 }

func (r *refuser) RoundTrip(*http.Request) (*http.Response, error) {
	r.n.Add(1)
	return nil, net.ErrClosed
}

// TestS1aT10NoOutboundInProcess is the in-process layer of S1a-T10: the
// default transport and the default resolver are replaced by counting
// refusers while the runtime serves; both must stay at zero.
func TestS1aT10NoOutboundInProcess(t *testing.T) {
	transport := &refuser{}
	var dials atomic.Int64
	oldTransport, oldResolver := http.DefaultTransport, net.DefaultResolver
	http.DefaultTransport = transport
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		dials.Add(1)
		return nil, net.ErrClosed
	}}
	t.Cleanup(func() { http.DefaultTransport, net.DefaultResolver = oldTransport, oldResolver })

	for _, sdk := range sdks {
		counter := newCounting(resolver.NewStatic())
		opts := optsFor(sdk)
		opts.ResolverFactory = func(*definition.Revision) resolver.Resolver { return counter }
		s := start(t, normativeRoutes(), opts)
		for _, p := range []string{pathA, pathB} {
			listTools(t, s, p)
			call(t, s, p, "catalog_get_project", `{"name":"alpha"}`)
		}
	}
	if transport.n.Load() != 0 || dials.Load() != 0 {
		t.Fatalf("outbound activity: %d HTTP requests, %d DNS dials", transport.n.Load(), dials.Load())
	}
}

// TestNetobsPositiveControl is run only by scripts/netobs.sh. It reaches for
// a non-loopback address and for DNS so that the process-level observation is
// proven able to see them.
func TestNetobsPositiveControl(t *testing.T) {
	if os.Getenv("MCPDECL_POSITIVE_CONTROL") != "1" {
		t.Skip("positive control runs only under scripts/netobs.sh")
	}
	d := net.Dialer{Timeout: 500 * time.Millisecond}
	if c, err := d.Dial("tcp", "192.0.2.1:443"); err == nil {
		c.Close()
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, _ = (&net.Resolver{PreferGo: true}).LookupHost(ctx, "control.example.invalid")
}

var directRequire = regexp.MustCompile(`^\s*([^\s]+)\s+(v[^\s]+)\s*$`)

// TestS1aT10BuildLevel checks, at build level, that no model client is linked
// and that go.mod's direct requirements equal the allowlist.
func TestS1aT10BuildLevel(t *testing.T) {
	if os.Getenv("MCPDECL_SKIP_BUILDLEVEL") == "1" {
		t.Skip("skipped under the process-level observation: go list is not part of the suite's behaviour")
	}
	cmd := exec.Command("go", "list", "-deps", "-test", "./...")
	cmd.Dir = ".."
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v: %s", err, stderr.String())
	}
	deny := []string{
		"github.com/anthropics/", "github.com/openai/", "github.com/sashabaranov/go-openai",
		"google.golang.org/genai", "github.com/google/generative-ai-go", "github.com/tmc/langchaingo",
		"github.com/ollama/",
	}
	for _, pkg := range strings.Fields(string(out)) {
		for _, d := range deny {
			if strings.HasPrefix(pkg, d) {
				t.Errorf("model client in the build: %s", pkg)
			}
		}
	}

	mod, err := os.ReadFile("../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"github.com/mark3labs/mcp-go":            "v1.7.0",
		"github.com/modelcontextprotocol/go-sdk": "v1.9.0",
		"gopkg.in/yaml.v3":                       "v3.0.1",
		"go.opentelemetry.io/otel":               "v1.47.0",
		"go.opentelemetry.io/otel/metric":        "v1.47.0", // API of the meter that the sdk/metric entry implies
		"go.opentelemetry.io/otel/sdk":           "v1.47.0",
		"go.opentelemetry.io/otel/sdk/metric":    "v1.47.0",
		"go.opentelemetry.io/otel/trace":         "v1.47.0",
	}
	got := map[string]string{}
	inRequire := false
	for _, line := range strings.Split(string(mod), "\n") {
		switch {
		case strings.HasPrefix(line, "require ("):
			inRequire = true
		case line == ")":
			inRequire = false
		case inRequire && !strings.Contains(line, "// indirect"):
			if m := directRequire.FindStringSubmatch(line); m != nil {
				got[m[1]] = m[2]
			}
		case strings.HasPrefix(line, "require ") && !strings.Contains(line, "("):
			f := strings.Fields(line)
			if len(f) >= 3 && !strings.Contains(line, "// indirect") {
				got[f[1]] = f[2]
			}
		}
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("go.mod requires %s %q, want %q", k, got[k], v)
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("go.mod has a direct requirement outside the allowlist: %s", k)
		}
	}
}
