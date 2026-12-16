package main

import (
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"go/importer"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// fixtureImports returns the standard-library packages this package's fixtures import. A fixture importing one that
// is not here fails its type check with exportImporter's "no export data for <path>", which names this list.
func fixtureImports() []string {
	return []string{
		"container/list", "embed", "encoding/gob", "encoding/json", "encoding/xml", "errors", "fmt", "go/parser", "image", "io",
		"iter", "log", "log/slog", "os/exec", "reflect", "runtime/pprof", "strings", "testing", "text/template", "time",
		"go.uber.org/goleak",
	}
}

// exportListings counts the runs of listFixtureExports.
var exportListings atomic.Int32

// fixtureExports is the export-data file of each package of fixtureImports and of every package they import, keyed by
// import path. It is listed on the first call and kept for the life of the test binary: the listing starts a go
// command, and the files it names are read-only, so every side of every test reads the one map.
var fixtureExports = sync.OnceValues(listFixtureExports)

// listFixtureExports runs go list -export -deps -json over fixtureImports under the Go environment goListEntries
// sets, so the files are the ones the adapter's importer reads for the same packages. A failure is "go list
// -export: <its first stderr line>".
func listFixtureExports() (map[string]string, error) {
	exportListings.Add(1)
	args := append([]string{"list", "-export", "-deps", "-json=ImportPath,Export"}, fixtureImports()...)
	cmd := exec.Command("go", args...)
	cmd.Env = append(cmd.Environ(), "GOTOOLCHAIN=local", "GOENV=off", "GOFLAGS=", "GOWORK=off", "CGO_ENABLED=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if err != nil {
		first, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
		return nil, fmt.Errorf("go list -export: %s", cmp.Or(first, err.Error()))
	}
	exports := map[string]string{}
	dec := jsontext.NewDecoder(bytes.NewReader(stdout))
	for {
		var e goListPackage
		if err := json.UnmarshalDecode(dec, &e); err != nil {
			if errors.Is(err, io.EOF) {
				return exports, nil
			}
			return nil, fmt.Errorf("go list -export: %w", err)
		}
		exports[e.ImportPath] = e.Export
	}
}

// exportImporter returns a side's external importer as the adapter builds it: a gc importer whose positions are in
// fset, reading the export data fixtureExports names. Each call makes a new importer, so no package object and no
// position is shared between two file sets; only the map of file names is. The listing runs when an import is first
// asked for, so a side whose units import module packages alone starts no go command.
func exportImporter(fset *token.FileSet) types.Importer {
	return importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		exports, err := fixtureExports()
		if err != nil {
			return nil, err
		}
		if exports[path] == "" {
			return nil, fmt.Errorf("no export data for %s: add it to fixtureImports", path)
		}
		return os.Open(exports[path])
	})
}

// printlnSide is a one-file side of package p whose function F calls fmt.Println.
func printlnSide(t *testing.T, fset *token.FileSet) side {
	t.Helper()
	return module(t, fset, "p/a.go", "package p\n\nimport \"fmt\"\n\nfunc F() { fmt.Println() }\n")
}

// printlnObject type-checks printlnSide on fset and returns the checked side with the object its Println names.
func printlnObject(t *testing.T, fset *token.FileSet) (*typeCheckedSide, types.Object) {
	t.Helper()
	c, err := checkSide(printlnSide(t, fset), fset)
	if err != nil {
		t.Fatalf("checkSide: %v", err)
	}
	objs := idents(t, c, c.units[0], "Println")
	if len(objs) != 1 {
		t.Fatalf("Println: %d identifiers, want 1", len(objs))
	}
	return c, objs[0]
}

func TestFixtureExportsListedOncePerTestBinary(t *testing.T) {
	t.Parallel()
	// Three sides, each on its own file set with its own importer, each importing fmt: every one resolves
	// fmt.Println, so each importer read the listing, and the listing ran once for all of them and for every other
	// test of the binary.
	for i := range 3 {
		c, obj := printlnObject(t, token.NewFileSet())
		if id := c.objectID(obj); id != "fmt.Println" {
			t.Fatalf("side %d: Println's id %q, want %q", i, id, "fmt.Println")
		}
	}
	if n := exportListings.Load(); n != 1 {
		t.Fatalf("go list -export ran %d times, want 1", n)
	}
}

func TestModuleSideImportsFromExportDataOnItsOwnFileSet(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	c, obj := printlnObject(t, fset)
	// The imported object's position is in the side's file set and in none of the side's files, so objectID names
	// it by its package and not as a module object.
	pos := fset.Position(obj.Pos())
	if !pos.IsValid() || fset.File(obj.Pos()) == nil {
		t.Fatalf("fmt.Println's position %v is not in the side's file set", pos)
	}
	if c.files[pos.Filename] != nil {
		t.Fatalf("fmt.Println's position %v is in a file of the side", pos)
	}
	if id := c.objectID(obj); id != "fmt.Println" {
		t.Errorf("Println's id %q, want %q", id, "fmt.Println")
	}
	// A second side on another file set holds its own fmt.Println: neither the package nor the object is shared.
	if _, other := printlnObject(t, token.NewFileSet()); other == obj || other.Pkg() == obj.Pkg() {
		t.Errorf("two sides share fmt.Println (%p, %p) or its package", other, obj)
	}
	// A package the listing does not name is refused by the importer's lookup, naming the list to add it to.
	_, err := printlnSide(t, fset).external.Import("example.invalid/absent")
	const want = "no export data for example.invalid/absent: add it to fixtureImports"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("importing a package outside the listing: got %v, want an error containing %q", err, want)
	}
}

func TestFixtureImportsAllHaveExportData(t *testing.T) {
	t.Parallel()
	im := exportImporter(token.NewFileSet())
	for _, p := range fixtureImports() {
		pkg, err := im.Import(p)
		if err != nil {
			t.Errorf("import %s: %v", p, err)
			continue
		}
		if pkg.Path() != p || !pkg.Complete() {
			t.Errorf("import %s: got package %s, complete %v", p, pkg.Path(), pkg.Complete())
		}
	}
}
