package netobs

import (
	"strings"
	"testing"
)

const controlTrace = `123 connect(3, {sa_family=AF_INET, sin_port=htons(443), sin_addr=inet_addr("192.0.2.1")}, 16) = -1 ENETUNREACH (Network is unreachable)
123 connect(4, {sa_family=AF_INET, sin_port=htons(53), sin_addr=inet_addr("10.0.0.2")}, 16) = -1 ENETUNREACH (Network is unreachable)
123 connect(5, {sa_family=AF_UNIX, sun_path="/var/run/x"}, 110) = 0
`

const cleanTrace = `124 connect(3, {sa_family=AF_INET, sin_port=htons(41233), sin_addr=inet_addr("127.0.0.1")}, 16) = 0
124 connect(4, {sa_family=AF_INET6, sin6_port=htons(41233), sin6_flowinfo=htonl(0), inet_pton(AF_INET6, "::1", &sin6_addr), sin6_scope_id=0}, 28) = 0
124 sendto(5, "x", 1, 0, NULL, 0) = 1
`

func TestParseAndChecks(t *testing.T) {
	c, err := Parse(strings.NewReader(controlTrace))
	if err != nil || len(c) != 2 {
		t.Fatalf("control events %v %v", c, err)
	}
	if err := CheckControl(c); err != nil {
		t.Fatal(err)
	}
	s, err := Parse(strings.NewReader(cleanTrace))
	if err != nil || len(s) != 2 {
		t.Fatalf("suite events %v %v", s, err)
	}
	if err := CheckSuite(s); err != nil {
		t.Fatal(err)
	}
}

func TestChecksFailClosed(t *testing.T) {
	c, _ := Parse(strings.NewReader(controlTrace))
	if CheckSuite(c) == nil {
		t.Fatal("a suite with a non-loopback connect passed")
	}
	if CheckSuite(nil) == nil {
		t.Fatal("an empty suite trace passed")
	}
	s, _ := Parse(strings.NewReader(cleanTrace))
	if CheckControl(s) == nil {
		t.Fatal("a control without non-loopback or DNS passed")
	}
	dns, _ := Parse(strings.NewReader(`1 sendto(3, "q", 1, 0, {sa_family=AF_INET, sin_port=htons(53), sin_addr=inet_addr("127.0.0.53")}, 16) = 1`))
	if CheckSuite(dns) == nil {
		t.Fatal("a loopback port-53 send passed the suite check")
	}
}
