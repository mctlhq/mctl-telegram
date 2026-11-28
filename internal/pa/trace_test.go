package pa

import "testing"

func TestRunContext_Roundtrip(t *testing.T) {
	a, b := newTraceParent(), newTraceParent()
	if a == b {
		t.Fatal("two jobs share a trace context")
	}
	rc, ok := parseTraceParent(a)
	if !ok || len(rc.TraceID) != 32 || len(rc.SpanID) != 16 {
		t.Fatalf("parse %q = %+v, %v", a, rc, ok)
	}
	if traceIDOf(a) != rc.TraceID {
		t.Fatal("traceIDOf mismatch")
	}
}

func TestParseRunContext_Rejects(t *testing.T) {
	for _, s := range []string{
		"",
		"garbage",
		"00-00000000000000000000000000000000-0102030405060708-01",
		"00-0102030405060708090a0b0c0d0e0f10-0000000000000000-01",
		"00-0102030405060708090A0B0C0D0E0F10-0102030405060708-01",
		"01-0102030405060708090a0b0c0d0e0f10-0102030405060708-01",
		"00-0102030405060708090a0b0c0d0e0f10-0102030405060708-0g",
	} {
		if _, ok := parseTraceParent(s); ok {
			t.Errorf("parseTraceParent(%q) accepted", s)
		}
		if traceIDOf(s) != "" {
			t.Errorf("traceIDOf(%q) not empty", s)
		}
	}
}

// TestRunLoop_ClaimCarriesTraceParent: a claim carries the job's stored,
// server-generated traceparent.
func TestRunLoop_ClaimCarriesTraceParent(t *testing.T) {
	h := newRunLoopHarness(t)
	h.consent(aliceID)
	h.text(aliceID, "hello")
	c := h.mustClaim()
	if _, ok := parseTraceParent(c.TraceParent); !ok {
		t.Fatalf("claim trace_parent %q is not a valid traceparent", c.TraceParent)
	}
	var stored string
	if err := h.convoHarness.store.DB.QueryRow(`SELECT trace_context FROM pa_jobs WHERE id = $1`, c.JobID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != c.TraceParent {
		t.Fatalf("stored %q != claimed %q", stored, c.TraceParent)
	}
}
