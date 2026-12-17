package main

import "testing"

// wantRenamesOfPEqual renames package p's objects (object, to pairs) from before's p/a.go to after's: exit 0, the
// leftover scan included.
func wantRenamesOfPEqual(t *testing.T, renames []string, before, after string) {
	t.Helper()
	wantCompareAndScanEqual(t, goRenamesOfP(renames...), []string{"p/a.go", before}, []string{"p/a.go", after})
}

func TestRenamedConcreteMethodWithInterfaceListedEqual(t *testing.T) {
	t.Parallel()
	wantRenamesOfPEqual(t, []string{"T.Stats", "Snapshot", "Counted.Stats", "Snapshot"}, countedShape,
		swapped(countedShape, "Stats() Stats", "Snapshot() Stats", "c.Stats()", "c.Snapshot()"))
}

func TestRenamedEmbeddedInterfaceMethodEqual(t *testing.T) {
	t.Parallel()
	const src = "package p\n\ntype Inner interface{ Do() }\n\ntype Outer interface {\n\tInner\n\tStop()\n}\n\n" +
		"type T struct{}\n\nfunc (T) Do() {}\n\nfunc (T) Stop() {}\n\nvar _ Outer = T{}\n\nfunc F(o Outer) { o.Do() }\n"
	wantRenamesOfPEqual(t, []string{"Inner.Do", "Run", "T.Do", "Run"}, src, swapped(src, "Do()", "Run()"))
}

// quietShape is internal/plan's embedded NoTimers: NoTimers embedded in state and twState, Base holding an
// unrelated field of the same spelling, so a missed s.NoTimers still compiles.
const quietShape = "package p\n\ntype NoTimers struct{}\n\ntype Base struct{ NoTimers int }\n\n" +
	"type state struct {\n\tBase\n\tNoTimers\n}\n\ntype twState struct{ *NoTimers }\n\n" +
	"func F(s state) any { return s.NoTimers }\n\nfunc G(w twState) any { return w.NoTimers }\n"

// quietRenames are the type and its two embedded fields.
func quietRenames() []string {
	return []string{"NoTimers", "Quiet", "state.NoTimers", "Quiet", "twState.NoTimers", "Quiet"}
}

// quietAfter is quietShape renamed, F's selector spelled as given.
func quietAfter(selector string) string {
	return swapped(quietShape, "Base struct{ NoTimers int }", "Base struct{ NoTimers int }",
		"s.NoTimers", "s."+selector, "NoTimers", "Quiet")
}

func TestRenamedEmbeddedTypeWithSelectorsEqual(t *testing.T) {
	t.Parallel()
	wantMapVerdict(t, goRenamesOfP(quietRenames()...), []string{"p/a.go", quietShape}, []string{"p/a.go", quietAfter("Quiet")}, 0)
}

func TestRenamedEmbeddedSelectorMissedUnequal(t *testing.T) {
	t.Parallel()
	wantMapVerdict(t, goRenamesOfP(quietRenames()...), []string{"p/a.go", quietShape},
		[]string{"p/a.go", quietAfter("NoTimers")}, 1, "p: func example.com/m/p.F differs",
		"p/a.go:14:32: NoTimers resolves to example.com/m/p.Base.NoTimers, before example.com/m/p.state.Quiet")
}

func TestRenamedMethodKeepsSatisfactionSetEqual(t *testing.T) {
	t.Parallel()
	src := namerShape + assertedShape("Namer")
	wantRenamesOfPEqual(t, []string{"T.Name", "Title", "Namer.Name", "Title"}, src, swapped(src, "Name()", "Title()"))
}

func TestRenamedInterfaceMethodNoOtherSatisfierEqual(t *testing.T) {
	t.Parallel()
	src := unlinkedTypeShape("Title")
	wantRenamesOfPEqual(t, []string{"Labeler.Label", "Name", "T.Label", "Name"}, src, swapped(src, "Label()", "Name()"))
}

func TestRenamedNoOutsideInterfaceEqual(t *testing.T) {
	t.Parallel()
	wantRenamesOfPEqual(t, []string{"T.Foo", "Put"}, writerShape, swapped(writerShape, "Foo", "Put"))
}
