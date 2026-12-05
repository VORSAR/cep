package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCoveredModeIsDispatchedToRunCovered(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	code := run(t.TempDir(), []string{"-covered", "x.json"}, &stdout, &stderr)
	if want := coveredUsage + "\n"; code != 2 || stdout.Len() != 0 || stderr.String() != want {
		t.Fatalf("astequal -covered: exit %d, stdout %q, stderr %q; want 2 and %q", code, stdout.String(),
			stderr.String(), want)
	}
}

// profile is a cover profile of p/a.go's two blocks, each covered when its count is 1.
func profile(first, second string) []byte {
	return []byte("mode: set\nexample.com/m/p/a.go:3.20,5.2 1 " + first + "\nexample.com/m/p/a.go:7.10,8.2 1 " + second +
		"\n")
}

var coveredRevs = [2]string{"abc", "def"}

func TestCoveredSetUnchangedIsEqual(t *testing.T) {
	t.Parallel()
	p := profile("1", "0")
	printed, differ, refused := coveredVerdict("p", [2][]byte{p, p}, [2][]byte{p, p}, "example.com/m", coveredRevs)
	if want := []string{"covered: p: 1 blocks covered at both sides"}; !slices.Equal(printed, want) || differ != nil ||
		refused != nil {
		t.Fatalf("printed %q, differ %q, refused %q; want %q", printed, differ, refused, want)
	}
}

func TestCoveredSetLosingABlockDiffers(t *testing.T) {
	t.Parallel()
	b, a := profile("1", "0"), profile("0", "1")
	_, differ, refused := coveredVerdict("p", [2][]byte{b, b}, [2][]byte{a, a}, "example.com/m", coveredRevs)
	want := []string{"covered: p: - p/a.go:3.20,5.2", "covered: p: + p/a.go:7.10,8.2"}
	if !slices.Equal(differ, want) || refused != nil {
		t.Fatalf("differ %q, refused %q; want %q", differ, refused, want)
	}
}

func TestCoveredSetUnstableIsRefused(t *testing.T) {
	t.Parallel()
	p := profile("1", "0")
	_, _, refused := coveredVerdict("p", [2][]byte{p, profile("1", "1")}, [2][]byte{p, p}, "example.com/m",
		coveredRevs)
	want := []string{"covered: p: the covered set differs between two runs at abc (1 blocks); the covered-statement " +
		"form cannot prove this removal; use plants"}
	if !slices.Equal(refused, want) {
		t.Fatalf("refused %q; want %q", refused, want)
	}
}

func TestCoveredProfileLineThatDoesNotParseIsRefused(t *testing.T) {
	t.Parallel()
	p := profile("1", "0")
	bad := []byte("mode: set\nexample.com/m/p/a.go:3.20 1 1\n")
	_, _, refused := coveredVerdict("p", [2][]byte{p, p}, [2][]byte{p, bad}, "example.com/m", coveredRevs)
	if want := []string{"covered: after-2.out:2: not a cover profile line"}; !slices.Equal(refused, want) {
		t.Fatalf("refused %q; want %q", refused, want)
	}
}

// coveredMap is a schema-2 map removing p's TestA with a covered proof, or with plants when covered is false.
func coveredMap(covered bool) string {
	proof := `{"covered": "unchanged"}`
	if !covered {
		proof = `{"plants": ["docs/sprints/s1-1c-13-plants/TG-1.json"]}`
	}
	return `{"schema": 2, "commit": "test(p): TestA is removed", "removed": [{"id": "go:github.com/vorsar/cep/p.TestA", ` +
		`"what": "test", "proof": ` + proof + `}]}` + "\n"
}

// fakeGo puts a go on PATH (with git's directory, /bin and /usr/bin) that logs its arguments to <dir>/go.log, writes a profile of one covered block to its
// -coverprofile file, and then runs tail (shell text run last: an exit, or a sleep); it returns the log's path.
func fakeGo(t *testing.T, tail string) string {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(bin, "go.log")
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\nfor a in \"$@\"; do\n\tcase \"$a\" in\n\t-coverprofile=*) " +
		"printf 'mode: set\\ngithub.com/vorsar/cep/p/a.go:3.20,5.2 1 1\\n' > \"${a#-coverprofile=}\";;\n\tesac\ndone\n" + tail +
		"\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o755); err != nil {
		t.Fatalf("write the fake go: %v", err)
	}
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("find git: %v", err)
	}
	t.Setenv("PATH", strings.Join([]string{bin, filepath.Dir(gitPath), "/bin", "/usr/bin"},
		string(os.PathListSeparator)))
	return log
}

