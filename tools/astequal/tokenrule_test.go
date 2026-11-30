package main

import "testing"

// tokenCase is one before/after pair under a map, with the verdict written by hand from
// design note §2.8's token rule: ok, or the exact refusal reason.
type tokenCase struct {
	name, before, after string
	pairs               map[string][]string
	reason              string // "" means the pair is a rename (ok)
}

func runTokenCases(t *testing.T, cases []tokenCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			reason, ok := applyTokenRule(c.before, c.after, c.pairs)
			if wantOK := c.reason == ""; ok != wantOK || reason != c.reason {
				t.Fatalf("tokenRule(%q, %q) = (%q, %v), want (%q, %v)",
					c.before, c.after, reason, ok, c.reason, wantOK)
			}
		})
	}
}

func TestTokenRuleRenameIsOk(t *testing.T) {
	t.Parallel()
	runTokenCases(t, []tokenCase{
		{"one run renamed", "Old field", "New field", map[string][]string{"Old": {"New"}}, ""},
		{"two runs, the second renamed", "alpha beta", "alpha gamma", map[string][]string{"beta": {"gamma"}}, ""},
	})
}

// TestTokenRuleRenamesNothingRefused: an edit must rename at least one run (fix round F-TOK rule 1,
// break-it P-E4), so an edit whose runs are all equal is refused whatever its other text does.
func TestTokenRuleRenamesNothingRefused(t *testing.T) {
	t.Parallel()
	runTokenCases(t, []tokenCase{
		{"P-E4 space after a slash", "rows/lawdelta.py", "rows/ lawdelta.py", map[string][]string{"key": {"finding_key"}}, "renames nothing"},
		{"identical strings, no map", "same text: %d {x}", "same text: %d {x}", nil, "renames nothing"},
		{"identical strings under a map", "old name", "old name", map[string][]string{"old": {"new"}}, "renames nothing"},
		{"empty strings", "", "", nil, "renames nothing"},
		{"spacing amount only", "a  b", "a b", nil, "renames nothing"},
		{"punctuation only", "a, b", "a; b", nil, "renames nothing"},
	})
}

func TestTokenRuleRewrappedIsOk(t *testing.T) {
	t.Parallel()
	runTokenCases(t, []tokenCase{
		{"spacing changed beside a rename", "one two,\nthree", "one  two, four", map[string][]string{"three": {"four"}}, ""},
		{"rename and rewrap", "Old  field\tx", "New\nfield x", map[string][]string{"Old": {"New"}}, ""},
		{"carriage return as spacing", "a +\r\nb", "c + b", map[string][]string{"a": {"c"}}, ""},
	})
}

func TestTokenRuleRunsDifferInNumber(t *testing.T) {
	t.Parallel()
	runTokenCases(t, []tokenCase{
		{"a run added", "a b", "a b c", nil, "runs differ in number"},
		{"two runs joined", "a b", "ab", map[string][]string{"a": {"ab"}}, "runs differ in number"},
	})
}

func TestTokenRuleTextBetweenDiffers(t *testing.T) {
	t.Parallel()
	runTokenCases(t, []tokenCase{
		{"punctuation changed", "a, b", "c; b", map[string][]string{"a": {"c"}}, "text between runs differs"},
		{"leading text changed", "(x)", "[y]", map[string][]string{"x": {"y"}}, "text between runs differs"},
		{"text changed beside a rename", "Old.f", "New:f", map[string][]string{"Old": {"New"}}, "text between runs differs"},
	})
}

func TestTokenRuleNotAPair(t *testing.T) {
	t.Parallel()
	runTokenCases(t, []tokenCase{
		// G6-23's message-change shape: a reworded message is no rename.
		{"G6-23 message change", "not built yet", "not supported by this release", nil, "runs differ in number"},
		{"word swapped, empty map", "not built", "not supported", nil, "built → supported is not a pair of the map"},
		{"old run maps elsewhere", "not built", "not supported", map[string][]string{"built": {"made"}}, "built → supported is not a pair of the map"},
		{"pair in the other direction", "not built", "not supported", map[string][]string{"supported": {"built"}}, "built → supported is not a pair of the map"},
	})
}

