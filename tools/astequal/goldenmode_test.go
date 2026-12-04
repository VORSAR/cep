package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sidecarPath is the sidecar the -project-golden mode reads at <head>, named as the sprint names it.
const sidecarPath = "docs/sprints/s1-1c-12-renames.json"

// typeConstsSource is the sidecar row G6-40's shape: the consts String and Int of type Type, and an interface whose
// methods spell String and Int as other objects.
const typeConstsSource = "package p\n\ntype Type int\n\nconst (\n\tString Type = iota\n\tInt\n)\n\n" +
	"type Reader interface {\n\tString(attr int) (string, bool)\n\tInt(attr int) (int64, bool)\n}\n"

// typeConstsRenamedSource is typeConstsSource with the consts renamed TypeString and TypeInt.
const typeConstsRenamedSource = "package p\n\ntype Type int\n\nconst (\n\tTypeString Type = iota\n\tTypeInt\n)\n\n" +
	"type Reader interface {\n\tString(attr int) (string, bool)\n\tInt(attr int) (int64, bool)\n}\n"

// readerEntry is the Reader interface's entry in apipartition's form, on both sides.
const readerEntry = "p Reader type type Reader interface {\n\tString(attr int) (string, bool)\n" +
	"\tInt(attr int) (int64, bool)\n}\n"

// typeConstsGolden is typeConstsSource's golden, sorted by line: the consts with their iota markers, the
// interface, the type.
const typeConstsGolden = "p Int const const Int Type = iota // iota 1\n" + readerEntry +
	"p String const const String Type = iota // iota 0\np Type type type Type int\n"

// typeConstsRenamedGolden is typeConstsRenamedSource's golden: the renamed consts sort after the type.
const typeConstsRenamedGolden = readerEntry + "p Type type type Type int\n" +
	"p TypeInt const const TypeInt Type = iota // iota 1\np TypeString const const TypeString Type = iota // iota 0\n"

// typeConstsSidecar renames the consts String and Int (G6-40's rows) and carries a py entry, which the mode skips;
// a row without entries is read too.
const typeConstsSidecar = `{"schema": 1, "rows": [` +
	`{"id": "G6-40", "entries": [` +
	`{"lang": "py", "module": "gate.zz.launcher", "object": "String", "to": "text"}, ` +
	`{"lang": "go", "pkg": "example.com/m/p", "object": "String", "to": "TypeString"}, ` +
	`{"lang": "go", "pkg": "example.com/m/p", "object": "Int", "to": "TypeInt"}]}, ` +
	`{"id": "G5-141", "entries": []}]}` + "\n"

// alphaBetaSource declares two structs; alphaBetaGolden is its golden.
const (
	alphaBetaSource = "package p\n\ntype Alpha struct {\n\tName string\n}\n\ntype Beta struct {\n\tCount int\n}\n"
	alphaBetaGolden = "p Alpha type type Alpha struct {\n\tName string\n}\n" +
		"p Beta type type Beta struct {\n\tCount int\n}\n"
	gammaBetaSource = "package p\n\ntype Gamma struct {\n\tName string\n}\n\ntype Beta struct {\n\tCount int\n}\n"
)

// sidecarOneRename is a sidecar whose one row renames example.com/m/p's object to to.
func sidecarOneRename(object, to string) string {
	return `{"schema": 1, "rows": [{"id": "G6-1", "entries": [` +
		`{"lang": "go", "pkg": "example.com/m/p", "object": "` + object + `", "to": "` + to + `"}]}]}` + "\n"
}

// projectGoldenRepo commits the base module (p/p.go and its golden), then the head (p/p.go, the head golden and the
// sidecar), and returns the repository and the two commits.
func projectGoldenRepo(t *testing.T, baseSource, baseGolden, headSource, headGolden, sidecar string) (
	dir, base, head string,
) {
	t.Helper()
	dir = gitRepo(t, src("go.mod", tinyModule, "p/p.go", baseSource, goldenPath, baseGolden))
	base = gitIn(t, dir, "rev-parse", "HEAD")
	head = commitFiles(t, dir, src("p/p.go", headSource, goldenPath, headGolden, sidecarPath, sidecar,
		registryPath, regenerationRegistry))
	return dir, base, head
}

