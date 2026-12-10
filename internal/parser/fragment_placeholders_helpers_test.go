package parser

// The rule-fragment check's placeholders: the closed tables of angle and bare placeholders, and bindPlaceholders,
// which gives each its stand-in so the fragment parses.

import (
	"fmt"
	"regexp"
	"strings"
)

// anglePattern is a placeholder written in angle brackets.
const anglePattern = `<[A-Za-z][A-Za-z0-9_ '-]*>`

// angleNames is the closed table of angle placeholders and their stand-ins.
var angleNames = map[string]string{
	"<duration>": "5 min", "<Name>": "Nm", "<name>": "nm", "<Stream>": "Src", "<ThatStream>": "Src2",
	"<Table>": "Tbl", "<type>": "string", "<literal>": "1", "<expr>": "x == 1", "<pred>": "x == 1",
	"<cond>": "x == 1", "<attr>": "a", "<cols>": "a", "<key>": "k", "<count>": "10", "<n>": "10",
	"<unit>": "min", "<op>": "==", "<step>": "a = A", "<dir>": "asc", "<tz>": "'UTC'", "<cron>": "'0 9 * * *'",
	"<time-clause>": "time arrival", "<timestamp>": "ts", "<int>": "n",
}

// bareForms is the closed table of the bare placeholders, in the order they bind, after the angle names. A bare
// word binds only as a whole token: no name character on either side.
var bareForms = []struct {
	re   *regexp.Regexp
	with string
	lead bool // only at the head of the span
}{
	{regexp.MustCompile(`^\s*,\s*`), "", true},      // a clause shown with its leading comma (E-PART-002's pinned fix)
	{regexp.MustCompile(`\$\{…\}`), "$${p}", false}, // $$: a literal $ in a replacement
	{regexp.MustCompile(`\[\s*…\s*\]`), "[x == 1]", false},
	{regexp.MustCompile(`^\s*…(\s*(->|and\b))`), "every a0 = A0$1", true},
	{regexp.MustCompile(`,\s*…`), "", false},
	{regexp.MustCompile(`\s…\s+(ttl\b)`), " $1", false}, // a list continued with a bare … before ttl (E-PART-001's pinned fix)
	{regexp.MustCompile(`=\s*…`), "= A1", false},
	{regexp.MustCompile(`…`), " A1 ", false},
	{regexp.MustCompile(`(^|[^A-Za-z0-9_])D([^A-Za-z0-9_]|$)`), "${1}5 min$2", false},
	{regexp.MustCompile(`(^|[^A-Za-z0-9_])pred([^A-Za-z0-9_]|$)`), "${1}x == 1$2", false},
	{regexp.MustCompile(`(^|[^A-Za-z0-9_])filter([^A-Za-z0-9_]|$)`), "${1}x == 1$2", false},
	{regexp.MustCompile(`(^|[^A-Za-z0-9_])Stream([^A-Za-z0-9_]|$)`), "${1}Src$2", false},
}

var (
	// bindSegments finds what binds apart from the code around it: a string (bound by its content), a ${…}
	// reference, an angle name (with a glued … after it).
	bindSegments = regexp.MustCompile(`'''[\s\S]*?'''|"""[\s\S]*?"""|'(?:[^'\\\n]|\\.)*'|"(?:[^"\\\n]|\\.)*"|\$\{[^}]*\}|` +
		anglePattern + `…?`)
	spaceRuns = regexp.MustCompile(`[ \t]{2,}`)
)

// bindPlaceholders replaces each placeholder in src (D, pred, filter, …, ${…}, Stream, […], and every <angle> name
// in the closed table) with its stand-in; an unknown <angle> name is an error naming it. Angle names bind first,
// then the bare forms, each as a whole token; a string literal whose whole content is <…> binds without a table
// check; nothing else inside a string or a ${name} is touched.
func bindPlaceholders(src string) (string, error) {
	type seg struct {
		text string
		code bool
	}
	var segs []seg
	last := 0
	for _, m := range bindSegments.FindAllStringIndex(src, -1) {
		segs = append(segs, seg{src[last:m[0]], true})
		tok := src[m[0]:m[1]]
		switch {
		case tok[0] == '<':
			name := strings.TrimSuffix(tok, "…") // a glued <step>… binds as one
			with, ok := angleNames[name]
			if !ok {
				return "", fmt.Errorf("unknown placeholder %s", name)
			}
			segs = append(segs, seg{" " + with + " ", false})
		case tok == "${…}":
			segs = append(segs, seg{tok, true})
		case tok[0] == '$':
			segs = append(segs, seg{tok, false})
		default:
			segs = append(segs, seg{stringStandIn(tok), false})
		}
		last = m[1]
	}
	segs = append(segs, seg{src[last:], true})
	var b strings.Builder
	for i, s := range segs {
		t := s.text
		if s.code {
			for _, f := range bareForms {
				switch {
				case f.lead && i != 0:
				case f.lead: // once: a second leading comma is a mistake, not notation
					t = f.re.ReplaceAllString(t, f.with)
				default:
					for next := f.re.ReplaceAllString(t, f.with); next != t; next = f.re.ReplaceAllString(t, f.with) {
						t = next
					}
				}
			}
		}
		b.WriteString(t)
	}
	return strings.TrimSpace(spaceRuns.ReplaceAllString(b.String(), " ")), nil
}

// stringStandIn binds a string literal whose whole content is <…>: <ISO-8601> to a timestamp, any other to 'x'.
func stringStandIn(lit string) string {
	q := lit[:1]
	if strings.HasPrefix(lit, "'''") || strings.HasPrefix(lit, `"""`) {
		q = lit[:3]
	}
	body := lit[len(q) : len(lit)-len(q)]
	if !strings.HasPrefix(body, "<") || !strings.HasSuffix(body, ">") || strings.Count(body, ">") != 1 {
		return lit
	}
	if body == "<ISO-8601>" {
		return "'2026-01-01T00:00:00Z'"
	}
	return "'x'"
}
