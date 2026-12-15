package startupfx

import "testing"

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
