package pa

import (
	"slices"
	"strings"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/pa/convo"
)

// TestTrimContext: earlier turns' tool results go first, then the oldest of
// the rest; the newest user fragment and the order are kept (#1585).
func TestTrimContext(t *testing.T) {
	// Each fragment is a one-letter name repeated: 100 tokens.
	frag := func(name string, kind convo.Kind, prov convo.Provenance) wireFragment {
		return wireFragment{Kind: string(kind), Provenance: string(prov), Text: strings.Repeat(name, 400)}
	}
	user := func(n string) wireFragment { return frag(n, convo.KindText, convo.ProvenanceUser) }
	tool := func(n string) wireFragment { return frag(n, convo.KindTool, convo.ProvenanceExternal) }
	said := func(n string) wireFragment { return frag(n, convo.KindAssistant, convo.ProvenanceExternal) }
	history := []wireFragment{user("a"), tool("b"), said("c"), user("d"), tool("e"), said("f"), user("g"), tool("h")}
	for _, tc := range []struct {
		max  int
		want string
	}{
		{800, "abcdefgh"},
		{700, "acdefgh"},
		{600, "acdfgh"},
		{400, "dfgh"},
		{200, "gh"},
		{100, "g"},
		{0, "g"},
	} {
		var got []string
		for _, f := range trimContext(slices.Clone(history), tc.max) {
			got = append(got, f.Text[:1])
		}
		if s := strings.Join(got, ""); s != tc.want {
			t.Errorf("max %d: kept %q, want %q", tc.max, s, tc.want)
		}
	}
}
