package main

import (
	"go/token"
	"regexp"
	"slices"
	"testing"
)

const (
	pkgQ           = "example.com/m/q"
	modelPkg       = "example.com/m/internal/model"
	parserPkg      = "example.com/m/internal/parser"
	pendingPackage = "package q\n\ntype T struct{ Pending string }\n"
)

// renamesOf is a map of go[] entries: package, object, to triples.
func renamesOf(triples ...string) *renameMap {
	m := &renameMap{}
	for i := 0; i < len(triples); i += 3 {
		pkg, object := triples[i], triples[i+1]
		m.goNames = append(m.goNames, goRename{pkg: pkg, object: object, path: parseObjectPath(object), to: triples[i+2]})
	}
	return m
}

// respelled returns the path, source pairs with every whole word old spelled new in each source (old, new pairs).
func respelled(sources []string, oldNew ...string) []string {
	after := slices.Clone(sources)
	for i := 1; i < len(after); i += 2 {
		for k := 0; k < len(oldNew); k += 2 {
			after[i] = regexp.MustCompile(`\b`+oldNew[k]+`\b`).ReplaceAllString(after[i], oldNew[k+1])
		}
	}
	return after
}

// wantCompareAndScanEqual runs compareRenamed's core and the leftover scan over the two sides under m: nothing
// refused, nothing differing (exit 0).
func wantCompareAndScanEqual(t *testing.T, m *renameMap, before, after []string) {
	t.Helper()
	fset := token.NewFileSet()
	b, a := module(t, fset, before...), module(t, fset, after...)
	v, sides, err := compareRenamedSides(b, a, m, fset)
	if err != nil {
		t.Fatalf("compareRenamedSides: %v", err)
	}
	if renamedExit(v) != 0 {
		t.Fatalf("compare: exit %d, refused %q, differ %q; want exit 0", renamedExit(v), v.refused, v.differ)
	}
	if v.renamed != len(m.goNames) {
		t.Errorf("compare: %d objects renamed, want %d", v.renamed, len(m.goNames))
	}
	if scan := scanAfterSide(sides.before, b, a, m, sides.targets); len(scan.refused) != 0 {
		t.Errorf("scan: refused %q, want nothing", scan.refused)
	}
}

// wantPendingRefused renames q.T.Pending to Waiting in every source and expects exit 2 with the lines.
func wantPendingRefused(t *testing.T, sources []string, lines ...string) {
	t.Helper()
	wantMapVerdict(t, renamesOf(pkgQ, "T.Pending", "Waiting"), sources, respelled(sources, "Pending", "Waiting"), 2, lines...)
}

// wantPendingEqual is wantPendingRefused's green twin: the same rename is equal, the leftover scan included.
func wantPendingEqual(t *testing.T, sources ...string) {
	t.Helper()
	wantCompareAndScanEqual(t, renamesOf(pkgQ, "T.Pending", "Waiting"), sources, respelled(sources, "Pending", "Waiting"))
}

const (
	pendingUntagged = "go[0]: example.com/m/q.T.Pending is an untagged field of example.com/m/q.T, which " +
		"example.com/m/p (imports encoding/json) references; a rename can change encoded keys"
	jsonImports = "package p\n\nimport (\n\t\"encoding/json\"\n\n\t\"example.com/m/q\"\n)\n\n"
	fmtImports  = "package p\n\nimport (\n\t\"fmt\"\n\n\t\"example.com/m/q\"\n)\n\n"
)

func TestRenamedJSONFieldThroughStdlibContainerRefused(t *testing.T) {
	t.Parallel()
	wantPendingRefused(t, []string{"q/q.go", pendingPackage, "p/p.go", "package p\n\nimport (\n\t\"container/list\"\n" +
		"\t\"encoding/json\"\n\n\t\"example.com/m/q\"\n)\n\nfunc Dump(t q.T) ([]byte, error) {\n\tbox := list.New()\n" +
		"\tbox.PushBack(t)\n\treturn json.Marshal(box.Front().Value)\n}\n"}, pendingUntagged)
}

func TestRenamedJSONFieldInSliceElementRefused(t *testing.T) {
	t.Parallel()
	wantPendingRefused(t, []string{"q/q.go", pendingPackage, "p/p.go", jsonImports +
		"func Dump(rows []q.T) ([]byte, error) { return json.Marshal(rows) }\n"}, pendingUntagged)
}

