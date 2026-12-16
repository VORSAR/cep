package main

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// fuzzTest is a test file of package pkg holding the fuzz target name, which fails on the seed badSeed alone.
func fuzzTest(pkg, name string) string {
	return "package " + pkg + "\n\nimport \"testing\"\n\nfunc " + name + "(f *testing.F) {\n\tf.Add(\"ok\")\n" +
		"\tf.Fuzz(func(t *testing.T, s string) {\n\t\tif s == \"bad\" {\n\t\t\tt.Fatal(s)\n\t\t}\n\t})\n}\n"
}

const (
	badSeed   = "go test fuzz v1\nstring(\"bad\")\n"
	otherSeed = "go test fuzz v1\nstring(\"other\")\n"
)

// moveFuzzAMap moves FuzzA from p to q, renameFuzzAMap names it FuzzB, and swapFuzzMap swaps the two names.
const (
	moveFuzzAMap = `{"schema": 2, "commit": "test(q): FuzzA moves to q", "moves": [{"from": "p", "to": "q", ` +
		`"decls": ["p/p.FuzzA"], "qualifiers": {}, "copies": []}]}` + "\n"
	renameFuzzAMap = `{"schema": 2, "commit": "test(p): FuzzA is FuzzB", ` +
		`"go": [{"pkg": "example.com/m/p", "object": "FuzzA", "to": "FuzzB"}]}` + "\n"
	swapFuzzMap = `{"schema": 2, "commit": "test(p): FuzzA and FuzzB swap", ` +
		`"go": [{"pkg": "example.com/m/p_test", "object": "FuzzA", "to": "FuzzB"}, ` +
		`{"pkg": "example.com/m/p_test", "object": "FuzzB", "to": "FuzzA"}]}` + "\n"
)

// fuzzSides are the two sides of a commit: the files both hold (p and q, each with a test that stays, and both), and
// each side's own.
func fuzzSides(both, before, after map[string]string) (b, a []string) {
	common := map[string]string{"p/p.go": "package p\n", "q/q.go": "package q\n",
		"p/b_test.go": emptyTest("p", "TestB"), "q/q_test.go": emptyTest("q", "TestQ")}
	maps.Copy(common, both)
	pairs := func(own map[string]string) []string {
		files := maps.Clone(common)
		maps.Copy(files, own)
		var flat []string
		for _, name := range slices.Sorted(maps.Keys(files)) {
			flat = append(flat, name, files[name])
		}
		return flat
	}
	return pairs(before), pairs(after)
}

// fuzzCase is a commit that moves or renames FuzzA, and what the proof says of it: refused holds each refusal, none
// for a commit the proof accepts.
type fuzzCase struct {
	name                string
	mapBody             string
	both, before, after map[string]string
	refused             []string
}

func runFuzzCases(t *testing.T, cases []fuzzCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			before, after := fuzzSides(tc.both, tc.before, tc.after)
			dir, from, to := kindRepo(t, before, after, tc.mapBody)
			code, stdout, stderr := renamesIn(dir, kindMapPath, from, to)
			if len(tc.refused) == 0 {
				if code != 0 || stderr != "" {
					t.Fatalf("exit %d, stdout %q, stderr %q; want exit 0", code, stdout, stderr)
				}
				return
			}
			want := "astequal: " + strings.Join(append(slices.Clone(tc.refused), "refused\n"), "\nastequal: ")
			if code != 2 || stderr != "" || stdout != want {
				t.Fatalf("exit %d, stdout %q, stderr %q; want exit 2 and %q", code, stdout, stderr, want)
			}
		})
	}
}

const (
	seedA    = "p/testdata/fuzz/FuzzA/s1"
	seedB    = "p/testdata/fuzz/FuzzB/s1"
	seedAInQ = "q/testdata/fuzz/FuzzA/s1"
)

