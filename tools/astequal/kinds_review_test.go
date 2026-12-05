package main

import (
	"bytes"
	"slices"
	"testing"
)

func TestMergeAddingANolintDiffers(t *testing.T) {
	t.Parallel()
	o := kindOutcome(t, mergeMap, mergeBefore("s + Prod()"),
		mergeAfter("\n//nolint:errcheck // checked by hand", "strV"))
	wantOutcome(t, o, 1,
		`p/b_test.go: directive comments differ: before []; after ["//nolint:errcheck // checked by hand"]`)
}

func TestMergeChangingTheExportsGoldenIsRefused(t *testing.T) {
	t.Parallel()
	o := kindOutcome(t, mergeMap, append(mergeBefore("s + Prod()"), "api/exports.golden", "x\n"),
		append(mergeAfter("", "strV"), "api/exports.golden", "y\n"))
	wantOutcome(t, o, 2, "merge: api/exports.golden is regenerated only in a rename commit")
}

func TestRenameOutcomePrintsItsSchemaTwoLinesOnEveryExit(t *testing.T) {
	t.Parallel()
	for _, o := range []renameOutcome{
		{verdict: verdict{refused: []string{"x is refused"}}, printed: []string{"subtest a -> b run by go:m.TestT"}},
		{verdict: verdict{differ: []string{"x differs"}}, printed: []string{"subtest a -> b run by go:m.TestT"}},
	} {
		var out bytes.Buffer
		printOutcome(o, &out)
		lines := bytes.Split(bytes.TrimSuffix(out.Bytes(), []byte("\n")), []byte("\n"))
		if !slices.ContainsFunc(lines, func(l []byte) bool {
			return string(l) == "astequal: subtest a -> b run by go:m.TestT"
		}) {
			t.Fatalf("printOutcome: %q; want the subtest line on exit %d", out.String(), exitOf(o))
		}
	}
}
