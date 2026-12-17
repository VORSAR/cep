package startupfx

import (
	"strings"
	"testing"
)

// loadFixture loads the module fixtureRoot makes of testdata/<name>.
func loadFixture(t *testing.T, name string) *Tree {
	t.Helper()
	tree, err := Load(fixtureRoot(t, name))
	if err != nil {
		t.Fatalf("Load(%s): %v", name, err)
	}
	return tree
}

// A package's start-up work is an init function or an initialiser with an effect, a flag's registration included;
// calls are followed into other packages, the standard library's too.
func TestStartupWorkFollowsCallIntoOtherPackage(t *testing.T) {
	t.Parallel()
	tree := loadFixture(t, "startupwork")
	for pkg, want := range map[string]string{
		"example.com/m/initfn":  "runs an init function",
		"example.com/m/other":   "",
		"example.com/m/follow":  "",
		"example.com/m/effect":  "sets First with an effect (calls example.com/m/other.Count: writes example.com/m/other.count)",
		"example.com/m/flagged": "sets verbose with an effect (registers a flag)",
		"example.com/m/pure":    "",
		"errors":                "sets errorType with an effect (calls the interface method (internal/reflectlite.Type).Elem)",
		"io":                    "",
	} {
		if got := tree.StartupWork(pkg); got != want {
			t.Errorf("StartupWork(%s) = %q, want %q", pkg, got, want)
		}
	}
}

// participle reads type descriptors at start-up (reflect.TypeOf and Elem) and does nothing else.
func TestStartupWorkOfParticipleIsNone(t *testing.T) {
	t.Parallel()
	tree := loadFixture(t, "cleanparticiple")
	for _, pkg := range []string{"github.com/alecthomas/participle/v2", "github.com/alecthomas/participle/v2/lexer"} {
		if got := tree.StartupWork(pkg); got != "" {
			t.Errorf("StartupWork(%s) = %q, want none", pkg, got)
		}
	}
}

func TestStartupWorkUnreadableSourceIsWork(t *testing.T) {
	t.Parallel()
	tree := loadFixture(t, "startupwork")
	for pkg, want := range map[string]string{
		"example.com/m/broken": "is not read: it does not type-check (cannot use \"x\" (untyped string constant) as int " +
			"value in variable declaration)",
		"example.com/m/absent": "is not read: go list does not name it",
	} {
		if got := tree.StartupWork(pkg); got != want {
			t.Errorf("StartupWork(%s) = %q, want %q", pkg, got, want)
		}
	}
}

func TestStartupWorkWithoutATreeIsWork(t *testing.T) {
	t.Parallel()
	var none *Tree
	if got := none.StartupWork("errors"); got != "is not read: no tree is loaded" {
		t.Errorf("a nil tree: StartupWork = %q, want it not read", got)
	}
	tree, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got := tree.StartupWork("errors"); got != "is not read: the tree holds no module" {
		t.Errorf("a tree with no module: StartupWork = %q, want it not read", got)
	}
}

// The packages are loaded with cgo off, so a file importing "C" is not among those judged: what it starts is unknown.
func TestStartupWorkCgoIsWork(t *testing.T) {
	t.Parallel()
	const want = `is not read: c.go imports "C"`
	if got := loadFixture(t, "startupwork").StartupWork("example.com/m/withcgo"); got != want {
		t.Errorf("StartupWork(withcgo) = %q, want %q", got, want)
	}
}

// Trees one Loader loads share each package of the standard library whose imports are the same, and judge as they would
// alone; a package of the module is never shared.
func TestLoaderSharesTheLibrariesOfItsTrees(t *testing.T) {
	t.Parallel()
	l := NewLoader()
	load := func(name string) *Tree {
		tree, err := l.Load(fixtureRoot(t, name))
		if err != nil {
			t.Fatalf("Load(%s): %v", name, err)
		}
		return tree
	}
	first, second, third := load("plantedsetenv"), load("plantedsetenv"), load("plantedtimelocal")
	for _, pkg := range []string{"os", "time", "syscall"} {
		a, b, c := first.programs["."].byPath[pkg], second.programs["."].byPath[pkg], third.programs["."].byPath[pkg]
		if a == nil || a != b || c != nil && c != a {
			t.Errorf("%s is loaded as %p, %p and %p, want one package", pkg, a, b, c)
		}
	}
	if p := "example.com/m/p"; first.programs["."].byPath[p] == second.programs["."].byPath[p] {
		t.Errorf("%s of two trees is one package, want each tree's own", p)
	}
	for i, tree := range []*Tree{first, second} {
		if got := findingLines(tree.Findings()); len(got) != 1 || !strings.HasPrefix(got[0],
			"p/p.go:5: _ has a start-up effect: calls os.Setenv: calls syscall.Setenv: ") {
			t.Errorf("tree %d: findings %q, want the planted os.Setenv alone", i, got)
		}
	}
	if got := third.Findings(); len(got) != 2 {
		t.Errorf("the third tree: %d findings %q, want its two", len(got), findingLines(got))
	}
}
