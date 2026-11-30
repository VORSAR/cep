package main

import (
	"slices"
	"testing"
)

// linkVerdict type-checks the pairs, resolves the renames (object, to pairs of package example.com/m/p) and returns
// linkRefusals over the before side, every target's new spelling taken from its entry.
func linkVerdict(t *testing.T, renames []string, pairs ...string) (refused, linked []string) {
	t.Helper()
	c := checkedModule(t, pairs...)
	m := &renameMap{}
	for i := 0; i < len(renames); i += 2 {
		object := renames[i]
		m.goNames = append(m.goNames, goRename{pkg: pkgP, object: object, path: parseObject(object), to: renames[i+1]})
	}
	targets, resolveRefused := c.resolve(m)
	if len(resolveRefused) != 0 {
		t.Fatalf("resolve refused %q", resolveRefused)
	}
	return linkRefusals(c, nil, m, targets, newSpellings(targets, m))
}

// wantLinkLines checks one list of lines, in order.
func wantLinkLines(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("linkRefusals %s: got %q, want %q", what, got, want)
	}
}

// countedShape is case 8's shape (internal/plan/plan.go:73's Counted, Stats() Stats), asserted on a module
// interface operand.
const countedShape = "package p\n\ntype Stats struct{ N int }\n\ntype Counted interface{ Stats() Stats }\n\n" +
	"type Source interface{ Name() string }\n\ntype T struct{}\n\nfunc (T) Name() string { return \"t\" }\n\n" +
	"func (T) Stats() Stats { return Stats{} }\n\n" +
	"func F(s Source) int {\n\tif c, ok := s.(Counted); ok {\n\t\treturn c.Stats().N\n\t}\n\treturn 0\n}\n"

func TestLinkConcreteMethodMissesModuleInterfaceRefused(t *testing.T) {
	t.Parallel()
	refused, linked := linkVerdict(t, []string{"T.Stats", "Snapshot"}, "p/a.go", countedShape)
	wantLinkLines(t, "refused", refused, []string{"go[0]: example.com/m/p.T.Stats is linked to " +
		"example.com/m/p.Counted.Stats (T satisfies Counted); add it to the map with the same to"})
	wantLinkLines(t, "linked", linked, nil)
}

func TestLinkConcreteMethodWithInterfaceListedAllowed(t *testing.T) {
	t.Parallel()
	refused, linked := linkVerdict(t, []string{"T.Stats", "Snapshot", "Counted.Stats", "Snapshot"},
		"p/a.go", countedShape)
	wantLinkLines(t, "refused", refused, nil)
	wantLinkLines(t, "linked", linked, []string{
		"linked example.com/m/p.Counted.Stats -> Snapshot", "linked example.com/m/p.T.Stats -> Snapshot",
	})
}

// flushShape is case 9's shape (internal/playback/recorder.go:228): a literal interface asserted on an io.Writer.
const flushShape = "package p\n\nimport \"io\"\n\ntype Recorder struct{ w io.Writer }\n\n" +
	"func (r *Recorder) Flush() error {\n\tif f, ok := r.w.(interface{ Flush() error }); ok {\n" +
	"\t\treturn f.Flush()\n\t}\n\treturn nil\n}\n"

func TestLinkFlushThroughWriterAssertionRefused(t *testing.T) {
	t.Parallel()
	refused, _ := linkVerdict(t, []string{"Recorder.Flush", "Drain"}, "p/a.go", flushShape)
	wantLinkLines(t, "refused", refused, []string{
		"go[0]: example.com/m/p.Recorder.Flush is linked to example.com/m/p.Recorder.Flush#1.Flush " +
			"(*Recorder satisfies interface{Flush() error}); add it to the map with the same to",
		"go[0]: example.com/m/p.Recorder.Flush is linked to interface{Flush() error} outside the module " +
			"(asserted on io.Writer at p/a.go:8); a type the module does not own can be asked for Flush",
	})
}

func TestLinkOntoStringRefused(t *testing.T) {
	t.Parallel()
	refused, _ := linkVerdict(t, []string{"T.Name", "String"},
		"p/a.go", "package p\n\ntype T struct{}\n\nfunc (T) Name() string { return \"t\" }\n")
	wantLinkLines(t, "refused", refused, []string{"go[0]: example.com/m/p.T.Name is linked to String outside the " +
		"module (String is called by name at run time by fmt or errors); a type the module does not own can be " +
		"asked for Name"})
}

func TestLinkOffErrorRefused(t *testing.T) {
	t.Parallel()
	refused, _ := linkVerdict(t, []string{"E.Error", "Message"},
		"p/a.go", "package p\n\ntype E struct{}\n\nfunc (E) Error() string { return \"e\" }\n")
	wantLinkLines(t, "refused", refused, []string{
		"go[0]: example.com/m/p.E.Error is linked to Error outside the module (Error is called by name at run " +
			"time by fmt or errors); a type the module does not own can be asked for Error",
		"go[0]: example.com/m/p.E.Error is linked to error outside the module (satisfies error); a type the " +
			"module does not own can be asked for Error",
	})
}

func TestLinkOffUnwrapRefused(t *testing.T) {
	t.Parallel()
	refused, _ := linkVerdict(t, []string{"E.Unwrap", "Cause"},
		"p/a.go", "package p\n\ntype E struct{ err error }\n\nfunc (e E) Unwrap() error { return e.err }\n")
	wantLinkLines(t, "refused", refused, []string{"go[0]: example.com/m/p.E.Unwrap is linked to Unwrap outside " +
		"the module (Unwrap is called by name at run time by fmt or errors); a type the module does not own can " +
		"be asked for Unwrap"})
}

// writerShape holds a type that would satisfy io.Writer once Foo is spelled Write.
const writerShape = "package p\n\nimport \"io\"\n\nvar _ io.Reader\n\ntype T struct{}\n\n" +
	"func (T) Foo(b []byte) (int, error) { return len(b), nil }\n"

func TestLinkGainsOutsideInterfaceRefused(t *testing.T) {
	t.Parallel()
	refused, _ := linkVerdict(t, []string{"T.Foo", "Write"}, "p/a.go", writerShape)
	wantLinkLines(t, "refused", refused, []string{"go[0]: example.com/m/p.T.Foo is linked to io.Writer outside " +
		"the module (satisfies io.Writer); a type the module does not own can be asked for Foo"})
}

func TestLinkNoOutsideInterfaceAllowed(t *testing.T) {
	t.Parallel()
	refused, linked := linkVerdict(t, []string{"T.Foo", "Put"}, "p/a.go", writerShape)
	wantLinkLines(t, "refused", refused, nil)
	wantLinkLines(t, "linked", linked, nil)
}

func TestLinkEmbeddedInterfaceMethodAllowed(t *testing.T) {
	t.Parallel()
	refused, linked := linkVerdict(t, []string{"Inner.Do", "Run", "T.Do", "Run"},
		"p/a.go", "package p\n\ntype Inner interface{ Do() }\n\ntype Outer interface {\n\tInner\n\tStop()\n}\n\n"+
			"type T struct{}\n\nfunc (T) Do() {}\n\nfunc (T) Stop() {}\n\nvar _ Outer = T{}\n")
	wantLinkLines(t, "refused", refused, nil)
	wantLinkLines(t, "linked", linked, []string{
		"linked example.com/m/p.T.Do -> Run", "linked example.com/m/p.Inner.Do -> Run",
	})
}
