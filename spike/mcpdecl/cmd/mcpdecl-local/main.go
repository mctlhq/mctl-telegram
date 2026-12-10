// Command mcpdecl-local serves the two fixture catalogs on 127.0.0.1 only.
// It is a local spike runner: no deployment, no network target.
package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/runner"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/telemetry"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "mcpdecl-local:", err)
		os.Exit(1)
	}
}

func run() error {
	sdk := flag.String("sdk", runner.SDKMCPGo, "mcp-go or go-sdk")
	port := flag.Int("port", 8099, "loopback port")
	dirA := flag.String("catalog-a", "fixtures/catalog-a", "catalog A directory")
	dirB := flag.String("catalog-b", "fixtures/catalog-b", "catalog B directory")
	revA := flag.String("revision-a", "", "expected revision digest of catalog A (reviewed route table)")
	revB := flag.String("revision-b", "", "expected revision digest of catalog B (reviewed route table)")
	flag.Parse()

	tel, err := telemetry.New(telemetry.Config{LogWriter: os.Stderr})
	if err != nil {
		return err
	}
	h, err := runner.New([]runner.Route{
		{Path: "/catalog-a/mcp", Dir: *dirA, ExpectedRevision: *revA},
		{Path: "/catalog-b/mcp", Dir: *dirB, ExpectedRevision: *revB},
	}, runner.Options{SDK: *sdk, Telemetry: tel})
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, ErrorLog: tel.HTTPErrorLog()}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}
