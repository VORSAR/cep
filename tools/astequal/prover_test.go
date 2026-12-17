package main

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// provers are the provers that tests share. A prover reads the standard library once, which is most of what a proof of a
// small module costs, and is for one goroutine at a time: a test takes an idle one, or a new one when none is, and
// gives it back for the next.
type provers struct {
	mu   sync.Mutex
	idle []*prover // the last given back is the first taken, so there are only as many as tests used at once
	held map[*testing.T]*prover
}

var sharedProvers = sync.OnceValue(func() *provers { return &provers{held: map[*testing.T]*prover{}} })

// take is a prover nothing else uses until it is given back.
func (ps *provers) take() *prover {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	last := len(ps.idle) - 1
	if last < 0 {
		return newProver()
	}
	p := ps.idle[last]
	ps.idle = ps.idle[:last]
	return p
}

// give makes p idle.
func (ps *provers) give(p *prover) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	ps.idle = append(ps.idle, p)
}

// heldBy is the prover t holds, or nil, and what it holds from now on when keep is not nil.
func (ps *provers) heldBy(t *testing.T, keep *prover) *prover {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if keep != nil {
		ps.held[t] = keep
	}
	return ps.held[t]
}

// release ends what t holds.
func (ps *provers) release(t *testing.T) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	delete(ps.held, t)
}

// proverOf is the prover t holds from its first call until it ends. A side goes on reading with the prover that loaded
// it, so a test that builds its sides itself holds the prover for as long as it has them.
func proverOf(t *testing.T) *prover {
	t.Helper()
	ps := sharedProvers()
	if p := ps.heldBy(t, nil); p != nil {
		return p
	}
	p := ps.take()
	t.Cleanup(func() {
		ps.release(t)
		if !t.Failed() { // a test that stopped short may have left p half way through a read
			ps.give(p)
		}
	})
	return ps.heldBy(t, p)
}

// zSource is the file z/z.go of a library whose Set runs the statements set.
func zSource(set string) string {
	return "package z\n\nvar s int\n\n// Set gives a number.\nfunc Set() int { " + set + " }\n"
}

// One prover proves the TestA move in a work tree three times, its package p setting W by a call of a library the module
// takes from its own directory z: the library has a start-up effect, then none, then the effect again. The directory
// and the files' names are the same each time, so a verdict read from what the prover kept of the run before would be
// that run's.
func TestProverCarriesNothingFromOneProofToTheNext(t *testing.T) {
	t.Parallel()
	const pure, writes = "return 1", "s++; return s"
	const refused = "astequal: after: p/p.go:6: W has a start-up effect: calls z.example/z.Set: writes z.example/z.s" +
		startupRule + "\nastequal: refused\n"
	dir := gitRepo(t, src(append(libModule(zSource(pure)), "p/p.go",
		"package p\n\nimport \"z.example/z\"\n\n// W is what z gives.\nvar W = z.Set()\n", "q/q.go", "package q\n",
		"p/a_test.go", emptyTest("p_test", "TestA"), "p/b_test.go", emptyTest("p_test", "TestB"),
		"q/q_test.go", emptyTest("q_test", "TestQ"))...))
	if err := os.Remove(filepath.Join(dir, "p", "a_test.go")); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, src("q/a_test.go", emptyTest("q_test", "TestA"), kindMapPath, moveTestAMap))
	p := newProver()
	for i, set := range []string{writes, pure, writes} {
		writeFiles(t, dir, src("z/z.go", zSource(set)))
		code, stdout, stderr := renamesBy(p, dir, kindMapPath, "HEAD")
		switch {
		case stderr != "":
			t.Errorf("proof %d: stderr %q, want none", i, stderr)
		case set == writes && (code != 2 || stdout != refused):
			t.Errorf("proof %d, where z writes: exit %d stdout %q, want exit 2 and %q", i, code, stdout, refused)
		case set == pure && (code != 0 || !strings.Contains(stdout, "1 declarations moved, 0 copied, 1 tests")):
			t.Errorf("proof %d, where z does not: exit %d stdout %q, want exit 0 and the move's counts", i, code, stdout)
		}
	}
}

// The two sides of a commit link the same libraries, whose archives the go command names alike: the prover reads the
// init task of each once, and the after side's are only those of the packages that the commit compiles anew.
func TestProverReadsEachArchiveOnce(t *testing.T) {
	t.Parallel()
	p := newProver()
	var archives []map[string]bool
	for _, body := range []string{"return 1", "return 2"} {
		dir, _ := writeModule(t, []string{"p/p.go", "package p\n\nfunc F() int { " + body + " }\n", "p/p_test.go",
			emptyTest("p_test", "TestA")})
		entries, err := goListings(dir)[0].entries("the fixture")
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
