package main

import "testing"

// registryPatch is a patch whose one hunk header carries git's enclosing-function line.
func registryPatch(enclosingFunction string) string {
	return "--- a/x.go\n+++ b/x.go\n@@ -111,7 +111,7 @@ " + enclosingFunction + "\n-\tx := 0\n+\tx := 1\n"
}

// TestNetsPatchTokenRuleReadsHunkContext: a patch edit's token text holds each hunk header's context, so a rename
// there alone is a rename, and a change there that is no pair is refused for that word.
func TestNetsPatchTokenRuleReadsHunkContext(t *testing.T) {
	t.Parallel()
	pairs := map[string][]string{"Registry": {"Catalog"}}
	for _, tc := range []struct{ name, after, wantReason string }{
		{name: "a pair", after: "func (r *Catalog) Build("},
		{name: "not a pair", after: "func (r *Registry) Make(", wantReason: "Build → Make is not a pair of the map"},
		{name: "unchanged", after: "func (r *Registry) Build(", wantReason: "renames nothing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reason, ok := applyTokenRule(netsPatchTokenText(registryPatch("func (r *Registry) Build(")),
				netsPatchTokenText(registryPatch(tc.after)), pairs)
			if reason != tc.wantReason || ok != (tc.wantReason == "") {
				t.Errorf("applyTokenRule = %q, %t; want %q, %t", reason, ok, tc.wantReason, tc.wantReason == "")
			}
		})
	}
}

// TestNetsPatchTokenRuleKeepsBlocksApart: in a patch edit's token text a block whose last line has no newline does
// not merge its last word with the next block's first; here the old block ends in b and the new block starts with a.
func TestNetsPatchTokenRuleKeepsBlocksApart(t *testing.T) {
	t.Parallel()
	const before, after = "@@ -1,2 +1,2 @@\n-z := 0\n+a := 0\n b", "@@ -1,2 +1,2 @@\n-z := 0\n+c := 0\n b"
	for _, tc := range []struct {
		name, wantReason string
		pairs            map[string][]string
	}{
		{name: "a pair of the words", pairs: map[string][]string{"a": {"c"}}},
		{name: "a pair of the merged words only", pairs: map[string][]string{"ba": {"bc"}},
			wantReason: "a → c is not a pair of the map"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reason, ok := applyTokenRule(netsPatchTokenText(before), netsPatchTokenText(after), tc.pairs)
			if reason != tc.wantReason || ok != (tc.wantReason == "") {
				t.Errorf("applyTokenRule = %q, %t; want %q, %t", reason, ok, tc.wantReason, tc.wantReason == "")
			}
		})
	}
}

// TestNetsPatchTokenTextJoinsWithNewlines: a patch edit's token text is the frame, then each hunk's context, old
// block and new block, joined with one newline; the second hunk has no context.
func TestNetsPatchTokenTextJoinsWithNewlines(t *testing.T) {
	t.Parallel()
	const patch = "--- a/x.go\n+++ b/x.go\n@@ -3,2 +3,2 @@ func drain\n-x\n+y\n k\n@@ -9 +9 @@\n-p\n+q\n"
	const want = "--- a/x.go\n+++ b/x.go\n" + "\n" + " func drain" + "\n" + "x\nk\n" + "\n" + "y\nk\n" + "\n" +
		"" + "\n" + "p\n" + "\n" + "q\n"
	if got := netsPatchTokenText(patch); got != want {
		t.Errorf("netsPatchTokenText = %q, want %q", got, want)
	}
}

// TestNetsPatchTokenTextLeavesOutHunkNumbers: rule N's hunk-count rule judges a header's numbers, the token rule
// does not.
func TestNetsPatchTokenTextLeavesOutHunkNumbers(t *testing.T) {
	t.Parallel()
	const want = "\n func drain\nx\n\ny\n"
	for _, header := range []string{"@@ -111,7 +112,7 @@ func drain\n", "@@ -8,1 +9,2 @@ func drain\n",
		"@@ -8 +8 @@ func drain\n"} {
		if got := netsPatchTokenText(header + "-x\n+y\n"); got != want {
			t.Errorf("netsPatchTokenText under %q = %q, want %q", header, got, want)
		}
	}
}

// TestRenamedNetHunkContextEditJudged: rule N judges a patch's hunk context end to end: the enclosing function's
// line alone is edited, as the map renames it or otherwise.
func TestRenamedNetHunkContextEditJudged(t *testing.T) {
	t.Parallel()
	const body = "-package plan\n+package plan9\n"
	before := netsText(drainRetired, patchNet(rewrapPatchHead+"@@ -1,1 +1,1 @@ func (s *admStream) drain(\n"+body, false))
	t.Run("a pair", func(t *testing.T) {
		t.Parallel()
		after := netsText(drainRetired, patchNet(rewrapPatchHead+"@@ -1,1 +1,1 @@ func (s *admitStream) drain(\n"+body, true))
		checkRuleN(t, before, after, admStreamMap(netsEdit("patch", "admStream", "admitStream")),
			drainSources(drainSourceAfter, nil), nil, nil)
	})
	t.Run("not a pair", func(t *testing.T) {
		t.Parallel()
		after := netsText(drainRetired, patchNet(rewrapPatchHead+"@@ -1,1 +1,1 @@ func (s *admStream) drop(\n"+body, true))
		checkRuleN(t, before, after, admStreamMap(netsEdit("patch", "drain", "drop")),
			drainSources(drainSourceAfter, nil), nil,
			[]string{`edits[0]: "drain" → "drop" is not a rename under this map (drain → drop is not a pair of the map)`})
	})
}