// A target runs the seeds of testdata/fuzz/<Target>/ in its own directory, so one that leaves them checks less.
func TestFuzzTargetLeavingItsSeedCorpusIsRefused(t *testing.T) {
	t.Parallel()
	a, b := map[string]string{"p/a_test.go": fuzzTest("p", "FuzzA")}, map[string]string{"p/a_test.go": fuzzTest("p", "FuzzB")}
	q := map[string]string{"q/a_test.go": fuzzTest("q", "FuzzA")}
	with := func(files map[string]string, more ...string) map[string]string {
		files = maps.Clone(files)
		for i := 0; i < len(more); i += 2 {
			files[more[i]] = more[i+1]
		}
		return files
	}
	const orphan = " is the seed corpus of no fuzz target after the commit"
	left := func(seed, to string) string {
		return "fuzz target FuzzA of p goes without its seed " + seed + ": " + to + " is not there after the commit"
	}
	runFuzzCases(t, []fuzzCase{
		{"moved, corpus left", moveFuzzAMap, map[string]string{seedA: badSeed}, a, q,
			[]string{left(seedA, seedAInQ), seedA + orphan}},
		{"renamed, corpus left", renameFuzzAMap, map[string]string{seedA: badSeed}, a, b,
			[]string{left(seedA, seedB), seedA + orphan}},
		{"moved, one seed of two left", moveFuzzAMap, map[string]string{"p/testdata/fuzz/FuzzA/s2": otherSeed},
			with(a, seedA, badSeed), with(q, seedAInQ, badSeed),
			[]string{left("p/testdata/fuzz/FuzzA/s2", "q/testdata/fuzz/FuzzA/s2"), "p/testdata/fuzz/FuzzA/s2" + orphan}},
		{"moved, one seed dropped", moveFuzzAMap, nil, with(a, seedA, badSeed), q, []string{left(seedA, seedAInQ)}},
		{"moved, a seed changed", moveFuzzAMap, nil, with(a, seedA, badSeed), with(q, seedAInQ, otherSeed),
			[]string{seedAInQ + " is not the bytes of " + seedA + ", a seed of fuzz target FuzzA of p"}},
		{"moved, a seed added", moveFuzzAMap, nil, with(a, seedA, badSeed),
			with(q, seedAInQ, badSeed, "q/testdata/fuzz/FuzzA/s2", otherSeed),
			[]string{"q/testdata/fuzz/FuzzA/s2 is no seed of fuzz target FuzzA of p before the commit"}},
		{"moved onto an old corpus", moveFuzzAMap, map[string]string{seedAInQ: badSeed}, a, q,
			[]string{seedAInQ + " is no seed of fuzz target FuzzA of p before the commit"}},
		{"moved, corpus copied", moveFuzzAMap, map[string]string{seedA: badSeed}, a, with(q, seedAInQ, badSeed),
			[]string{seedA + orphan}},
	})
}

func TestFuzzTargetTakingItsSeedCorpusIsEqual(t *testing.T) {
	t.Parallel()
	runFuzzCases(t, []fuzzCase{
		{"moved", moveFuzzAMap, nil, map[string]string{"p/a_test.go": fuzzTest("p", "FuzzA"), seedA: badSeed},
			map[string]string{"q/a_test.go": fuzzTest("q", "FuzzA"), seedAInQ: badSeed}, nil},
		{"renamed", renameFuzzAMap, nil, map[string]string{"p/a_test.go": fuzzTest("p", "FuzzA"), seedA: badSeed},
			map[string]string{"p/a_test.go": fuzzTest("p", "FuzzB"), seedB: badSeed}, nil},
		{"moved without a corpus", moveFuzzAMap, nil, map[string]string{"p/a_test.go": fuzzTest("p", "FuzzA")},
			map[string]string{"q/a_test.go": fuzzTest("q", "FuzzA")}, nil},
		{"another target's corpus stays", moveFuzzAMap, map[string]string{"p/c_test.go": fuzzTest("p", "FuzzC"),
			"p/testdata/fuzz/FuzzC/s1": badSeed}, map[string]string{"p/a_test.go": fuzzTest("p", "FuzzA"), seedA: badSeed},
			map[string]string{"q/a_test.go": fuzzTest("q", "FuzzA"), seedAInQ: badSeed}, nil},
	})
}

// Two targets that swap their names swap their corpora: each directory stays, with the other's seeds.
func TestFuzzTargetsSwappingNamesSwapTheirCorpora(t *testing.T) {
	t.Parallel()
	targets := func(a, b string) string {
		_, second, _ := strings.Cut(strings.Replace(fuzzTest("p_test", b), "s == \"bad\"", "s == \"other\"", 1), "\nfunc ")
		return fuzzTest("p_test", a) + "\nfunc " + second
	}
	before := map[string]string{"p/a_test.go": targets("FuzzA", "FuzzB"), seedA: badSeed, seedB: otherSeed}
	runFuzzCases(t, []fuzzCase{
		{"with their corpora", swapFuzzMap, nil, before,
			map[string]string{"p/a_test.go": targets("FuzzB", "FuzzA"), seedA: otherSeed, seedB: badSeed}, nil},
		{"corpora left", swapFuzzMap, nil, before,
			map[string]string{"p/a_test.go": targets("FuzzB", "FuzzA"), seedA: badSeed, seedB: otherSeed},
			[]string{seedB + " is not the bytes of " + seedA + ", a seed of fuzz target FuzzA of p",
				seedA + " is not the bytes of " + seedB + ", a seed of fuzz target FuzzB of p"}},
	})
}

// A package renamed with its testdata takes its targets' corpora along.
func TestRenamedPackageTakesItsSeedCorpora(t *testing.T) {
	t.Parallel()
	const body = `{"schema": 2, "commit": "refactor: io is box", "packages": [{"from": "io", "to": "box"}]}` + "\n"
	pkg := func(dir string) map[string]string {
		return map[string]string{dir + "/i.go": "package io\n", dir + "/a_test.go": fuzzTest("io", "FuzzA"),
			dir + "/testdata/fuzz/FuzzA/s1": badSeed}
	}
	dropped := pkg("box")
	delete(dropped, "box/testdata/fuzz/FuzzA/s1")
	runFuzzCases(t, []fuzzCase{
		{"with its corpus", body, nil, pkg("io"), pkg("box"), nil},
		{"without it", body, nil, pkg("io"), dropped, []string{"fuzz target FuzzA of io goes without its seed " +
			"io/testdata/fuzz/FuzzA/s1: box/testdata/fuzz/FuzzA/s1 is not there after the commit"}},
	})
}