// coveredIn runs astequal -covered over a commit adding p's test file and the map, the module renamed to the one
// the map's ids name, with the timeout.
func coveredIn(t *testing.T, mapBody string, extra map[string][]byte, timeout time.Duration) (int, string, string) {
	t.Helper()
	files := src("p/a_test.go", "package p\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) {}\n",
		kindMapPath, mapBody, "go.mod", "module github.com/vorsar/cep\n\ngo 1.27\n")
	for k, v := range extra {
		files[k] = v
	}
	dir, before, after := renamesRepo(t, files)
	var stdout, stderr bytes.Buffer
	code := runCoveredWith(dir, []string{kindMapPath, before, after}, &stdout, &stderr, timeout)
	return code, stdout.String(), stderr.String()
}

// The cases below put a fake go on PATH with t.Setenv, which a parallel test may not.

func TestCoveredRunsGoTestTwicePerSide(t *testing.T) {
	log := fakeGo(t, "exit 0")
	code, stdout, stderr := coveredIn(t, coveredMap(true), nil, time.Minute)
	if want := "astequal: covered: p: 1 blocks covered at both sides\n"; code != 0 || stdout != want {
		t.Fatalf("exit %d, stdout %q, stderr %q; want 0, %q", code, stdout, stderr, want)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("read the log: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 4 {
		t.Fatalf("go ran %d times: %q; want 4", len(lines), lines)
	}
	for i, line := range lines {
		side := []string{"before", "before", "after", "after"}[i]
		want := "test -count=1 -covermode=set -coverpkg=./... -coverprofile="
		suffix := "/" + side + "-" + []string{"1", "2"}[i%2] + ".out ./p"
		if !strings.HasPrefix(line, want) || !strings.HasSuffix(line, suffix) {
			t.Errorf("run %d: %q; want %q…%q", i+1, line, want, suffix)
		}
	}
}

func TestCoveredRemovalChangingProductionIsRefused(t *testing.T) {
	fakeGo(t, "exit 0")
	code, stdout, _ := coveredIn(t, coveredMap(true), src("p/a.go", "package p\n\nfunc Old(a, b int) bool { "+
		"return a <= b }\n"), time.Minute)
	want := "astequal: covered: p/a.go is not a test file; a removal changes test files only\nastequal: refused\n"
	if code != 2 || stdout != want {
		t.Fatalf("exit %d, stdout %q; want 2, %q", code, stdout, want)
	}
}

func TestCoveredWithNoCoveredRemovalIsRefused(t *testing.T) {
	fakeGo(t, "exit 0")
	code, stdout, _ := coveredIn(t, coveredMap(false), nil, time.Minute)
	want := "astequal: the map has no Go removal with a covered proof\nastequal: refused\n"
	if code != 2 || stdout != want {
		t.Fatalf("exit %d, stdout %q; want 2, %q", code, stdout, want)
	}
}

func TestCoveredGoTestFailingIsRefused(t *testing.T) {
	fakeGo(t, "echo 'FAIL p'\nexit 1")
	code, stdout, _ := coveredIn(t, coveredMap(true), nil, time.Minute)
	if code != 2 || !strings.Contains(stdout, "astequal: covered: go test ./p at ") ||
		!strings.Contains(stdout, ": exit 1: FAIL p\n") {
		t.Fatalf("exit %d, stdout %q; want 2 and the go test ./p exit 1 line", code, stdout)
	}
}

func TestCoveredRunTimingOutIsRefused(t *testing.T) {
	fakeGo(t, "exec sleep 30")
	code, stdout, _ := coveredIn(t, coveredMap(true), nil, time.Second)
	if code != 2 || !strings.Contains(stdout, "astequal: covered: go test ./p at ") ||
		!strings.Contains(stdout, ": timed out after 1s\n") {
		t.Fatalf("exit %d, stdout %q; want 2 and the timed out line", code, stdout)
	}
}
