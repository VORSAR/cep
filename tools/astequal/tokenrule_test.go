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
		{"identical strings, no map", "same text: %d {x}", "same text: %d {x}", nil, ""},
		{"empty strings", "", "", nil, ""},
	})
}

func TestTokenRuleRewrappedIsOk(t *testing.T) {
	t.Parallel()
	runTokenCases(t, []tokenCase{
		{"only spacing changed", "one two,\nthree", "one  two, three", nil, ""},
		{"rename and rewrap", "Old  field\tx", "New\nfield x", map[string][]string{"Old": {"New"}}, ""},
		{"carriage return dropped", "a +\r\nb", "a+b", nil, ""},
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
		{"punctuation changed", "a, b", "a; b", nil, "text between runs differs"},
		{"leading text changed", "(x)", "[x]", nil, "text between runs differs"},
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
		{"backslash only after", `\ n`, `\fired`, fired, `run after \`},
		{"backslash only before", `\n`, `\ fired`, fired, `run after \`},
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
// string) spacing is part of the directive, so DA-9's spacing-blind comparison stops there.
func TestTokenRuleSpacingInsideDirectiveRefused(t *testing.T) {
	t.Parallel()
	runTokenCases(t, []tokenCase{
		{"go space flag added", "%d", "% d", nil, "text inside a format directive differs %d"},
		{"go space flag removed", "% d", "%d", nil, "text inside a format directive differs % d"},
		{"go space flag among flags", "%-5d", "%- 5d", nil, "text inside a format directive differs %-5d"},
		{"format spec fill", "{x:>5}", "{x: >5}", nil, "text inside a format directive differs {x:>5}"},
		{"python key spacing", "%(old)s", "%( new )s", map[string][]string{"old": {"new"}}, "text inside a format directive differs %(old)s"},
		// A tab is no fmt flag: before, the tab is the verb of `%\t`; removing it changes that directive.
		{"go tab verb removed", "%\td", "%delay", map[string][]string{"d": {"delay"}}, "text inside a format directive differs %\t"},
		// `{x! s}` is no field (the conversion is the space, then `s` is no ':' or '}'); `{x!s}` is,
		// so only the after string marks the gap, and its directive is the one named.
		{"directive only after", "{x! s}", "{x!s}", nil, "text inside a format directive differs {x!s}"},
	})
}

func TestTokenRuleSpacingOutsideDirectiveIsOk(t *testing.T) {
	t.Parallel()
	runTokenCases(t, []tokenCase{
		{"before a verb", "a  %d", "a %d", nil, ""},
		{"after a verb", "%d  items", "%d\nitems", nil, ""},
		{"after a field", "{x}  y", "{x} y", nil, ""},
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
