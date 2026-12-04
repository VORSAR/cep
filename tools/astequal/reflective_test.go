package main

import (
	"slices"
	"testing"
)

const reflectiveJSONKeyLine = "is an untagged field of example.com/m/q.T, which example.com/m/p (imports encoding/json) " +
	"references; a rename can change encoded keys"

// wantReflectiveRefusals type-checks the module, resolves the go[] pairs and checks reflectiveRefusals' lines, in
// order; each expected line is written by hand from the reflective-consumer rule and its refusal texts.
func wantReflectiveRefusals(t *testing.T, sources, entries []string, want ...string) {
	t.Helper()
	wantReflectiveRefusalsFor(t, sources, goMap(entries...), want...)
}

// wantReflectiveRefusalsFor is wantReflectiveRefusals for a map built by the caller (an entry's to set by hand).
func wantReflectiveRefusalsFor(t *testing.T, sources []string, m *renameMap, want ...string) {
	t.Helper()
	c := checkedModule(t, sources...)
	targets, refused := c.resolveTargets(m)
	if len(refused) != 0 {
		t.Fatalf("resolve refused %q", refused)
	}
	if got := reflectiveRefusals(c, modulePath, m, targets); !slices.Equal(got, want) {
		t.Errorf("reflectiveRefusals:\n got %q\nwant %q", got, want)
	}
}

// reflectiveQType is package q's T with one untagged exported field Name.
const reflectiveQType = "package q\n\ntype T struct{ Name string }\n"

func TestReflectiveJSONFieldThroughStdlibContainerRefused(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveQType,
		"p/p.go", "package p\n\nimport (\n\t\"container/list\"\n\t\"encoding/json\"\n\n\t\"example.com/m/q\"\n)\n\n" +
			"func Dump(t q.T) ([]byte, error) {\n\tbox := list.New()\n\tbox.PushBack(t)\n\treturn json.Marshal(box.Front().Value)\n}\n",
	}, []string{"example.com/m/q", "T.Name"}, "go[0]: example.com/m/q.T.Name "+reflectiveJSONKeyLine)
}

func TestReflectiveJSONFieldInSliceElementRefused(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveQType + "\ntype Row struct{ Cells map[string][]*T }\n",
		"p/p.go", "package p\n\nimport (\n\t\"encoding/json\"\n\n\t\"example.com/m/q\"\n)\n\n" +
			"func Dump(rows []q.Row) ([]byte, error) { return json.Marshal(rows) }\n",
	}, []string{"example.com/m/q", "T.Name"}, "go[0]: example.com/m/q.T.Name "+reflectiveJSONKeyLine)
}

func TestReflectiveFieldTypeReferencedInJSONUnitRefused(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveQType,
		"p/p.go", "package p\n\nimport (\n\t\"encoding/json\"\n\n\t\"example.com/m/q\"\n)\n\n" +
			"func Valid(b []byte) bool { return json.Valid(b) }\n\nfunc Size(t q.T) int { return len(t.Name) }\n",
	}, []string{"example.com/m/q", "T.Name"}, "go[0]: example.com/m/q.T.Name "+reflectiveJSONKeyLine)
}

func TestReflectiveJSONFieldThroughAnyRefused(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveQType,
		"p/p.go", "package p\n\nimport (\n\t\"encoding/json\"\n\n\t\"example.com/m/q\"\n)\n\n" +
			"func encode(v any) ([]byte, error) { return json.Marshal(v) }\n\n" +
			"func Dump() ([]byte, error) { return encode(q.T{}) }\n",
	}, []string{"example.com/m/q", "T.Name"}, "go[0]: example.com/m/q.T.Name "+reflectiveJSONKeyLine)
}

func TestReflectiveEmbeddedInterfaceFieldReachedByJSONRefused(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", "package q\n\ntype Shape interface{ Area() int }\n\ntype T struct {\n\tShape\n\tName string `json:\"name\"`\n}\n",
		"p/p.go", "package p\n\nimport (\n\t\"encoding/json\"\n\n\t\"example.com/m/q\"\n)\n\n" +
			"func Dump(t q.T) ([]byte, error) { return json.Marshal(t) }\n",
	}, []string{"example.com/m/q", "Shape", "example.com/m/q", "T.Shape", "example.com/m/q", "T.Name"},
		"go[0]: example.com/m/q.Shape "+reflectiveJSONKeyLine,
		"go[1]: example.com/m/q.T.Shape "+reflectiveJSONKeyLine)
}

