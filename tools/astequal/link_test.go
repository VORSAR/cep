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
		m.goNames = append(m.goNames, goRename{pkg: pkgP, object: object, path: parseObjectPath(object), to: renames[i+1]})
	}
	targets, resolveRefused := c.resolveTargets(m)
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

// countedShape is internal/plan/plan.go:73's Counted (Stats() Stats), asserted on a module interface operand.
const countedShape = "package p\n\ntype Stats struct{ N int }\n\ntype Counted interface{ Stats() Stats }\n\n" +
	"type Source interface{ Name() string }\n\ntype T struct{}\n\nfunc (T) Name() string { return \"t\" }\n\n" +
	"func (T) Stats() Stats { return Stats{} }\n\n" +
	"func F(s Source) int {\n\tif c, ok := s.(Counted); ok {\n\t\treturn c.Stats().N\n\t}\n\treturn 0\n}\n"

func TestLinkConcreteMethodMissesModuleInterfaceRefused(t *testing.T) {
	t.Parallel()
	refused, linked := linkVerdict(t, []string{"T.Stats", "Snapshot"}, "p/a.go", countedShape)
	wantLinkLines(t, "refused", refused, []string{
		"go[0]: example.com/m/p.T.Stats is linked to example.com/m/p.Counted.Stats (T satisfies Counted); add it " +
			"to the map with the same to",
		"go[0]: example.com/m/p.T.Stats → Snapshot makes T stop satisfying Counted, tested at p/a.go:16",
	})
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

// flushShape is internal/playback/recorder.go:228's shape: a literal interface asserted on an io.Writer.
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
		"go[0]: example.com/m/p.Recorder.Flush → Drain makes *Recorder stop satisfying interface{Flush() error}, " +
			"tested at p/a.go:8",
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

// noTimersShape is a type NoTimers embedded in state and twState, one by pointer.
const noTimersShape = "package p\n\ntype NoTimers struct{}\n\ntype state struct {\n\tNoTimers\n\tn int\n}\n\n" +
	"type twState struct {\n\t*NoTimers\n}\n\n" +
	"func F(s state, w twState) (NoTimers, *NoTimers) { return s.NoTimers, w.NoTimers }\n"

func TestLinkEmbeddedTypeFieldsListedAllowed(t *testing.T) {
	t.Parallel()
	refused, linked := linkVerdict(t, []string{"NoTimers", "Quiet", "state.NoTimers", "Quiet",
		"twState.NoTimers", "Quiet"}, "p/a.go", noTimersShape)
	wantLinkLines(t, "refused", refused, nil)
	wantLinkLines(t, "linked", linked, []string{
		"linked example.com/m/p.state.NoTimers -> Quiet", "linked example.com/m/p.twState.NoTimers -> Quiet",
	})
}

func TestLinkLinkedEmbeddedFieldMissingRefused(t *testing.T) {
	t.Parallel()
	refused, linked := linkVerdict(t, []string{"NoTimers", "Quiet"}, "p/a.go", noTimersShape)
	wantLinkLines(t, "refused", refused, []string{
		"go[0]: example.com/m/p.NoTimers is linked to example.com/m/p.state.NoTimers (embedded in state); " +
			"add it to the map with the same to",
		"go[0]: example.com/m/p.NoTimers is linked to example.com/m/p.twState.NoTimers (embedded in twState); " +
			"add it to the map with the same to",
	})
	wantLinkLines(t, "linked", linked, nil)
	refused, linked = linkVerdict(t, []string{"NoTimers", "Quiet", "state.NoTimers", "Calm",
		"twState.NoTimers", "Quiet"}, "p/a.go", noTimersShape)
	wantLinkLines(t, "refused (another to)", refused, []string{
		"go[0]: example.com/m/p.NoTimers is linked to example.com/m/p.state.NoTimers (embedded in state); " +
			"add it to the map with the same to",
	})
	wantLinkLines(t, "linked (another to)", linked, []string{"linked example.com/m/p.twState.NoTimers -> Quiet"})
}

// sourceShape opens every interface-satisfaction shape: a module interface the assertions are made on, so no
// assertion is on an operand of an interface declared outside the module or of the empty interface:
// outsideAssertions refuses those on its own.
const sourceShape = "package p\n\ntype Source interface{ Kind() int }\n\n"

// assertedShape asserts v.(<iface>) at line 4 of its own text.
func assertedShape(iface string) string {
	return "func F(v Source) bool {\n\t_, ok := v.(" + iface + ")\n\treturn ok\n}\n"
}

// labelerShape: Labeler (line 5) wants Label; T (line 7) has Name.
const labelerShape = sourceShape + "type Labeler interface{ Label() string }\n\ntype T struct{}\n\n" +
	"func (T) Name() string { return \"t\" }\n\n"

func TestLinkNewNameSatisfiesModuleInterfaceRefused(t *testing.T) {
	t.Parallel()
	refused, _ := linkVerdict(t, []string{"T.Name", "Label"}, "p/a.go", labelerShape+assertedShape("Labeler"))
	wantLinkLines(t, "refused", refused, []string{
		"go[0]: example.com/m/p.T.Name → Label makes T satisfy Labeler, tested at p/a.go:12"})
	refused, _ = linkVerdict(t, []string{"T.Name", "Label"}, "p/a.go", labelerShape)
	wantLinkLines(t, "refused (no site)", refused, []string{
		"go[0]: example.com/m/p.T.Name → Label makes T satisfy Labeler, tested at nowhere"})
}

// namerShape: Namer (line 5) wants Name; T (line 7) has it.
const namerShape = sourceShape + "type Namer interface{ Name() string }\n\ntype T struct{}\n\n" +
	"func (T) Name() string { return \"t\" }\n\n"

func TestLinkNewNameLosesModuleInterfaceRefused(t *testing.T) {
	t.Parallel()
	refused, _ := linkVerdict(t, []string{"T.Name", "Title"}, "p/a.go", namerShape+assertedShape("Namer"))
	wantLinkLines(t, "refused", refused, []string{
		"go[0]: example.com/m/p.T.Name is linked to example.com/m/p.Namer.Name (T satisfies Namer); add it to " +
			"the map with the same to",
		"go[0]: example.com/m/p.T.Name → Title makes T stop satisfying Namer, tested at p/a.go:12",
	})
}

func TestLinkMethodKeepsSatisfactionSetAllowed(t *testing.T) {
	t.Parallel()
	refused, linked := linkVerdict(t, []string{"T.Name", "Title", "Namer.Name", "Title"},
		"p/a.go", namerShape+assertedShape("Namer"))
	wantLinkLines(t, "refused", refused, nil)
	wantLinkLines(t, "linked", linked, []string{
		"linked example.com/m/p.Namer.Name -> Title", "linked example.com/m/p.T.Name -> Title",
	})
}

func TestLinkPromotedMethodSatisfiesInterfaceRefused(t *testing.T) {
	t.Parallel()
	refused, _ := linkVerdict(t, []string{"T.Name", "Label"}, "p/a.go", sourceShape+
		"type Labeler interface {\n\tLabel() string\n\tKind() int\n}\n\ntype T struct{}\n\n"+
		"func (T) Name() string { return \"t\" }\n\ntype E struct{ T }\n\nfunc (E) Kind() int { return 1 }\n\n"+
		assertedShape("Labeler"))
	wantLinkLines(t, "refused", refused, []string{
		"go[0]: example.com/m/p.T.Name → Label makes E satisfy Labeler, tested at p/a.go:19"})
}

// unlinkedTypeShape is the satisfaction shape over every module type: Labeler.Label and T.Label, a third type U with
// the method other (line 13), asserted at line 16 and converted at line 20.
func unlinkedTypeShape(other string) string {
	return sourceShape + "type Labeler interface{ Label() string }\n\ntype T struct{}\n\n" +
		"func (T) Label() string { return \"t\" }\n\ntype U struct{}\n\n" +
		"func (U) " + other + "() string { return \"u\" }\n\n" + assertedShape("Labeler") + "\nvar _ = Labeler(T{})\n"
}

func TestLinkInterfaceMethodOntoUnlinkedTypesMethodRefused(t *testing.T) {
	t.Parallel()
	refused, linked := linkVerdict(t, []string{"Labeler.Label", "Name", "T.Label", "Name"}, "p/a.go", unlinkedTypeShape("Name"))
	wantLinkLines(t, "refused", refused, []string{
		"go[0]: example.com/m/p.Labeler.Label → Name makes U satisfy Labeler, tested at p/a.go:16",
		"go[0]: example.com/m/p.Labeler.Label → Name makes U satisfy Labeler, tested at p/a.go:20",
	})
	wantLinkLines(t, "linked", linked, []string{
		"linked example.com/m/p.T.Label -> Name", "linked example.com/m/p.Labeler.Label -> Name",
	})
}

func TestLinkInterfaceMethodNoOtherSatisfierAllowed(t *testing.T) {
	t.Parallel()
	refused, linked := linkVerdict(t, []string{"Labeler.Label", "Name", "T.Label", "Name"}, "p/a.go", unlinkedTypeShape("Title"))
	wantLinkLines(t, "refused", refused, nil)
	wantLinkLines(t, "linked", linked, []string{
		"linked example.com/m/p.T.Label -> Name", "linked example.com/m/p.Labeler.Label -> Name",
	})
}
