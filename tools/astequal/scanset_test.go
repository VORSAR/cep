package main

import (
	"go/token"
	"maps"
	"slices"
	"strings"
	"testing"
)

// fixedSetWorld is one rename whose leftover scan takes its fixed set from leftoverFixedSet: the before side's Go
// files (path, source pairs), its other files (gate/nets.json and drivers among them), the after side's changed files
// and the map's JSON.
type fixedSetWorld struct {
	goBefore    []string
	otherBefore map[string]string
	changed     map[string]string
	mapJSON     string
}

// refused type-checks the before side, builds each target's fixed set and scans the after side: the refused lines.
func (w fixedSetWorld) refused(t *testing.T) []string {
	t.Helper()
	fset := token.NewFileSet()
	s := module(t, fset, w.goBefore...)
	bc, err := checkSide(s, fset)
	if err != nil {
		t.Fatalf("checkSide: %v", err)
	}
	m, err := loadMap("leftover.json", []byte(w.mapJSON))
	if err != nil {
		t.Fatalf("loadMap: %v", err)
	}
	targets, resolveRefused := bc.resolveTargets(m)
	if len(resolveRefused) > 0 {
		t.Fatalf("resolve: %q", resolveRefused)
	}
	maps.Insert(s.files, func(yield func(string, []byte) bool) {
		for name, body := range w.otherBefore {
			if !yield(name, []byte(body)) {
				return
			}
		}
	})
	after := maps.Clone(s.files)
	for name, body := range w.changed {
		after[name] = []byte(body)
	}
	fixed := map[string]bool{}
	for _, tg := range targets {
		maps.Copy(fixed, leftoverFixedSet(bc, tg, s.files[netsFile], s.files, m))
	}
	needles, _ := leftoverNeedles(bc, s, m, targets, nil)
	refused, _ := scanLeftovers(s.files, after, fixed, needles, m)
	return refused
}

// expectRefused compares the world's refused lines with the hand-written want.
func expectRefused(t *testing.T, w fixedSetWorld, want ...string) {
	t.Helper()
	if got := w.refused(t); !slices.Equal(got, want) {
		t.Errorf("refused: got %q, want %q", got, want)
	}
}