// projectGoldenIn runs astequal -project-golden args in dir through run, the dispatch line included.
func projectGoldenIn(dir string, args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = run(dir, append([]string{"-project-golden"}, args...), &out, &errOut)
	return code, out.String(), errOut.String()
}

// wantProjectGolden checks the exit code, the whole stdout and the whole stderr of one run.
func wantProjectGolden(t *testing.T, dir string, code int, stdout, stderr string, args ...string) {
	t.Helper()
	gotCode, gotOut, gotErr := projectGoldenIn(dir, args...)
	if gotCode != code || gotOut != stdout || gotErr != stderr {
		t.Fatalf("astequal -project-golden %q: exit %d stdout %q stderr %q; want exit %d stdout %q stderr %q",
			args, gotCode, gotOut, gotErr, code, stdout, stderr)
	}
}

func TestProjectGoldenModeMissingEntryUnequal(t *testing.T) {
	t.Parallel()
	// The head renames Alpha to Gamma and keeps the before golden: the projection's Gamma entry is missing there
	// and its Alpha entry is extra.
	dir, base, head := projectGoldenRepo(t, alphaBetaSource, alphaBetaGolden, gammaBetaSource, alphaBetaGolden,
		sidecarOneRename("Alpha", "Gamma"))
	wantProjectGolden(t, dir, 1,
		"astequal: golden: entry missing p Gamma type type Gamma struct {\n\tName string\n}\n"+
			"astequal: golden: entry extra p Alpha type type Alpha struct {\n\tName string\n}\n", "",
		sidecarPath, base, head)
}

func TestProjectGoldenModeSameSpelledEqual(t *testing.T) {
	t.Parallel()
	// The row G6-40: the consts are renamed, the interface's same-spelled methods are other objects and stay.
	dir, base, head := projectGoldenRepo(t, typeConstsSource, typeConstsGolden, typeConstsRenamedSource,
		typeConstsRenamedGolden, typeConstsSidecar)
	wantProjectGolden(t, dir, 0, "astequal: golden: 4 entries equal\n", "", sidecarPath, base, head)
}

func TestProjectGoldenModeResolutionRefused(t *testing.T) {
	t.Parallel()
	// The sidecar's one go entry names no object at <base>: the map's resolution refusal, then "refused".
	dir, base, head := projectGoldenRepo(t, alphaBetaSource, alphaBetaGolden, alphaBetaSource, alphaBetaGolden,
		sidecarOneRename("Missing", "Present"))
	wantProjectGolden(t, dir, 2,
		"astequal: go[0]: example.com/m/p has no object Missing\nastequal: refused\n", "", sidecarPath, base, head)
}

func TestProjectGoldenModeSkipsEntriesOutsideTheGolden(t *testing.T) {
	t.Parallel()
	// The registry's apidiff row covers ./p only. The sidecar's first entry renames q's Helper, created inside the
	// sprint so absent at <base>: q is not the golden's, so the entry is skipped, not resolved, and the verdict is
	// the golden's alone, Alpha renamed Gamma on both sides.
	dir := gitRepo(t, src("go.mod", tinyModule, "p/p.go", alphaBetaSource, goldenPath, alphaBetaGolden,
		"q/q.go", "package q\n\n// Old is q's one declaration.\nfunc Old() {}\n"))
	base := gitIn(t, dir, "rev-parse", "HEAD")
	sidecar := `{"schema": 1, "rows": [{"id": "G5-183", "entries": [` +
		`{"lang": "go", "pkg": "example.com/m/q", "object": "Helper", "to": "Assist"}, ` +
		`{"lang": "go", "pkg": "example.com/m/p", "object": "Alpha", "to": "Gamma"}]}]}` + "\n"
	head := commitFiles(t, dir, src("p/p.go", gammaBetaSource, sidecarPath, sidecar, registryPath, regenerationRegistry,
		goldenPath, "p Beta type type Beta struct {\n\tCount int\n}\np Gamma type type Gamma struct {\n\tName string\n}\n"))
	wantProjectGolden(t, dir, 0, "astequal: golden: 2 entries equal\n", "", sidecarPath, base, head)
}

