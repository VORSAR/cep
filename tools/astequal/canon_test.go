package main

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// viaParsed builds a side's canonical map the way the rename mode will: parse each file, then hand the tree to
// parsed. It ends as canonical does, folding the heads and the import sets into the map.
func viaParsed(t *testing.T, files map[string][]byte) map[string]string {
	t.Helper()
	side := &sideState{
		out: map[string]string{}, countersByContext: map[string]*contextCounters{},
		heads: map[string]map[string]bool{}, imports: map[string]map[string]bool{},
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		file, fset, err := parse(name, files[name])
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		side.parsed(name, fset, file, len(files[name]))
	}
	for dir, h := range side.heads {
		side.out[dir+headKey] = strings.Join(slices.Sorted(maps.Keys(h)), "\n")
	}
	for key, texts := range side.imports {
		side.out[key] = strings.Join(slices.Sorted(maps.Keys(texts)), "\n")
	}
	return side.out
}

// TestParsedMatchesFile: parse followed by parsed keys a file exactly as addFile does, for a plain file, a trailing
// //go: directive after the last declaration, a _test.go file and a //go:build constraint.
func TestParsedMatchesFile(t *testing.T) {
	t.Parallel()
	const trailing = "package p\n\nfunc F() {}\n\n//go:generate go run gen.go\n"
	cases := map[string]struct {
		files   map[string][]byte
		wantKey string // a key the source must produce, so the case exercises what it names
		wantSub string // a substring of that key's text
	}{
		"plain": {
			files:   src("p/a.go", "package p\n\nimport \"fmt\"\n\nvar V = 1\n\nfunc init() {}\n\nfunc F() { fmt.Println(V) }\n"),
			wantKey: "p: func F",
		},
		"trailing directive": {
			files:   src("p/a.go", trailing),
			wantKey: "p" + headKey,
			wantSub: "trailing //go:generate go run gen.go\n",
		},
		"test file": {
			files:   src("p/a_test.go", "package p\n\nfunc TestF() {}\n"),
			wantKey: "p [test]: func TestF",
		},
		"build constraint": {
			files:   src("p/a_linux.go", "//go:build linux && amd64\n\npackage p\n\nfunc G() {}\n"),
			wantKey: `p [goos=linux build="linux && amd64"]: func G`,
		},
		"all together": {
			files: src(
				"p/a.go", "package p\n\nfunc init() {}\n",
				"p/b.go", trailing,
				"p/b_test.go", "package p\n\nfunc init() {}\n",
				"p/c.go", "//go:build ignore\n\npackage p\n\nfunc init() {}\n",
			),
			wantKey: "p" + headKey,
			wantSub: "trailing //go:generate go run gen.go\n",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want, err := canonical(tc.files)
			if err != nil {
				t.Fatalf("canonical: %v", err)
			}
			text, ok := want[tc.wantKey]
			if !ok {
				t.Fatalf("canonical has no key %q; keys %q", tc.wantKey, slices.Sorted(maps.Keys(want)))
			}
			if !strings.Contains(text, tc.wantSub) {
				t.Fatalf("key %q's text %q lacks %q", tc.wantKey, text, tc.wantSub)
			}
			got := viaParsed(t, tc.files)
			if !maps.Equal(got, want) {
				t.Fatalf("parse+parsed differs from addFile:\n got %q\nwant %q", got, want)
			}
		})
	}
}

// TestCompareCanonCountsAndDiffers: compareCanon names, sorted, every key whose text differs or that one side
// lacks, and counts every key that is not a directory's file heads.
func TestCompareCanonCountsAndDiffers(t *testing.T) {
	t.Parallel()
	b := map[string]string{
		"p: package":     "package p in p",
		"q: package":     "package q in q",
		"p: func F":      "f",
		"p: func G":      "g",
		"p: var V":       "v",
		"p: var package": "w",
	}
	a := map[string]string{
		"p: package":     "package p in p\ntrailing //go:generate x\n",
		"q: package":     "package q in q",
		"p: func F":      "f",
		"p: func G":      "g2",
		"p: type T":      "t",
		"p: var package": "w",
	}
	differ, decls := compareCanon(b, a)
	wantDiffer := []string{"p: func G", "p: package", "p: type T", "p: var V"}
	if !slices.Equal(differ, wantDiffer) {
		t.Errorf("differ = %q, want %q", differ, wantDiffer)
	}
	// p: func F, p: func G, p: var V, p: type T, p: var package; the two ": package" heads are not declarations.
	if decls != 5 {
		t.Errorf("decls = %d, want 5", decls)
	}
	differ, decls = compareCanon(b, b)
	if len(differ) != 0 || decls != 4 {
		t.Errorf("compareCanon(b, b) = %q, %d; want no keys, 4", differ, decls)
	}
}

// TestUniqueDeclKey: a declaration's key is "<context>: <key>" while that is free, else the first free
// "<context>: <key>#dup<n>" counting n from 2; a taken suffixed key moves it on to the next n.
func TestUniqueDeclKey(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		taken []string
		want  string
	}{
		"free":                  {nil, "dir: func F"},
		"taken once":            {[]string{"dir: func F"}, "dir: func F#dup2"},
		"taken twice":           {[]string{"dir: func F", "dir: func F#dup2"}, "dir: func F#dup3"},
		"another context taken": {[]string{"other: func F"}, "dir: func F"},
		"another key taken":     {[]string{"dir: func G"}, "dir: func F"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			isTaken := func(key string) bool { return slices.Contains(c.taken, key) }
			if got := uniqueDeclKey("dir", "func F", isTaken); got != c.want {
				t.Errorf("uniqueDeclKey = %q, want %q", got, c.want)
			}
		})
	}
}