func TestTokenRuleEscapeRunRefused(t *testing.T) {
	t.Parallel()
	fired := map[string][]string{"n": {"fired"}}
	runTokenCases(t, []tokenCase{
		// DA-3: the decoded text `\n` renamed to `\fired` turns an escape into another escape.
		{"backslash in both", `\n`, `\fired`, fired, `run after \`},
		// A space between the backslash and the run on one side only changes spacing presence,
		// which F-TOK rule 2 refuses before the runs are looked at.
		{"backslash only after", `\ n`, `\fired`, fired, "text between runs differs"},
		{"backslash only before", `\n`, `\ fired`, fired, "text between runs differs"},
		{"spaced backslash in both", `\ n`, `\  fired`, fired, ""},
	})
}

func TestTokenRuleFormatVerbRunRefused(t *testing.T) {
	t.Parallel()
	runTokenCases(t, []tokenCase{
		{"verb d", "%d", "%delay", map[string][]string{"d": {"delay"}}, "run inside a format directive %d"},
		// A format conversion is one character: before, `{x!zed}` is no field and `zed` is plain
		// text; after, `{x!s}` is a field and the renamed run is its conversion.
		{"directive only after", "{x!zed}", "{x!s}", map[string][]string{"zed": {"s"}}, "run inside a format directive {x!s}"},
	})
}

func TestTokenRuleArgIndexVerbRunRefused(t *testing.T) {
	t.Parallel()
	runTokenCases(t, []tokenCase{
		{"index then verb", "%[1]d", "%[1]delay", map[string][]string{"d": {"delay"}}, "run inside a format directive %[1]d"},
	})
}

func TestTokenRulePrecisionVerbRunRefused(t *testing.T) {
	t.Parallel()
	runTokenCases(t, []tokenCase{
		{"star precision", "%.*d", "%.*delay", map[string][]string{"d": {"delay"}}, "run inside a format directive %.*d"},
	})
}

func TestTokenRulePercentMappingTypeRunRefused(t *testing.T) {
	t.Parallel()
	runTokenCases(t, []tokenCase{
		{"conversion after key", "%(k)s", "%(k)step", map[string][]string{"s": {"step"}}, "run inside a format directive %(k)s"},
	})
}

func TestTokenRuleRunOutsideDirectiveIsOk(t *testing.T) {
	t.Parallel()
	runTokenCases(t, []tokenCase{
		{"run after a verb and a space", "%d items", "%d entries", map[string][]string{"items": {"entries"}}, ""},
	})
}

func TestTokenRulePercentMappingKeyIsOk(t *testing.T) {
	t.Parallel()
	runTokenCases(t, []tokenCase{
		{"key renamed", "%(old)s", "%(new)s", map[string][]string{"old": {"new"}}, ""},
		{"key renamed with flags", "%(old)-5.2f", "%(new)-5.2f", map[string][]string{"old": {"new"}}, ""},
	})
}

func TestTokenRuleFormatFieldNameIsOk(t *testing.T) {
	t.Parallel()
	pairs := map[string][]string{"old": {"new"}}
	runTokenCases(t, []tokenCase{
		{"field name", "{old}", "{new}", pairs, ""},
		{"attribute in field name", "{0.old}", "{0.new}", pairs, ""},
		{"conversion and spec", "{old!r:>5}", "{new!r:>5}", pairs, ""},
		{"index in field name", "{a[old]}", "{a[new]}", pairs, ""},
	})
}

func TestTokenRuleFormatSpecRunRefused(t *testing.T) {
	t.Parallel()
	delay := map[string][]string{"d": {"delay"}}
	runTokenCases(t, []tokenCase{
		{"spec", "{x:d}", "{x:delay}", delay, "run inside a format directive {x:d}"},
		{"nested spec", "{x:{w}d}", "{x:{w}delay}", delay, "run inside a format directive {x:{w}d}"},
		{"conversion", "{x!s}", "{x!step}", map[string][]string{"s": {"step"}}, "run inside a format directive {x!s}"},
	})
}

func TestTokenRuleDoublePercentAndBraces(t *testing.T) {
	t.Parallel()
	delay := map[string][]string{"d": {"delay"}}
	runTokenCases(t, []tokenCase{
		{"%% captures nothing", "%%d", "%%delay", delay, ""},
		{"{{ }} capture nothing", "{{d}}", "{{delay}}", delay, ""},
		{"escaped braces around a spec shape", "{{x:d}}", "{{x:delay}}", delay, ""},
		{"directive after %%", "%%%d", "%%%delay", delay, "run inside a format directive %d"},
		{"field inside escaped braces", "{{{x:d}}}", "{{{x:delay}}}", delay, "run inside a format directive {x:d}"},
	})
}

// TestTokenRuleDirectiveGrammars walks each grammar's optional parts: the run `d` renamed
// to `delay` is refused wherever a grammar makes it the directive's verb or conversion.
func TestTokenRuleDirectiveGrammars(t *testing.T) {
	t.Parallel()
	delay := map[string][]string{"d": {"delay"}}
	refused := func(name, directive string) tokenCase {
		return tokenCase{name, directive, directive + "elay", delay, "run inside a format directive " + directive}
	}
	runTokenCases(t, []tokenCase{
		refused("go flags", "%+-# 0d"),
		refused("go width", "%5d"),
		refused("go star width", "%*d"),
		refused("go indexed star width", "%[2]*d"),
		refused("go precision", "%.5d"),
		refused("go indexed star precision", "%.[2]*d"),
		refused("go index after precision", "%5.2[3]d"),
		refused("go bad index", "%[x]d"),
		refused("go unclosed index", "%[d"),
		// The length letter and the conversion fuse into one run; Go's directive (verb `l`)
		// starts at the same byte and is found first.
		{"python length", "%-5.3ld", "%-5.3ldelay", map[string][]string{"ld": {"ldelay"}}, "run inside a format directive %-5.3l"},
		refused("python star width", "% *d"),
		refused("python nested key", "%(a(b)c)d"),
		{"go verb is not a python conversion", "%v d", "%v delay", delay, ""},
		{"python key unclosed", "%(old", "%(new", map[string][]string{"old": {"new"}}, ""},
		{"go directive at the end", "x %", "y %", map[string][]string{"x": {"y"}}, ""},
		{"format field unclosed", "{old", "{new", map[string][]string{"old": {"new"}}, ""},
		{"format brace in field name", "{a{d", "{a{delay", delay, ""},
		{"format index unclosed", "{a[d", "{a[delay", delay, ""},
		{"format conversion unclosed", "{a!d", "{a!delay", delay, ""},
		{"format spec unclosed", "{a:d", "{a:delay", delay, ""},
		{"single closing brace", "}d", "}delay", delay, ""},
	})
}

// TestTokenRuleSpacingInsideDirectiveRefused: inside a format directive (as marked in either
// string) spacing is part of the directive, so it must be equal byte for byte (DA-9): a change
// in its amount or kind is refused there, though it would pass between runs outside one.
func TestTokenRuleSpacingInsideDirectiveRefused(t *testing.T) {
	t.Parallel()
	xy := map[string][]string{"x": {"y"}}
	runTokenCases(t, []tokenCase{
		{"go space flag doubled", "x % d", "y %  d", xy, "text inside a format directive differs % d"},
		{"go space flag for a tab", "x % d", "y %\td", xy, "text inside a format directive differs % d"},
		{"format spec fill doubled", "x {v: >5}", "y {v:  >5}", xy, "text inside a format directive differs {v: >5}"},
		// Before, `%(k) \td` is no Python directive (a tab is no flag or conversion); after, `%(key)  d`
		// is, so only the after string marks the gap, and its directive is the one named.
		{"directive only after", "%(k) \td", "%(key)  d", map[string][]string{"k": {"key"}}, "text inside a format directive differs %(key)  d"},
	})
}

// TestTokenRuleSpacingPresenceInsideDirectiveRefused: spacing added to or removed from a format
// directive changes its presence, which F-TOK rule 2 refuses before the directive is looked at.
func TestTokenRuleSpacingPresenceInsideDirectiveRefused(t *testing.T) {
	t.Parallel()
	xy := map[string][]string{"x": {"y"}}
	runTokenCases(t, []tokenCase{
		{"go space flag added", "x %d", "y % d", xy, "text between runs differs"},
		{"go space flag removed", "x % d", "y %d", xy, "text between runs differs"},
		{"go space flag among flags", "x %-5d", "y %- 5d", xy, "text between runs differs"},
		{"format spec fill", "x {v:>5}", "y {v: >5}", xy, "text between runs differs"},
		{"python key spacing", "%(old)s", "%( new )s", map[string][]string{"old": {"new"}}, "text between runs differs"},
		{"go tab verb removed", "%\td", "%delay", map[string][]string{"d": {"delay"}}, "text between runs differs"},
		{"field's conversion spacing removed", "x {v! s}", "y {v!s}", xy, "text between runs differs"},
	})
}

// TestTokenRuleSpacingPresenceRefused: outside format directives spacing may change in amount,
// never in presence (fix round F-TOK rule 2); a renamed run elsewhere keeps rule 1 satisfied.
func TestTokenRuleSpacingPresenceRefused(t *testing.T) {
	t.Parallel()
	oldNew := map[string][]string{"Old": {"New"}}
	runTokenCases(t, []tokenCase{
		{"space removed", "Old a/ b", "New a/b", oldNew, "text between runs differs"},
		{"space added", "Old a/b", "New a/ b", oldNew, "text between runs differs"},
		{"line break added", "Old a/b", "New a/\nb", oldNew, "text between runs differs"},
		{"leading space added", "Old", " New", oldNew, "text between runs differs"},
		{"trailing space removed", "Old ", "New", oldNew, "text between runs differs"},
		{"P-E4 with a rename", "rows/lawdelta key", "rows/ lawdelta finding_key", map[string][]string{"key": {"finding_key"}}, "text between runs differs"},
	})
}

// TestTokenRuleSpacingAmountIsOk: a maximal run of spaces, tabs and line breaks compares as one
// space outside format directives, so its amount and kind may change (fix round F-TOK rule 2).
func TestTokenRuleSpacingAmountIsOk(t *testing.T) {
	t.Parallel()
	oldNew := map[string][]string{"old": {"new"}}
	runTokenCases(t, []tokenCase{
		{"two spaces to one", "x  old y", "x new y", oldNew, ""},
		{"line break and tab to one space", "x\n\told y", "x new y", oldNew, ""},
		{"space to a carriage return and line break", "x old y", "x new\r\ny", oldNew, ""},
		{"leading and trailing amount", "  old\t\t", "\nnew ", oldNew, ""},
	})
}

func TestTokenRuleSpacingOutsideDirectiveIsOk(t *testing.T) {
	t.Parallel()
	runTokenCases(t, []tokenCase{
		{"before a verb", "a  %d", "b %d", map[string][]string{"a": {"b"}}, ""},
		{"after a verb", "%d  items", "%d\nentries", map[string][]string{"items": {"entries"}}, ""},
		{"after a field", "{x}  y", "{x} z", map[string][]string{"y": {"z"}}, ""},
	})
}

// TestTokenRulePairsHoldTwoTargetsForOneOldSpelling: two entries with one old spelling and different
// targets (fields of two types) are both pairs of the map (design note §2.8).
func TestTokenRulePairsHoldTwoTargetsForOneOldSpelling(t *testing.T) {
	t.Parallel()
	twoTargets := map[string][]string{"name": {"label", "title"}}
	runTokenCases(t, []tokenCase{
		{"first target", "row name", "row label", twoTargets, ""},
		{"second target", "row name", "row title", twoTargets, ""},
		{"neither target", "row name", "row caption", twoTargets, "name → caption is not a pair of the map"},
	})
}
