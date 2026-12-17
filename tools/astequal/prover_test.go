package main

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The two sides of a commit link the same libraries, whose archives the go command names alike: the prover reads the
// init task of each once, and the after side's are only those of the packages that the commit compiles anew.
func TestProverReadsEachArchiveOnce(t *testing.T) {
	t.Parallel()
	p := newProver()
	var archives []map[string]bool
	for _, body := range []string{"return 1", "return 2"} {
		dir, _ := writeModule(t, []string{"p/p.go", "package p\n\nfunc F() int { " + body + " }\n", "p/p_test.go",
			emptyTest("p_test", "TestA")})
		entries, err := goListEntries(dir, "the fixture")
		if err != nil {
			t.Fatal(err)
		}
		exports := map[string]bool{}
		for _, e := range entries {
			if e.Export != "" {
				exports[e.Export] = true
			}
		}
		tasks, err := p.initTasks(dir, entries)
		if err != nil {
			t.Fatal(err)
		}
		if tasks["os"] != "os..inittask" || tasks["example.com/m/p"] != "" {
			t.Errorf("F is %q: the init tasks of os and p are %q and %q, want os..inittask and none", body, tasks["os"],
				tasks["example.com/m/p"])
		}
		archives = append(archives, exports)
	}
	before, after := archives[0], archives[1]
	maps.DeleteFunc(after, func(archive string, _ bool) bool { return before[archive] })
	if len(after) == 0 || len(after) > 5 {
		t.Errorf("%d archives are the after side's alone, want the few of p and its test binary", len(after))
	}
	if got, want := len(p.tasks), len(before)+len(after); got != want {
		t.Errorf("the prover has read %d archives, want %d: each side's, those of both once", got, want)
	}
	if !filepath.IsAbs(p.nm) {
		t.Errorf("the prover keeps %q as the file of go tool nm, want the one it ran for both sides", p.nm)
	}
	// With every archive read, the next side that lists them asks nothing of the go command: a directory that is not
	// there fails any that runs in it.
	listed := []goListPackage{}
	for archive := range p.tasks {
		listed = append(listed, goListPackage{Export: archive})
	}
	if err := p.readArchives(filepath.Join(t.TempDir(), "absent"), listed); err != nil {
		t.Errorf("reading archives read before: %v, want no command run", err)
	}
}

// Lines come whole however the writes cut them, the last one too when nothing ends it.
func TestLineWriterJoinsWhatWritesCut(t *testing.T) {
	t.Parallel()
	const text = "one\n\ntwo three\nfour"
	want := strings.Split(text, "\n")
	for size := 1; size <= len(text); size++ {
		var got []string
		w := &lineWriter{each: func(line []byte) { got = append(got, string(line)) }}
		for chunk := range slices.Chunk([]byte(text), size) {
			if n, err := w.Write(chunk); n != len(chunk) || err != nil {
				t.Fatalf("Write(%q) = %d, %v", chunk, n, err)
			}
		}
		w.end()
		if !slices.Equal(got, want) {
			t.Errorf("written %d bytes at a time: lines %q, want %q", size, got, want)
		}
	}
}
