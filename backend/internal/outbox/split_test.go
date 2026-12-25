package outbox

import (
	"slices"
	"strings"
	"testing"
)

func TestSplit(t *testing.T) {
	a, b := strings.Repeat("a", 3000), strings.Repeat("b", 3000)
	for name, c := range map[string]struct {
		text string
		want []string
	}{
		"short":                       {"oi\ntudo bem?", []string{"oi\ntudo bem?"}},
		"empty":                       {"", []string{""}},
		"at the limit":                {strings.Repeat("ã", 4096), []string{strings.Repeat("ã", 4096)}},
		"between lines":               {a + "\n" + b, []string{a, b}},
		"a line too long":             {a + b, []string{a + b[:1096], b[1096:]}},
		"Telegram counts emoji twice": {strings.Repeat("🎮", 2049), []string{strings.Repeat("🎮", 2048), "🎮"}},
		"blank lines at the end":      {strings.Repeat("a", 4096) + "\n\n", []string{strings.Repeat("a", 4096)}},
		"a blank line at the cut":     {a + "\n\n" + b, []string{a, b}},
	} {
		if got := split(c.text); !slices.Equal(got, c.want) {
			t.Errorf("%s: split into %d parts %.80q, want %d", name, len(got), got, len(c.want))
		}
	}
}