func TestReflectiveJSONTaggedFieldAllowed(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", "package q\n\ntype T struct {\n\tName string `json:\"name\"`\n\tSkip string `json:\"-\"`\n\tsecret string\n}\n\n" +
			"func (t T) Secret() string { return t.secret }\n",
		"p/p.go", "package p\n\nimport (\n\t\"encoding/json\"\n\n\t\"example.com/m/q\"\n)\n\n" +
			"func Dump(t q.T) ([]byte, error) { return json.Marshal(t) }\n",
	}, []string{"example.com/m/q", "T.Name", "example.com/m/q", "T.Skip", "example.com/m/q", "T.secret"})
}

func TestReflectiveJSONOnlyInTestUnitAllowed(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveQType,
		"p/p.go", "package p\n\nimport \"example.com/m/q\"\n\nfunc Size(t q.T) int { return len(t.Name) }\n",
		"p/p_test.go", "package p\n\nimport (\n\t\"encoding/json\"\n\t\"testing\"\n\n\t\"example.com/m/q\"\n)\n\n" +
			"func TestDump(t *testing.T) { _, _ = json.Marshal(q.T{}) }\n",
	}, []string{"example.com/m/q", "T.Name"})
}

func TestReflectiveUntaggedForOneOfTwoEncodingsRefused(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", "package q\n\ntype T struct {\n\tName string `json:\"name\"`\n}\n",
		"p/p.go", "package p\n\nimport (\n\t\"encoding/json\"\n\t\"encoding/xml\"\n\n\t\"example.com/m/q\"\n)\n\n" +
			"func Dump(t q.T) ([]byte, error) {\n\t_, _ = json.Marshal(t)\n\treturn xml.Marshal(t)\n}\n",
	}, []string{"example.com/m/q", "T.Name"}, "go[0]: example.com/m/q.T.Name is an untagged field of example.com/m/q.T, "+
		"which example.com/m/p (imports encoding/xml) references; a rename can change encoded keys")
}

// reflectiveFmtImports is package p's header importing fmt and q; its first declaration is on line 9.
const reflectiveFmtImports = "package p\n\nimport (\n\t\"fmt\"\n\n\t\"example.com/m/q\"\n)\n\n"

func TestReflectiveFmtPlusVFieldRefused(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveQType,
		"p/p.go", reflectiveFmtImports + "func Show(t q.T) string { return fmt.Sprintf(\"%+v\", t) }\n",
	}, []string{"example.com/m/q", "T.Name", "example.com/m/q", "T"},
		"go[0]: example.com/m/q.T.Name is read by name by fmt (p/p.go:9)")
}

func TestReflectiveFieldPrintedInProductionPlusVRefused(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveQType + "\ntype Row struct{ Cells map[string][]*T }\n",
		"p/p.go", reflectiveFmtImports + "func Check(rows []*q.Row) error {\n" +
			"\treturn fmt.Errorf(\"%[2]d bad rows: %#[1]v\",\n\t\trows, len(rows))\n}\n",
	}, []string{"example.com/m/q", "T.Name", "example.com/m/q", "Row.Cells", "example.com/m/q", "Row"},
		"go[0]: example.com/m/q.T.Name is read by name by fmt (p/p.go:11)",
		"go[1]: example.com/m/q.Row.Cells is read by name by fmt (p/p.go:11)",
		"go[2]: example.com/m/q.Row is read by name by fmt (p/p.go:11)")
}

func TestReflectiveFmtTypeNameVerbRefused(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveQType,
		"p/p.go", reflectiveFmtImports + "func Show(t *q.T) { fmt.Printf(\"%5.2f %T\\n\", 1.0, t) }\n",
	}, []string{"example.com/m/q", "T", "example.com/m/q", "T.Name"},
		"go[0]: example.com/m/q.T is read by name by fmt (p/p.go:9)")
}

func TestReflectiveNonConstantFormatRefused(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveQType,
		"p/p.go", reflectiveFmtImports + "func Show(format string, t q.T) string { return fmt.Sprintf(format, t) }\n",
	}, []string{"example.com/m/q", "T.Name", "example.com/m/q", "T"},
		"go[0]: example.com/m/q.T.Name is read by name by fmt (p/p.go:9)",
		"go[1]: example.com/m/q.T is read by name by fmt (p/p.go:9)")
}