func TestRenamedFieldTypeReferencedInJSONUnitRefused(t *testing.T) {
	t.Parallel()
	wantPendingRefused(t, []string{"q/q.go", pendingPackage, "p/p.go", jsonImports +
		"func Valid(b []byte) bool { return json.Valid(b) }\n\nfunc Size(t q.T) int { return len(t.Pending) }\n"},
		pendingUntagged)
}

func TestRenamedJSONFieldThroughAnyRefused(t *testing.T) {
	t.Parallel()
	wantPendingRefused(t, []string{"q/q.go", pendingPackage, "p/p.go", jsonImports +
		"func encode(v any) ([]byte, error) { return json.Marshal(v) }\n\n" +
		"func Dump() ([]byte, error) { return encode(q.T{}) }\n"}, pendingUntagged)
}

func TestRenamedUntaggedJSONFieldRefused(t *testing.T) {
	t.Parallel()
	wantPendingRefused(t, []string{"q/q.go", pendingPackage, "p/p.go", jsonImports +
		"func Load(b []byte) error {\n\tvar t q.T\n\treturn json.Unmarshal(b, &t)\n}\n"}, pendingUntagged)
}

func TestRenamedEmbeddedInterfaceFieldReachedByJSONRefused(t *testing.T) {
	t.Parallel()
	const untagged = " is an untagged field of example.com/m/q.T, which example.com/m/p (imports encoding/json) " +
		"references; a rename can change encoded keys"
	sources := []string{
		"q/q.go", "package q\n\ntype Shape interface{ Area() int }\n\ntype T struct{ Shape }\n",
		"p/p.go", jsonImports + "func Dump(t q.T) ([]byte, error) { return json.Marshal(t) }\n",
	}
	wantMapVerdict(t, renamesOf(pkgQ, "Shape", "Figure", pkgQ, "T.Shape", "Figure"), sources,
		respelled(sources, "Shape", "Figure"), 2,
		"go[0]: example.com/m/q.Shape"+untagged, "go[1]: example.com/m/q.T.Shape"+untagged)
}

func TestRenamedFmtPlusVFieldRefused(t *testing.T) {
	t.Parallel()
	wantPendingRefused(t, []string{"q/q.go", pendingPackage, "p/p.go", fmtImports +
		"func Show(t q.T) string { return fmt.Sprintf(\"%+v\", t) }\n"},
		"go[0]: example.com/m/q.T.Pending is read by name by fmt (p/p.go:9)")
}

func TestRenamedFieldPrintedInProductionPlusVRefused(t *testing.T) {
	t.Parallel()
	wantPendingRefused(t, []string{"q/q.go", pendingPackage, "p/p.go", fmtImports +
		"func Fault(t *q.T) error {\n\treturn fmt.Errorf(\"bad row: %+v\", t)\n}\n"},
		"go[0]: example.com/m/q.T.Pending is read by name by fmt (p/p.go:10)")
}

func TestRenamedOtherReflectImportRefused(t *testing.T) {
	t.Parallel()
	sources := []string{"q/q.go", "package q\n\ntype Pending struct{ N int }\n", "p/p.go", "package p\n\nimport (\n" +
		"\t\"reflect\"\n\n\t\"example.com/m/q\"\n)\n\nfunc Kind(t q.Pending) reflect.Kind { return reflect.TypeOf(t).Kind() }\n"}
	wantMapVerdict(t, renamesOf(pkgQ, "Pending", "Waiting"), sources, respelled(sources, "Pending", "Waiting"), 2,
		"go[0]: example.com/m/q.Pending is read by name by reflect (p/p.go:4)")
}

// canonicalEncoder is internal/model's canonical.go: a reflect walker, one of the reflective consumers that read
// field names at run time.
const canonicalEncoder = "package model\n\nimport \"reflect\"\n\nfunc fields(v any) int { return reflect.TypeOf(v).NumField() }\n"

func TestRenamedCanonicalEncoderFieldRefused(t *testing.T) {
	t.Parallel()
	sources := []string{
		"internal/model/canonical.go", canonicalEncoder,
		"internal/model/model.go", "package model\n\ntype App struct{ Rules []*Rule }\n\ntype Rule struct{ Pending int64 }\n",
	}
	wantMapVerdict(t, renamesOf(modelPkg, "Rule.Pending", "Waiting"), sources, respelled(sources, "Pending", "Waiting"), 2,
		"go[0]: example.com/m/internal/model.Rule.Pending is read by name by the canonical encoder "+
			"(internal/model/canonical.go)")
}

// taggedPackage is pendingPackage with a json name tag on the field.
const taggedPackage = "package q\n\ntype T struct {\n\tPending string `json:\"pending\"`\n}\n"

