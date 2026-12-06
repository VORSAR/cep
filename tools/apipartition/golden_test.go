package main

// In both committed goldens, api/exports.golden and api/clock.golden, every method entry is named <Type>.<Method> by
// its signature's receiver type, and no other entry's name holds a dot.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// splitGoldenEntries splits a golden into its entries: an entry starts at a line that begins with neither a tab nor a
// closing brace or parenthesis (a multi-line signature's continuation lines do).
func splitGoldenEntries(text string) []string {
	var out []string
	for _, l := range strings.SplitAfter(text, "\n") {
		if l == "" {
			continue
		}
		if len(out) > 0 && (strings.HasPrefix(l, "\t") || strings.HasPrefix(l, "}") || strings.HasPrefix(l, ")")) {
			out[len(out)-1] += l
			continue
		}
		out = append(out, l)
	}
	return out
}

// methodEntryPattern is a method entry: `<pkg> <ident> func func (<recv> <*?Type[...]?>) <Method>(…`.
var methodEntryPattern = regexp.MustCompile(`^\S+ (\S+) func func \((?:\w+ )?\*?(\w+)(?:\[[^\]]*\])?\) (\w+)[\[(]`)

func TestGoldenMethodsAreNamedByTheirReceiver(t *testing.T) {
	t.Parallel()
	for _, golden := range []string{"api/exports.golden", "api/clock.golden"} {
		t.Run(filepath.Base(golden), func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("../..", golden))
			if err != nil {
				t.Fatal(err)
			}
			methods := 0
			for _, e := range splitGoldenEntries(string(data)) {
				ident := strings.Fields(e)[1]
				if m := methodEntryPattern.FindStringSubmatch(e); m != nil {
					methods++
					if want := m[2] + "." + m[3]; ident != want {
						t.Errorf("%s: a method entry named %q; want %q: %q", golden, ident, want, strings.TrimSpace(e))
					}
					continue
				}
				if strings.Contains(ident, ".") {
					t.Errorf("%s: %q is not a method but its name has a dot: %q", golden, ident, strings.TrimSpace(e))
				}
			}
			if methods == 0 {
				t.Fatalf("%s has no method entry: the rule checks nothing", golden)
			}
		})
	}
}
