package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestMainStartsPALockSweepUnconditionally: main starts the principal lock
// sweep (#1318) exactly once, at the top level of main rather than behind
// PA_ENABLED: paserver.StartState does not call it, and no `if` that reads
// PAEnabled encloses the call. A lock row an account deletion kept as its
// fence must go even after the PA is turned off.
func TestMainStartsPALockSweepUnconditionally(t *testing.T) {
	re := regexp.MustCompile(`StartLockSweep\(`)
	sites := 0
	var mainSrc []byte
	dirs := []string{".", filepath.Join("..", "..", "internal", "paserver")}
	for _, d := range dirs {
		files, err := filepath.Glob(filepath.Join(d, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			n := len(re.FindAllIndex(src, -1))
			if filepath.Base(f) == "pa_locks.go" {
				n-- // the definition
			}
			if n > 0 && f != "main.go" {
				t.Fatalf("StartLockSweep called from %s, want only main.go", f)
			}
			sites += n
			if f == "main.go" {
				mainSrc = src
			}
		}
	}
	if sites != 1 {
		t.Fatalf("StartLockSweep call sites = %d, want exactly one, in main.go", sites)
	}
	call := regexp.MustCompile(`(?m)^(\t*)paserver\.StartLockSweep\(ctx, store\)\s*$`)
	m := call.FindSubmatchIndex(mainSrc)
	if m == nil {
		t.Fatal("main.go does not call paserver.StartLockSweep(ctx, store) as a statement of its own")
	}
	// The call must sit at main's top-level indentation (one tab), not
	// inside a block such as `if cfg.PAEnabled {`.
	if indent := mainSrc[m[2]:m[3]]; string(indent) != "\t" {
		t.Fatalf("StartLockSweep is indented %d tabs in main.go, want 1 (main's top level, behind no condition)", len(indent))
	}
	body := regexp.MustCompile(`(?s)\nfunc main\(\) \{\n(.*?)\n\}\n`).FindSubmatchIndex(mainSrc)
	if body == nil || m[0] < body[2] || m[1] > body[3] {
		t.Fatal("StartLockSweep is not called from func main")
	}
}

// main.go builds the connection manager unconditionally (not behind
// PA_ENABLED: the server runs PA_ENABLED=false once the PA moves to
// cmd/pa-server) and wires the revokers once, after it and before the server
// serves: a revoker set later would let a deletion through without it.
func TestMainWiresPARevokersBeforeServing(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	call := "\tpaserver.WirePARevokers(paConns, accountHandlers, mcpSrv)\n"
	if strings.Count(s, "WirePARevokers(") != 1 || !strings.Contains(s, call) {
		t.Fatalf("main.go must call %q exactly once", strings.TrimSpace(call))
	}
	at, build, serve := strings.Index(s, call), strings.Index(s, "\tpaConns, err := paserver.BuildConnections(cfg, store)\n"), strings.Index(s, "srv.ListenAndServe()")
	if build < 0 || serve < 0 || !(build < at && at < serve) {
		t.Fatalf("WirePARevokers at %d, want between BuildConnections (%d, top level of main) and ListenAndServe (%d)", at, build, serve)
	}
	if strings.Count(s, "paserver.BuildConnections(") != 1 {
		t.Fatal("main.go must call BuildConnections exactly once")
	}
}

// cmd/pa-server builds the connection manager through BuildPA (which calls
// BuildConnections) and never wires the account-deletion revokers: it has no
// account or MCP handlers.
func TestPAServerBuildsPAWithConnections(t *testing.T) {
	src, err := os.ReadFile("../pa-server/main.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	if !strings.Contains(s, "paserver.BuildPA(") || strings.Contains(s, "WirePARevokers(") {
		t.Fatal("pa-server must call BuildPA and must not wire the revokers")
	}
}
