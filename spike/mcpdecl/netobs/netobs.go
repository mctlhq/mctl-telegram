// Package netobs parses strace output of connect, sendto and sendmsg calls
// and classifies the observed destinations, for the process-level part of
// S1a-T10.
package netobs

import (
	"bufio"
	"fmt"
	"io"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

// Event is one observed network system call with an internet destination.
type Event struct {
	Syscall string
	Addr    netip.Addr
	Port    int
}

// Loopback reports whether the destination is a loopback address.
func (e Event) Loopback() bool { return e.Addr.IsLoopback() }

var (
	callRe  = regexp.MustCompile(`^(?:\d+\s+)?(connect|sendto|sendmsg)\(`)
	portRe  = regexp.MustCompile(`sin6?_port=htons\((\d+)\)`)
	addr4Re = regexp.MustCompile(`sin_addr=inet_addr\("([0-9.]+)"\)`)
	addr6Re = regexp.MustCompile(`inet_pton\(AF_INET6, "([0-9a-fA-F:.]+)"`)
)

// Parse reads a trace and returns every connect, sendto and sendmsg that
// names an AF_INET or AF_INET6 destination. AF_UNIX and lines without an
// address are ignored.
func Parse(r io.Reader) ([]Event, error) {
	var out []Event
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		m := callRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		pm := portRe.FindStringSubmatch(line)
		if pm == nil {
			continue
		}
		var addrText string
		if a := addr4Re.FindStringSubmatch(line); a != nil {
			addrText = a[1]
		} else if a := addr6Re.FindStringSubmatch(line); a != nil {
			addrText = a[1]
		} else {
			continue
		}
		addr, err := netip.ParseAddr(addrText)
		if err != nil {
			return nil, fmt.Errorf("netobs: unparsable address in trace")
		}
		port, err := strconv.Atoi(pm[1])
		if err != nil {
			return nil, fmt.Errorf("netobs: unparsable port in trace")
		}
		out = append(out, Event{Syscall: m[1], Addr: addr.Unmap(), Port: port})
	}
	return out, sc.Err()
}

// CheckControl asserts the positive control: the trace contains a
// non-loopback connect and a port-53 event, so the observation can see what
// the suite must not do.
func CheckControl(events []Event) error {
	var nonLoop, dns bool
	for _, e := range events {
		if !e.Loopback() {
			nonLoop = true
		}
		if e.Port == 53 {
			dns = true
		}
	}
	var missing []string
	if !nonLoop {
		missing = append(missing, "non-loopback connect")
	}
	if !dns {
		missing = append(missing, "port-53 send")
	}
	if len(missing) > 0 {
		return fmt.Errorf("positive control failed, trace lacks: %s", strings.Join(missing, ", "))
	}
	return nil
}

// CheckSuite asserts the suite trace holds no non-loopback destination and no
// port-53 event on any address, and that it did observe loopback traffic (so
// an empty trace cannot pass).
func CheckSuite(events []Event) error {
	loopback := 0
	for _, e := range events {
		if !e.Loopback() {
			return fmt.Errorf("suite made a non-loopback %s to %s", e.Syscall, e.Addr)
		}
		if e.Port == 53 {
			return fmt.Errorf("suite made a port-53 %s", e.Syscall)
		}
		loopback++
	}
	if loopback == 0 {
		return fmt.Errorf("suite trace holds no loopback connect: the observation saw nothing")
	}
	return nil
}