func TestReflectiveFmtInterfaceArgumentRefused(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveQType,
		"p/p.go", reflectiveFmtImports + "func show(v any) string { return fmt.Sprintf(\"%+v\", v) }\n\n" +
			"func Show() string { return show(q.T{}) }\n",
	}, []string{"example.com/m/q", "T.Name"}, "go[0]: example.com/m/q.T.Name is read by name by fmt (p/p.go:9)")
}

func TestReflectiveFmtPlusVOtherTypeAllowed(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveQType + "\ntype U struct{ Count int }\n",
		"p/p.go", reflectiveFmtImports + "func Show(t q.T, u q.U) string { return fmt.Sprintf(\"%s %+v %%\", t.Name, u) }\n",
	}, []string{"example.com/m/q", "T.Name", "example.com/m/q", "T"})
}

func TestReflectiveFieldPrintedInTestErrorfAllowed(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveQType,
		"p/p.go", "package p\n\nimport \"example.com/m/q\"\n\nfunc Make() q.T { return q.T{Name: \"a\"} }\n",
		"p/p_test.go", "package p\n\nimport \"testing\"\n\n" +
			"func TestMake(t *testing.T) { t.Errorf(\"%+v %#v %T\", Make(), Make(), Make()) }\n",
	}, []string{"example.com/m/q", "T.Name", "example.com/m/q", "T"})
}

func TestReflectiveFieldPrintedInTestHelperSprintfAllowed(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveQType,
		"p/p.go", "package p\n\nimport \"example.com/m/q\"\n\nfunc Make() q.T { return q.T{Name: \"a\"} }\n",
		"p/p_test.go", "package p\n\nimport (\n\t\"fmt\"\n\t\"testing\"\n\n\t\"example.com/m/q\"\n)\n\n" +
			"func describe(v q.T) string { return fmt.Sprintf(\"%+v\", v) }\n\n" +
			"func TestMake(t *testing.T) {\n\tif got := describe(Make()); got == \"\" {\n\t\tt.Fatal(got)\n\t}\n}\n",
		"p/x_test.go", "package p_test\n\nimport (\n\t\"fmt\"\n\n\t\"example.com/m/p\"\n)\n\n" +
			"func Example() { fmt.Printf(\"%#v %T\\n\", p.Make(), p.Make()) }\n",
	}, []string{"example.com/m/q", "T.Name", "example.com/m/q", "T"})
}

func TestReflectivePlainPrintlnAllowed(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveQType,
		"p/p.go", reflectiveFmtImports + "func Show(t q.T) string {\n\tfmt.Println(t)\n\tfmt.Printf(\"%v %s\\n\", t, t.Name)\n" +
			"\treturn fmt.Sprint(t) + fmt.Sprintf(\"%+v\")\n}\n",
	}, []string{"example.com/m/q", "T.Name", "example.com/m/q", "T"})
}

func TestReflectiveOtherReflectImportRefused(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveQType,
		"p/p.go", "package p\n\nimport (\n\t\"reflect\"\n\n\t\"example.com/m/q\"\n)\n\n" +
			"func Kind(t q.T) reflect.Kind { return reflect.TypeOf(t).Kind() }\n",
		"p/tmpl.go", "package p\n\nimport \"text/template\"\n\nvar _ = template.New\n",
	}, []string{"example.com/m/q", "T", "example.com/m/q", "T.Name"},
		"go[0]: example.com/m/q.T is read by name by reflect (p/p.go:4)",
		"go[0]: example.com/m/q.T is read by name by text/template (p/tmpl.go:3)")
}

func TestReflectiveGobUnitGetsBothRows(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveQType,
		"p/p.go", "package p\n\nimport (\n\t\"encoding/gob\"\n\t\"io\"\n\n\t\"example.com/m/q\"\n)\n\n" +
			"func Dump(w io.Writer, t q.T) error { return gob.NewEncoder(w).Encode(t.Name) }\n",
	}, []string{"example.com/m/q", "T.Name"},
		"go[0]: example.com/m/q.T.Name is an untagged field of example.com/m/q.T, which example.com/m/p (imports "+
			"encoding/gob) references; a rename can change encoded keys",
		"go[0]: example.com/m/q.T.Name is read by name by encoding/gob (p/p.go:4)")
}

func TestReflectiveListedConsumerAllowed(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveQType,
		"internal/model/canonical.go", "package model\n\nimport (\n\t\"reflect\"\n\n\t\"example.com/m/q\"\n)\n\n" +
			"func Kind(t q.T) reflect.Kind { return reflect.TypeOf(t).Kind() }\n",
		"p/p_test.go", "package p\n\nimport (\n\t\"reflect\"\n\t\"testing\"\n\n\t\"example.com/m/q\"\n)\n\n" +
			"func TestKind(t *testing.T) { _ = reflect.TypeOf(q.T{}) }\n",
	}, []string{"example.com/m/q", "T"})
}