func TestProjectGoldenModeThroughSkipsLaterWaves(t *testing.T) {
	t.Parallel()
	// The W1 row's rename of Beta to Delta is made at <head>; the W3 row's public rename of Alpha to Gamma is not
	// yet. With --through W1 or W2 only the W1 row contributes, and the goldens agree; without --through, or with
	// --through W3, the W3 row does too, so Gamma is missing and Alpha extra.
	sidecar := `{"schema": 1, "rows": [` +
		`{"id": "G5-2", "wave": "W1", "entries": [{"lang": "go", "pkg": "example.com/m/p", "object": "Beta", ` +
		`"to": "Delta"}]}, ` +
		`{"id": "G5-3", "wave": "W3", "entries": [{"lang": "go", "pkg": "example.com/m/p", "object": "Alpha", ` +
		`"to": "Gamma"}]}]}` + "\n"
	alphaDeltaSource := "package p\n\ntype Alpha struct {\n\tName string\n}\n\ntype Delta struct {\n\tCount int\n}\n"
	alphaDeltaGolden := "p Alpha type type Alpha struct {\n\tName string\n}\n" +
		"p Delta type type Delta struct {\n\tCount int\n}\n"
	dir, base, head := projectGoldenRepo(t, alphaBetaSource, alphaBetaGolden, alphaDeltaSource, alphaDeltaGolden,
		sidecar)
	const equal = "astequal: golden: 2 entries equal\n"
	const unequal = "astequal: golden: entry missing p Gamma type type Gamma struct {\n\tName string\n}\n" +
		"astequal: golden: entry extra p Alpha type type Alpha struct {\n\tName string\n}\n"
	wantProjectGolden(t, dir, 0, equal, "", sidecarPath, base, head, "--through", "W1")
	wantProjectGolden(t, dir, 0, equal, "", sidecarPath, base, head, "--through", "W2")
	wantProjectGolden(t, dir, 1, unequal, "", sidecarPath, base, head, "--through", "W3")
	wantProjectGolden(t, dir, 1, unequal, "", sidecarPath, base, head)
	// A row whose wave is null never contributes under --through: its entry names no object at <base>, which
	// would be refused were it resolved.
	withNull := commitFiles(t, dir, src(sidecarPath, strings.TrimSuffix(sidecar, "]}\n")+", "+
		`{"id": "G5-141", "wave": null, "entries": [{"lang": "go", "pkg": "example.com/m/p", "object": "Missing", `+
		`"to": "Present"}]}]}`+"\n"))
	wantProjectGolden(t, dir, 1, unequal, "", sidecarPath, base, withNull, "--through", "W3")
}

func TestProjectGoldenModeUsageAndErrorsExit2(t *testing.T) {
	t.Parallel()
	dir, base, head := projectGoldenRepo(t, alphaBetaSource, alphaBetaGolden, alphaBetaSource, alphaBetaGolden,
		sidecarOneRename("Alpha", "Gamma"))
	const usage = "usage: astequal -project-golden <sidecar.json> <base> <head> [--through W1|W2|W3]\n"
	for _, args := range [][]string{
		nil, {sidecarPath, base}, {sidecarPath, base, head, "p"}, {sidecarPath, base, head, "--through"},
		{sidecarPath, base, head, "--through", "W4"}, {sidecarPath, base, head, "--through", "w1"},
		{sidecarPath, base, head, "--wave", "W1"}, {sidecarPath, base, head, "--through", "W1", "W2"},
	} {
		wantProjectGolden(t, dir, 2, "", usage, args...)
	}
	// A sidecar absent at <head>, and one that is not schema 1, are errors.
	code, stdout, stderr := projectGoldenIn(dir, "docs/none.json", base, head)
	if code != 2 || stdout != "" || stderr == "" {
		t.Errorf("absent sidecar: exit %d stdout %q stderr %q; want exit 2 and an error", code, stdout, stderr)
	}
	bad := commitFiles(t, dir, src(sidecarPath, `{"schema": 2, "rows": []}`))
	wantProjectGolden(t, dir, 2, "", "astequal: sidecar "+sidecarPath+": schema must be 1\n", sidecarPath, base, bad)
	// A registry at <head> without the apidiff row, one that is not JSON, and none at all are errors naming it.
	noRow := commitFiles(t, dir, src(sidecarPath, sidecarOneRename("Alpha", "Gamma"),
		registryPath, `{"schema": 1, "rows": []}`))
	wantProjectGolden(t, dir, 2, "", "astequal: the registry has no apidiff row running gate/runner/rows/apidiff.py "+
		"over package dirs\n", sidecarPath, base, noRow)
	notJSON := commitFiles(t, dir, src(registryPath, `{"rows": `))
	if code, stdout, stderr := projectGoldenIn(dir, sidecarPath, base, notJSON); code != 2 || stdout != "" ||
		!strings.HasPrefix(stderr, "astequal: the registry: ") {
		t.Errorf("registry not JSON: exit %d stdout %q stderr %q; want exit 2 and the registry named", code, stdout,
			stderr)
	}
	absent := commitFiles(t, dir, nil, registryPath)
	if code, stdout, stderr := projectGoldenIn(dir, sidecarPath, base, absent); code != 2 || stdout != "" ||
		!strings.Contains(stderr, registryPath) {
		t.Errorf("registry absent: exit %d stdout %q stderr %q; want exit 2 and the registry named", code, stdout,
			stderr)
	}
}

