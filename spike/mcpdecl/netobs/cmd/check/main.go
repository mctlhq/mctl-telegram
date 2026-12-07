// Command check asserts the S1a-T10 traces: check CONTROL.trace SUITE.trace.
package main

import (
	"fmt"
	"os"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/netobs"
)

func load(path string) ([]netobs.Event, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return netobs.Parse(f)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "check:", err)
	os.Exit(1)
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: check CONTROL.trace SUITE.trace")
		os.Exit(2)
	}
	control, err := load(os.Args[1])
	if err != nil {
		fail(err)
	}
	suite, err := load(os.Args[2])
	if err != nil {
		fail(err)
	}
	if err := netobs.CheckControl(control); err != nil {
		fail(err)
	}
	if err := netobs.CheckSuite(suite); err != nil {
		fail(err)
	}
	fmt.Printf("S1a-T10 process level: control observed (%d events), suite clean (%d loopback events)\n", len(control), len(suite))
}