// reflectiveModelPkg is the canonical encoder's package in module example.com/m.
const reflectiveModelPkg = "example.com/m/internal/model"

func TestReflectiveCanonicalEncoderFieldRefused(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"internal/model/model.go", "package model\n\ntype App struct {\n\tName  string\n\tRules []*Rule\n}\n\n" +
			"type Rule struct{ Steps map[string]Step }\n\ntype Step struct{ Within int64 }\n",
	}, []string{reflectiveModelPkg, "App.Name", reflectiveModelPkg, "Step.Within", reflectiveModelPkg, "Step"},
		"go[0]: example.com/m/internal/model.App.Name is read by name by the canonical encoder (internal/model/canonical.go)",
		"go[1]: example.com/m/internal/model.Step.Within is read by name by the canonical encoder "+
			"(internal/model/canonical.go)")
}

func TestReflectiveFieldNotReachableFromAppAllowed(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"internal/model/model.go", "package model\n\ntype App struct{ Name string }\n\ntype Other struct{ Count int }\n",
	}, []string{reflectiveModelPkg, "Other.Count", reflectiveModelPkg, "App"})
}

// reflectiveGrammar is package parser with the grammar type Rule (a field carries a parser tag) and the plain type
// Helper.
const reflectiveGrammar = "package parser\n\ntype Position struct{ Line int }\n\ntype Rule struct {\n\tPos  Position\n" +
	"\tName string `parser:\"@Ident\"`\n\tAt   Position\n}\n\ntype Helper struct{ Pos Position }\n"

func TestReflectiveParticiplePosFieldRefused(t *testing.T) {
	t.Parallel()
	const parserPkg = "example.com/m/internal/parser"
	m := goMap(parserPkg, "Rule.Pos", parserPkg, "Rule.At")
	m.goNames[1].to = "EndPos"
	wantReflectiveRefusalsFor(t, []string{"internal/parser/grammar.go", reflectiveGrammar}, m,
		"go[0]: example.com/m/internal/parser.Rule.Pos is read by name by participle",
		"go[1]: example.com/m/internal/parser.Rule.At is read by name by participle")
}

func TestReflectiveParticipleOtherFieldAllowed(t *testing.T) {
	t.Parallel()
	const parserPkg = "example.com/m/internal/parser"
	m := goMap(parserPkg, "Rule.Name", parserPkg, "Helper.Pos", parserPkg, "Rule.At")
	m.goNames[2].to = "Start"
	wantReflectiveRefusalsFor(t, []string{"internal/parser/grammar.go", reflectiveGrammar}, m)
}

// reflectiveNodeTypes is package q with the interface Node, its implementer *Ident (whose field At is a Span), and
// the methodless State, which no Node can hold.
const reflectiveNodeTypes = "package q\n\ntype Node interface{ Pos() int }\n\ntype Span struct{ Start int }\n\n" +
	"type Ident struct {\n\tName string\n\tAt   Span\n}\n\nfunc (i *Ident) Pos() int { return i.At.Start }\n\n" +
	"type State struct{ Count int }\n"

// reflectiveNodeShow is package p printing a Node holding a *q.Ident with format, on line 12, and referring to
// q.State.
func reflectiveNodeShow(format string) string {
	return reflectiveFmtImports + "func Show(s q.State) string {\n\t_ = s\n\tvar n q.Node = &q.Ident{}\n" +
		"\treturn fmt.Sprintf(\"" + format + "\", n)\n}\n"
}

func TestReflectiveFmtTypeVerbOnNodeInterfaceMethodlessTypeAllowed(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{"q/q.go", reflectiveNodeTypes, "p/p.go", reflectiveNodeShow("%T")},
		[]string{"example.com/m/q", "State", "example.com/m/q", "Ident"},
		"go[1]: example.com/m/q.Ident is read by name by fmt (p/p.go:12)")
}

func TestReflectiveFmtPlusVOnInterfaceImplementerRefused(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{"q/q.go", reflectiveNodeTypes, "p/p.go", reflectiveNodeShow("%+v")},
		[]string{"example.com/m/q", "State.Count", "example.com/m/q", "Ident.Name"},
		"go[1]: example.com/m/q.Ident.Name is read by name by fmt (p/p.go:12)")
}