// regenerationRegistry is a registry whose apidiff row names the package dir ./p after the row's script.
const regenerationRegistry = `{"schema": 1, "rows": [` +
	`{"id": "lint", "command": ["python3.15", "gate/runner/rows/lint.py"]}, ` +
	`{"id": "apidiff", "command": ["python3.15", "-I", "-B", "-X", "utf8", "gate/runner/rows/apidiff.py", "./p"]}]}`

// regenerationTree commits a module whose p declares New (renamed from Old), a copy of tools/apipartition, and the
// golden, and returns the work tree.
func regenerationTree(t *testing.T, golden string) string {
	t.Helper()
	apipartition, err := os.ReadFile(filepath.Join("..", "apipartition", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	return gitRepo(t, src("go.mod", tinyModule,
		"p/p.go", "package p\n\n// New compares.\nfunc New(a, b int) bool { return a < b }\n",
		"tools/apipartition/main.go", string(apipartition),
		goldenPath, golden))
}

func TestRenamedGoldenNotRegeneratedRefused(t *testing.T) {
	t.Parallel()
	// The golden still names Old: apipartition --write prints New.
	tree := regenerationTree(t, "p Old func func Old(a, b int) bool\n")
	if got := goldenRegenerationRefusal(tree, []byte(regenerationRegistry)); got != goldenNotRegeneratedRefusal {
		t.Fatalf("got %q, want %q", got, goldenNotRegeneratedRefusal)
	}
}

func TestRenamedGoldenRegeneratedEqual(t *testing.T) {
	t.Parallel()
	tree := regenerationTree(t, "p New func func New(a, b int) bool\n")
	if got := goldenRegenerationRefusal(tree, []byte(regenerationRegistry)); got != "" {
		t.Fatalf("got %q, want no refusal", got)
	}
}

func TestRenamedGoldenRegenerationFailureRefused(t *testing.T) {
	t.Parallel()
	tree := regenerationTree(t, "p New func func New(a, b int) bool\n")
	// The row names a package dir the tree lacks: go run fails, and the refusal carries its first stderr line.
	missing := bytes.ReplaceAll([]byte(regenerationRegistry), []byte(`"./p"`), []byte(`"./absent"`))
	const want = goldenNotRegeneratedRefusal + ": exit status 2"
	if got := goldenRegenerationRefusal(tree, missing); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// A registry without the apidiff row, and one that is not JSON, name what is missing.
	for registry, want := range map[string]string{
		`{"schema": 1, "rows": []}`: goldenNotRegeneratedRefusal + ": the registry has no apidiff row running " +
			"gate/runner/rows/apidiff.py",
		`{"rows": `: goldenNotRegeneratedRefusal + ": the registry: ",
	} {
		if got := goldenRegenerationRefusal(tree, []byte(registry)); !bytes.HasPrefix([]byte(got), []byte(want)) {
			t.Errorf("registry %q: got %q, want a refusal starting %q", registry, got, want)
		}
	}
}
