package main

import (
	"slices"
	"testing"
)

const reflectiveJSONKeyLine = "is an untagged field of example.com/m/q.T, which example.com/m/p (imports encoding/json) " +
	"references; a rename can change encoded keys"

// wantReflectiveRefusals type-checks the module, resolves the go[] pairs and checks reflectiveRefusals' lines, in
// order; each expected line is written by hand from design note §2.11 and the brief's texts.
func wantReflectiveRefusals(t *testing.T, sources, entries []string, want ...string) {
	t.Helper()
	c := checkedModule(t, sources...)
	m := goMap(entries...)
	targets, refused := c.resolve(m)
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
		"p/p.go", "package p\n\nimport (\n\t\"encoding/json\"\n\t\"sync/atomic\"\n\n\t\"example.com/m/q\"\n)\n\n" +
			"func Dump(t q.T) ([]byte, error) {\n\tvar box atomic.Value\n\tbox.Store(t)\n\treturn json.Marshal(box.Load())\n}\n",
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
