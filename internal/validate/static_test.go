package validate

import (
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The tests here read .cep programs through internal/parser: the one import test_imports allows this package's
// tests.

// expectLine is the first line of a test program: `-- expect: <CODE> (<reason>) @ <line>:<col>`.
var expectLine = regexp.MustCompile(`^-- expect: (E-[A-Z]+-\d{3}) \(.*\) @ (\d+):(\d+)$`)

// TestEachCounterProgramRaisesItsOneFinding: each test program in testdata/, written from the spec before this package,
// yields exactly its one finding — that code, at that line and column, with errors.md's fix text.
func TestEachCounterProgramRaisesItsOneFinding(t *testing.T) {
	t.Parallel()
	for _, path := range programs(t) {
		t.Run(strings.TrimSuffix(filepath.Base(path), ".cep"), func(t *testing.T) {
			t.Parallel()
			src := readFile(t, path)
			m := expectLine.FindStringSubmatch(strings.SplitN(src, "\n", 2)[0])
			if m == nil {
				t.Fatalf("%s: the first line is not an expect line", path)
			}
			line, _ := strconv.Atoi(m[2])
			col, _ := strconv.Atoi(m[3])
			got := findings(t, path, src, Options{})
			if len(got) != 1 {
				t.Fatalf("want exactly one finding, %s at %d:%d; got %d: %v", m[1], line, col, len(got), got)
			}
			f := got[0]
			// To read one program's finding: go test ./internal/validate -v -run
			// 'TestEachCounterProgramRaisesItsOneFinding/<file>'.
			t.Logf("%s", f)
			if f.Code != m[1] || f.Line != line || f.Col != col {
				t.Fatalf("want %s at %d:%d; got %s", m[1], line, col, f)
			}
			if want := catalog[f.Code].Fix; f.Fix == "" || f.Fix != want {
				t.Fatalf("fix text %q; errors.md says %q", f.Fix, want)
			}
		})
	}
}

func glob(t *testing.T, patterns ...string) []string {
	t.Helper()
	var files []string
	for _, pattern := range patterns {
		found, err := filepath.Glob(filepath.Join(languageDocs, pattern))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	return files
}

// TestEveryStaticCodeIsAccountedFor: each [static] code has a test program, or is unreachable in v0.1 with a unit
// test of its check, or names the sprint that implements it. Nothing is skipped silently.
func TestEveryStaticCodeIsAccountedFor(t *testing.T) {
	t.Parallel()
	tested := map[string]bool{}
	for _, path := range programs(t) {
		if m := expectLine.FindStringSubmatch(strings.SplitN(readFile(t, path), "\n", 2)[0]); m != nil {
			tested[m[1]] = true
		}
	}
	codes := make([]string, 0, len(catalog))
	for code := range catalog {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	for _, code := range codes {
		e := catalog[code]
		switch {
		case e.Later != "" && tested[code]:
			t.Errorf("%s has a test program but is marked for %s", code, e.Later)
		case e.Unreachable && tested[code]:
			t.Errorf("%s has a test program but is marked unreachable", code)
		case e.Deploy && tested[code]:
			t.Errorf("%s is raised at deploy, not by Check, but has a test program", code)
		case e.Later == "" && !e.Unreachable && !e.Deploy && !tested[code]:
			t.Errorf("%s has no test program in testdata/", code)
		}
	}
	for code := range tested {
		if _, ok := catalog[code]; !ok {
			t.Errorf("a test program expects %s, which is not a [static] code", code)
		}
	}
}

// baseLines is where a rule appended to base starts: the check tests count their line numbers from it.
var baseLines = strings.Count(base, "\n")