// netsJSON is a gate/nets.json holding the given nets, each member on its own line: line 1 is "{", line 2 is
// `"nets": [`, and each net takes one line per member plus its braces.
func netsJSON(nets ...[]string) string {
	var b strings.Builder
	b.WriteString("{\n\"nets\": [\n")
	for i, members := range nets {
		b.WriteString("{\n" + strings.Join(members, ",\n") + "\n}")
		if i < len(nets)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("]\n}\n")
	return b.String()
}

// pendingSetWorld renames p.Pending to Waiting; q references it, r declares another Pending (so the spelling is
// scoped), and the other files are the before side's nets, drivers and couplings.
func pendingSetWorld(other map[string]string, extra ...string) fixedSetWorld {
	return fixedSetWorld{
		goBefore: []string{
			"p/p.go", "package p\n\nfunc Pending() int { return 1 }\n",
			"q/q.go", "package q\n\nimport \"example.com/m/p\"\n\nvar Got = p.Pending()\n",
			"r/r.go", "package r\n\nfunc Pending() int { return 2 }\n",
		},
		otherBefore: other,
		changed: map[string]string{
			"p/p.go": "package p\n\nfunc Waiting() int { return 1 }\n",
			"q/q.go": "package q\n\nimport \"example.com/m/p\"\n\nvar Got = p.Waiting()\n",
		},
		mapJSON: renameMapJSON("p", "Pending", "Waiting", extra...),
	}
}

func TestRenamedLeftInNetPlantingDeclaringDirRefused(t *testing.T) {
	t.Parallel()
	byFile := []string{`"id": "N1"`, `"file": "p/p.go"`, `"find": "return 1"`, `"replace": "return Pending()"`}
	byPkg := []string{`"id": "N2"`, `"file": "gate/x.json"`, `"pkg": "p"`, `"find": "Pending"`}
	w := pendingSetWorld(map[string]string{netsFile: netsJSON(byFile, byPkg)})
	// N1's replace is line 7; N2's find is line 13
	expectRefused(t, w, `leftover gate/nets.json:7: "Pending" (string)`, `leftover gate/nets.json:13: "Pending" (string)`)
	byFile[3], byPkg[3] = `"replace": "return Waiting()"`, `"find": "Waiting"`
	w.changed[netsFile] = netsJSON(byFile, byPkg)
	expectRefused(t, w)
}

func TestRenamedLeftInNetOutsideDeclaringDirEqual(t *testing.T) {
	t.Parallel()
	outside := []string{`"id": "N1"`, `"file": "r/r.go"`, `"pkg": "r"`, `"find": "return Pending()"`}
	expectRefused(t, pendingSetWorld(map[string]string{netsFile: netsJSON(outside)}))
	outside[1] = `"file": "p/p.go"` // the same net planting into the declaring directory
	expectRefused(t, pendingSetWorld(map[string]string{netsFile: netsJSON(outside)}),
		`leftover gate/nets.json:7: "Pending" (string)`) // find is line 7
}

// importerPatch is a net's patch planting into the importer q's file; its guards spell the exported Pending bare.
const importerPatch = `"patch": "--- a/q/q.go\n+++ b/q/q.go\n@@ -1 +1 @@\n-package q\n+package q // planted\n"`

func TestRenamedLeftInNetPlantingImporterFileRefused(t *testing.T) {
	t.Parallel()
	net := []string{`"id": "N1"`, importerPatch, `"pkg": "q"`, `"guards": "Pending is called once"`}
	w := pendingSetWorld(map[string]string{netsFile: netsJSON(net)})
	expectRefused(t, w, `leftover gate/nets.json:7: "Pending" (string)`)
	net[3] = `"guards": "Waiting is called once"`
	w.changed[netsFile] = netsJSON(net)
	expectRefused(t, w)
}

func TestRenamedNetPlantingNonReferencingFileEqual(t *testing.T) {
	t.Parallel()
	patch := strings.ReplaceAll(importerPatch, "q/q.go", "r/r.go")
	net := []string{`"id": "N1"`, patch, `"pkg": "r"`, `"guards": "Pending is called once"`}
	expectRefused(t, pendingSetWorld(map[string]string{netsFile: netsJSON(net)}))
	net[1] = importerPatch // the same net planting into the referencing file
	expectRefused(t, pendingSetWorld(map[string]string{netsFile: netsJSON(net)}),
		`leftover gate/nets.json:7: "Pending" (string)`)
}

func TestRenamedLeftInDriverNamingPackageFileRefused(t *testing.T) {
	t.Parallel()
	const byPath, byImport = "gate/proofs/drivers/test_p.py", "gate/proofs/drivers/sub/test_import.py"
	w := pendingSetWorld(map[string]string{
		byPath:   "TARGET = \"p/p.go\"\nPLANT = \"return Pending()\"\n",
		byImport: "PKG = 'example.com/m/p'\nNAME = 'Pending'\n",
	})
	expectRefused(t, w, `leftover gate/proofs/drivers/sub/test_import.py:2: "Pending" (string)`,
		`leftover gate/proofs/drivers/test_p.py:2: "Pending" (string)`)
	w.changed[byPath] = "TARGET = \"p/p.go\"\nPLANT = \"return Waiting()\"\n"
	w.changed[byImport] = "PKG = 'example.com/m/p'\nNAME = 'Waiting'\n"
	expectRefused(t, w)
}

func TestRenamedDriverNamingNoPackageFileEqual(t *testing.T) {
	t.Parallel()
	const driver = "gate/proofs/drivers/test_r.py"
	w := pendingSetWorld(map[string]string{driver: "TARGET = \"r/r.go\"\nPKG = \"example.com/m/pp\"\nPLANT = \"Pending\"\n"})
	expectRefused(t, w)
	const outside = "gate/tools/test_p.py" // names the package's file, but is no driver
	expectRefused(t, pendingSetWorld(map[string]string{outside: "TARGET = \"p/p.go\"\nPLANT = \"Pending\"\n"}))
}

func TestRenamedLeftInCouplingFileRefused(t *testing.T) {
	t.Parallel()
	const coupling = "gate/couplings.yaml"
	w := pendingSetWorld(map[string]string{coupling: "row: Pending  # the object's spelling\n"},
		`"scan": ["`+coupling+`"]`)
	expectRefused(t, w, `leftover gate/couplings.yaml:1: "Pending" (string)`)
}

func TestRenamedCouplingFileUpdatedEqual(t *testing.T) {
	t.Parallel()
	const coupling = "gate/couplings.yaml"
	w := pendingSetWorld(map[string]string{coupling: "row: Pending\n"}, `"scan": ["`+coupling+`"]`)
	w.changed[coupling] = "row: Waiting\n"
	expectRefused(t, w)
	w = pendingSetWorld(map[string]string{coupling: "row: Pending\n"}) // not a coupling: outside the fixed set
	expectRefused(t, w)
}

func TestRenamedLocalFixedSetIsItsFile(t *testing.T) {
	t.Parallel()
	w := fixedSetWorld{
		goBefore: []string{
			"p/p.go", "package p\n\nfunc Run() int {\n\tpending := 1\n\treturn pending\n}\n",
			"p/q.go", "package p\n\nconst label = \"pending\"\n",
			"r/r.go", "package r\n\nvar pending = 2\n",
		},
		otherBefore: map[string]string{"gate/couplings.yaml": "row: pending\n"},
		changed: map[string]string{
			"p/p.go": "package p\n\nfunc Run() int {\n\twaiting := 1\n\treturn waiting\n}\n\nconst x = \"pending\"\n",
		},
		mapJSON: `{"schema": 1, "commit": "refactor: rename", "scan": ["gate/couplings.yaml"],
			"go": [{"pkg": "example.com/m/p", "object": "Run#pending", "to": "waiting"}]}`,
	}
	// the declaring package's other file p/q.go is outside a local's fixed set; its own file and scan are inside
	expectRefused(t, w, `leftover gate/couplings.yaml:1: "pending" (string)`, `leftover p/p.go:8: "pending" (string)`)
}

// fenceRules is a tools/importcheck/rules.json fencing e's use of p to the prefix Expr, and its tests' to Table.
const fenceRules = `{"schema": 1, "module": "example.com/m", "imports": {}, "external": {},
	"fences": {"e": {"p": ["Expr"]}, "": {"r": ["Run"]}}, "test_imports": {}, "test_fences": {"e": {"p": ["Table"]}}}`

// fenceRefusalsFor resolves the map against p (ExprKind, Pending, TableOf and the method Kind.Name) and returns
// fenceRefusals' lines.
func fenceRefusalsFor(t *testing.T, mapJSON, rules string) []string {
	t.Helper()
	fset := token.NewFileSet()
	src := "package p\n\ntype ExprKind int\n\nfunc (ExprKind) Name() string { return \"\" }\n\n" +
		"var Pending, TableOf = 1, 2\n"
	bc, err := checkSide(module(t, fset, "p/p.go", src), fset)
	if err != nil {
		t.Fatalf("checkSide: %v", err)
	}
	m, err := loadMap("fence.json", []byte(mapJSON))
	if err != nil {
		t.Fatalf("loadMap: %v", err)
	}
	targets, refused := bc.resolveTargets(m)
	if len(refused) > 0 {
		t.Fatalf("resolve: %q", refused)
	}
	return fenceRefusals(m, targets, []byte(rules), modulePath)
}

func TestRenamedGainsFencePrefixRefused(t *testing.T) {
	t.Parallel()
	mapJSON := `{"schema": 1, "commit": "refactor: rename", "go": [
		{"pkg": "example.com/m/p", "object": "Pending", "to": "ExprPending"},
		{"pkg": "example.com/m/p", "object": "ExprKind", "to": "Kind"},
		{"pkg": "example.com/m/p", "object": "TableOf", "to": "RowsOf"}]}`
	want := []string{
		`go[0]: Pending → ExprPending crosses the import fence e → p prefix "Expr"`,
		`go[1]: ExprKind → Kind crosses the import fence e → p prefix "Expr"`,
		`go[2]: TableOf → RowsOf crosses the import fence e → p prefix "Table"`,
	}
	if got := fenceRefusalsFor(t, mapJSON, fenceRules); !slices.Equal(got, want) {
		t.Errorf("refusals: got %q, want %q", got, want)
	}
	want = []string{`tools/importcheck/rules.json does not decode: `}
	if got := fenceRefusalsFor(t, mapJSON, `{"fences": `); len(got) != 1 || !strings.HasPrefix(got[0], want[0]) {
		t.Errorf("undecodable rules: got %q, want one line starting %q", got, want[0])
	}
}

func TestRenamedFenceUntouchedEqual(t *testing.T) {
	t.Parallel()
	mapJSON := `{"schema": 1, "commit": "refactor: rename", "go": [
		{"pkg": "example.com/m/p", "object": "ExprKind", "to": "ExprSort"},
		{"pkg": "example.com/m/p", "object": "ExprKind.Name", "to": "Label"},
		{"pkg": "example.com/m/p", "object": "Pending", "to": "Waiting"}]}`
	if got := fenceRefusalsFor(t, mapJSON, fenceRules); len(got) != 0 {
		t.Errorf("refusals: got %q, want none", got)
	}
}