func TestRenamedTaggedJSONFieldEqual(t *testing.T) {
	t.Parallel()
	wantPendingEqual(t, "q/q.go", taggedPackage, "p/p.go", jsonImports+
		"func Load(b []byte) error {\n\tvar t q.T\n\treturn json.Unmarshal(b, &t)\n}\n")
}

func TestRenamedJSONTaggedFieldEqual(t *testing.T) {
	t.Parallel()
	wantPendingEqual(t, "q/q.go", taggedPackage, "p/p.go", jsonImports+
		"func Dump(rows []q.T) ([]byte, error) { return json.Marshal(rows) }\n")
}

func TestRenamedJSONOnlyInTestUnitEqual(t *testing.T) {
	t.Parallel()
	wantPendingEqual(t, "q/q.go", pendingPackage,
		"p/p.go", "package p\n\nimport \"example.com/m/q\"\n\nfunc Size(t q.T) int { return len(t.Pending) }\n",
		"p/p_test.go", "package p\n\nimport (\n\t\"encoding/json\"\n\t\"testing\"\n\n\t\"example.com/m/q\"\n)\n\n"+
			"func TestDump(t *testing.T) { _, _ = json.Marshal(q.T{}) }\n")
}

func TestRenamedFmtPlusVOtherTypeEqual(t *testing.T) {
	t.Parallel()
	wantPendingEqual(t, "q/q.go", pendingPackage+"\ntype U struct{ Count int }\n", "p/p.go", fmtImports+
		"func Show(t q.T, u q.U) string { return fmt.Sprintf(\"%s %+v\", t.Pending, u) }\n")
}

func TestRenamedFieldPrintedInTestErrorfEqual(t *testing.T) {
	t.Parallel()
	wantPendingEqual(t, "q/q.go", pendingPackage,
		"p/p.go", "package p\n\nimport \"example.com/m/q\"\n\nfunc Make() q.T { return q.T{Pending: \"a\"} }\n",
		"p/p_test.go", "package p\n\nimport \"testing\"\n\nfunc TestMake(t *testing.T) { t.Errorf(\"%+v\", Make()) }\n")
}

func TestRenamedReflectListedConsumerEqual(t *testing.T) {
	t.Parallel()
	// the listed consumer's file refers to q.Pending, a type no model.App field reaches
	sources := []string{
		"q/q.go", "package q\n\ntype Pending struct{ N int }\n",
		"internal/model/canonical.go", "package model\n\nimport (\n\t\"reflect\"\n\n\t\"example.com/m/q\"\n)\n\n" +
			"func Kind(t q.Pending) reflect.Kind { return reflect.TypeOf(t).Kind() }\n",
	}
	wantCompareAndScanEqual(t, renamesOf(pkgQ, "Pending", "Waiting"), sources, respelled(sources, "Pending", "Waiting"))
}

func TestRenamedReflectNameInFailureTextEqual(t *testing.T) {
	t.Parallel()
	wantPendingEqual(t, "q/q.go", pendingPackage,
		"p/p.go", "package p\n\nimport \"example.com/m/q\"\n\nfunc Make() q.T { return q.T{Pending: \"a\"} }\n",
		"p/p_test.go", "package p\n\nimport (\n\t\"reflect\"\n\t\"testing\"\n\n\t\"example.com/m/q\"\n)\n\n"+
			"func TestFields(t *testing.T) { t.Errorf(\"field %s\", reflect.TypeOf(q.T{}).Field(0).Name) }\n")
}

func TestRenamedGrammarTypeWithKeyEqual(t *testing.T) {
	t.Parallel()
	const keys = "package parser\n\nvar productionWords = map[string]string{\"PosElem\": \"a thing\"}\n\n" +
		"func expects(production string) string { return productionWords[production] }\n\nvar Word = expects(\"PosElem\")\n"
	sources := []string{
		"internal/parser/grammar.go", "package parser\n\ntype PosElem struct {\n\tX string `parser:\"@Ident\"`\n}\n",
		"internal/parser/rulewords.go", keys,
	}
	m := renamesOf(parserPkg, "PosElem", "PositiveElem")
	for _, line := range []int{3, 7} {
		m.literals = append(m.literals, literalEdit{file: "internal/parser/rulewords.go", line: line,
			from: "\"PosElem\"", to: "\"PositiveElem\""})
	}
	wantCompareAndScanEqual(t, m, sources, respelled(sources, "PosElem", "PositiveElem"))
}