func TestReflectiveFmtPlusVNestedFieldThroughImplementerRefused(t *testing.T) {
	t.Parallel()
	entries := []string{"example.com/m/q", "Span.Start", "example.com/m/q", "Span"}
	wantReflectiveRefusals(t, []string{"q/q.go", reflectiveNodeTypes, "p/p.go", reflectiveNodeShow("%+v")}, entries,
		"go[0]: example.com/m/q.Span.Start is read by name by fmt (p/p.go:12)")
	wantReflectiveRefusals(t, []string{"q/q.go", reflectiveNodeTypes, "p/p.go", reflectiveNodeShow("%T")}, entries)
}

func TestReflectiveFmtAnyArgumentStillReachesEverything(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveNodeTypes,
		"p/p.go", reflectiveFmtImports + "func show(v any) string { return fmt.Sprintf(\"%#v\", v) }\n\n" +
			"func Show(s q.State) string { return show(s) }\n",
	}, []string{"example.com/m/q", "State.Count", "example.com/m/q", "State"},
		"go[0]: example.com/m/q.State.Count is read by name by fmt (p/p.go:9)",
		"go[1]: example.com/m/q.State is read by name by fmt (p/p.go:9)")
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveNodeTypes,
		"p/p.go", reflectiveFmtImports + "func show[T interface{}](v T) string { return fmt.Sprintf(\"%T\", v) }\n\n" +
			"func Show(s q.State) string { return show(s) }\n",
	}, []string{"example.com/m/q", "State"}, "go[0]: example.com/m/q.State is read by name by fmt (p/p.go:9)")
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveNodeTypes,
		"p/p.go", reflectiveFmtImports + "func show[T any](v []T) string { return fmt.Sprintf(\"%T\", v) }\n\n" +
			"func Show(s q.State) string { return show([]q.State{s}) }\n",
	}, []string{"example.com/m/q", "State"}, "go[0]: example.com/m/q.State is read by name by fmt (p/p.go:9)")
}

func TestReflectiveFmtPlusVImplementerOnlyInUnnamedPackageRefused(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveNodeTypes,
		"q2/q2.go", "package q2\n\nimport \"example.com/m/q\"\n\ntype Leaf struct{ Label string }\n\n" +
			"func (Leaf) Pos() int { return 0 }\n\ntype Note struct{ Text string }\n\n" +
			"func New() q.Node { _ = Note{}; return Leaf{} }\n",
		"p/p.go", reflectiveFmtImports + "func Show(n q.Node) string { return fmt.Sprintf(\"%+v\", n) }\n",
	}, []string{"example.com/m/q2", "Note.Text", "example.com/m/q2", "Leaf.Label"},
		"go[1]: example.com/m/q2.Leaf.Label is read by name by fmt (p/p.go:9)")
}

// reflectiveRowMeta is package q's Row, whose field Meta is a struct literal with the field Label.
const reflectiveRowMeta = "package q\n\ntype Row struct{ Meta struct{ Label string } }\n"

func TestReflectiveFmtTypeVerbOnStructLiteralFieldRefused(t *testing.T) {
	t.Parallel()
	entries := []string{"example.com/m/q", "Row.Meta.Label", "example.com/m/q", "Row"}
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveRowMeta,
		"p/p.go", reflectiveFmtImports + "func Show(r q.Row) string { return fmt.Sprintf(\"%T\", r.Meta) }\n",
	}, entries, "go[0]: example.com/m/q.Row.Meta.Label is read by name by fmt (p/p.go:9)")
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveRowMeta,
		"p/p.go", reflectiveFmtImports + "func show(v any) string { return fmt.Sprintf(\"%T\", v) }\n\n" +
			"func Show(r q.Row) string { return show(r.Meta) }\n",
	}, entries, "go[0]: example.com/m/q.Row.Meta.Label is read by name by fmt (p/p.go:9)",
		"go[1]: example.com/m/q.Row is read by name by fmt (p/p.go:9)")
}

func TestReflectiveFmtTypeVerbOnNamedTypeLiteralFieldAllowed(t *testing.T) {
	t.Parallel()
	wantReflectiveRefusals(t, []string{
		"q/q.go", reflectiveRowMeta,
		"p/p.go", reflectiveFmtImports + "func Show(r q.Row) string { return fmt.Sprintf(\"%T\", r) }\n",
	}, []string{"example.com/m/q", "Row.Meta.Label", "example.com/m/q", "Row"},
		"go[1]: example.com/m/q.Row is read by name by fmt (p/p.go:9)")
}
