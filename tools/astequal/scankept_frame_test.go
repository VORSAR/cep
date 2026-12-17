package main

import (
	"fmt"
	"go/token"
	"slices"
	"strings"
	"testing"
)

// keptFrameRefused renames object of example.com/m/<pkg> to to with the kept entries, the sides' files given as path,
// source pairs, and returns the compare's refused lines.
func keptFrameRefused(t *testing.T, pkg, object, to string, before, after []string, kept ...string) []string {
	t.Helper()
	m, err := loadMap("frame.json", []byte(renameMapJSON(pkg, object, to, `"kept": [`+strings.Join(kept, ", ")+`]`)))
	if err != nil {
		t.Fatalf("loadMap: %v", err)
	}
	fset := token.NewFileSet()
	v, err := compareRenamed(module(t, fset, before...), module(t, fset, after...), m, fset)
	if err != nil {
		t.Fatalf("compareRenamed: %v", err)
	}
	return v.refused
}

// frameRefusal is the refusal of kept entry i holding a renamed object's stack frame form, written by hand.
func frameRefusal(i int, text, frame, object string) string {
	return fmt.Sprintf("kept[%d]: %s holds the stack frame %s of the renamed %s; a goroutine stack read at run time "+
		"prints the new name: list the string as a literal instead", i, text, frame, object)
}

const (
	// runtimeMethod is a pointer-receiver method of Runtime, renamed to requestWaiting.
	runtimeMethod  = "package p\n\ntype Runtime struct{}\n\nfunc (r *Runtime) requestQueued() bool { return true }\n\n"
	runtimeRenamed = "package p\n\ntype Runtime struct{}\n\nfunc (r *Runtime) requestWaiting() bool { return true }\n\n"
	// runtimeFrame is line 7: the frame a lifecycle test matches against goroutine stacks.
	runtimeFrame = "var Parked = \"internal/runtime.(*Runtime).requestQueued(\"\n"
	// runtimeNotFrames are lines 7 and 9: the method's qualified spelling without the call's parenthesis, and a fmt
	// message naming the method.
	runtimeNotFrames = "var Parked = \"internal/runtime.(*Runtime).requestQueued\"\n\n" +
		"var Message = \"requestQueued = %q\"\n"
)

// TestKeptFramePointerMethodRefused: a kept entry on a renamed pointer method's stack-frame string is refused, since
// the frame, kept, would leave the lifecycle tests matching a frame no goroutine prints.
func TestKeptFramePointerMethodRefused(t *testing.T) {
	t.Parallel()
	kept := keptEntry("p/p.go", 7, 0, `"internal/runtime.(*Runtime).requestQueued("`)
	got := keptFrameRefused(t, "p", "Runtime.requestQueued", "requestWaiting",
		[]string{"p/p.go", runtimeMethod + runtimeFrame}, []string{"p/p.go", runtimeRenamed + runtimeFrame}, kept)
	want := []string{frameRefusal(0, `"internal/runtime.(*Runtime).requestQueued("`, "(*Runtime).requestQueued(",
		"example.com/m/p.Runtime.requestQueued")}
	if !slices.Equal(got, want) {
		t.Errorf("refused: got %q, want %q", got, want)
	}
}

// TestKeptFrameValueMethodRefused: a value receiver's frame prints <pkg>.<Type>.<method>(.
func TestKeptFrameValueMethodRefused(t *testing.T) {
	t.Parallel()
	const before = "package p\n\ntype Clock struct{}\n\nfunc (c Clock) tick() int { return 1 }\n\n" +
		"var Frame = \"example.com/m/p.Clock.tick(\"\n"
	after := strings.Replace(before, ") tick()", ") advance()", 1)
	kept := keptEntry("p/p.go", 7, 0, `"example.com/m/p.Clock.tick("`)
	got := keptFrameRefused(t, "p", "Clock.tick", "advance", []string{"p/p.go", before}, []string{"p/p.go", after}, kept)
	want := []string{frameRefusal(0, `"example.com/m/p.Clock.tick("`, ".Clock.tick(", "example.com/m/p.Clock.tick")}
	if !slices.Equal(got, want) {
		t.Errorf("refused: got %q, want %q", got, want)
	}
}

// TestKeptFrameFunctionRefused: a package-level function's frame prints its package path's last element, or main in
// a main package, before .<name>(.
func TestKeptFrameFunctionRefused(t *testing.T) {
	t.Parallel()
	const before = "package p\n\nfunc newQueue() int { return 1 }\n\nvar Frame = \"example.com/m/p.newQueue(\"\n"
	after := strings.Replace(before, "func newQueue()", "func newWaitQueue()", 1)
	kept := keptEntry("p/p.go", 5, 0, `"example.com/m/p.newQueue("`)
	got := keptFrameRefused(t, "p", "newQueue", "newWaitQueue", []string{"p/p.go", before}, []string{"p/p.go", after},
		kept)
	want := []string{frameRefusal(0, `"example.com/m/p.newQueue("`, "p.newQueue(", "example.com/m/p.newQueue")}
	if !slices.Equal(got, want) {
		t.Errorf("refused: got %q, want %q", got, want)
	}
	const mainBefore = "package main\n\nfunc drain() {}\n\nfunc main() { drain() }\n\nvar Frame = \"main.drain(\"\n"
	const mainAfter = "package main\n\nfunc flush() {}\n\nfunc main() { flush() }\n\nvar Frame = \"main.drain(\"\n"
	kept = keptEntry("cmd/tool/main.go", 7, 0, `"main.drain("`)
	got = keptFrameRefused(t, "cmd/tool", "drain", "flush", []string{"cmd/tool/main.go", mainBefore},
		[]string{"cmd/tool/main.go", mainAfter}, kept)
	want = []string{frameRefusal(0, `"main.drain("`, "main.drain(", "example.com/m/cmd/tool.drain")}
	if !slices.Equal(got, want) {
		t.Errorf("refused (main): got %q, want %q", got, want)
	}
}

// TestKeptNonFrameStringEqual: kept strings holding the old name in no frame form (the method's qualified spelling
// without the call's parenthesis, a fmt message) are not refused by the frame rule.
func TestKeptNonFrameStringEqual(t *testing.T) {
	t.Parallel()
	got := keptFrameRefused(t, "p", "Runtime.requestQueued", "requestWaiting",
		[]string{"p/p.go", runtimeMethod + runtimeNotFrames}, []string{"p/p.go", runtimeRenamed + runtimeNotFrames},
		keptEntry("p/p.go", 7, 0, `"internal/runtime.(*Runtime).requestQueued"`),
		keptEntry("p/p.go", 9, 0, `"requestQueued = %q"`))
	if len(got) != 0 {
		t.Errorf("refused: got %q, want none", got)
	}
}

// TestKeptFrameFunctionClosureRefused: a closure inside a renamed function prints the function's frame name and
// .func<N>; the wrappers of its go and defer statements .gowrap<N> and .deferwrap<N>; the body of a range over a
// function -range<N> (cmd/compile/internal/ir/func.go, closureName).
func TestKeptFrameFunctionClosureRefused(t *testing.T) {
	t.Parallel()
	const before = "package p\n\nfunc newQueue() int { return 1 }\n\n" +
		"var Closure = \"example.com/m/p.newQueue.func1(\"\n" +
		"var Go = \"example.com/m/p.newQueue.gowrap2(\"\n" +
		"var Defer = \"example.com/m/p.newQueue.deferwrap1(\"\n" +
		"var Range = \"example.com/m/p.newQueue-range3(\"\n"
	after := strings.Replace(before, "func newQueue()", "func newWaitQueue()", 1)
	got := keptFrameRefused(t, "p", "newQueue", "newWaitQueue", []string{"p/p.go", before}, []string{"p/p.go", after},
		keptEntry("p/p.go", 5, 0, `"example.com/m/p.newQueue.func1("`),
		keptEntry("p/p.go", 6, 0, `"example.com/m/p.newQueue.gowrap2("`),
		keptEntry("p/p.go", 7, 0, `"example.com/m/p.newQueue.deferwrap1("`),
		keptEntry("p/p.go", 8, 0, `"example.com/m/p.newQueue-range3("`))
	const object = "example.com/m/p.newQueue"
	want := []string{
		frameRefusal(0, `"example.com/m/p.newQueue.func1("`, "p.newQueue.func1(", object),
		frameRefusal(1, `"example.com/m/p.newQueue.gowrap2("`, "p.newQueue.gowrap2(", object),
		frameRefusal(2, `"example.com/m/p.newQueue.deferwrap1("`, "p.newQueue.deferwrap1(", object),
		frameRefusal(3, `"example.com/m/p.newQueue-range3("`, "p.newQueue-range3(", object),
	}
	if !slices.Equal(got, want) {
		t.Errorf("refused: got %q, want %q", got, want)
	}
}

// TestKeptFramePointerMethodClosureRefused: a closure inside a renamed pointer method prints (*T).m.func<N>(; the
// method's method value wrapper (*T).m-fm( (cmd/compile/internal/walk/closure.go, methodValueWrapper).
func TestKeptFramePointerMethodClosureRefused(t *testing.T) {
	t.Parallel()
	const frames = "var Closure = \"internal/runtime.(*Runtime).requestQueued.func2(\"\n\n" +
		"var Value = \"internal/runtime.(*Runtime).requestQueued-fm(\"\n"
	got := keptFrameRefused(t, "p", "Runtime.requestQueued", "requestWaiting",
		[]string{"p/p.go", runtimeMethod + frames}, []string{"p/p.go", runtimeRenamed + frames},
		keptEntry("p/p.go", 7, 0, `"internal/runtime.(*Runtime).requestQueued.func2("`),
		keptEntry("p/p.go", 9, 0, `"internal/runtime.(*Runtime).requestQueued-fm("`))
	const object = "example.com/m/p.Runtime.requestQueued"
	want := []string{
		frameRefusal(0, `"internal/runtime.(*Runtime).requestQueued.func2("`, "(*Runtime).requestQueued.func2(", object),
		frameRefusal(1, `"internal/runtime.(*Runtime).requestQueued-fm("`, "(*Runtime).requestQueued-fm(", object),
	}
	if !slices.Equal(got, want) {
		t.Errorf("refused: got %q, want %q", got, want)
	}
}

// TestKeptFrameNestedClosureRefused: a closure inside a closure prints the outer closure's name and .<N>; a go
// statement's wrapper inside a closure .gowrap<N> after it.
func TestKeptFrameNestedClosureRefused(t *testing.T) {
	t.Parallel()
	const before = "package p\n\nfunc newQueue() int { return 1 }\n\n" +
		"var Nested = \"example.com/m/p.newQueue.func1.2(\"\n" +
		"var Deep = \"example.com/m/p.newQueue.func3.1.gowrap1(\"\n"
	after := strings.Replace(before, "func newQueue()", "func newWaitQueue()", 1)
	got := keptFrameRefused(t, "p", "newQueue", "newWaitQueue", []string{"p/p.go", before}, []string{"p/p.go", after},
		keptEntry("p/p.go", 5, 0, `"example.com/m/p.newQueue.func1.2("`),
		keptEntry("p/p.go", 6, 0, `"example.com/m/p.newQueue.func3.1.gowrap1("`))
	const object = "example.com/m/p.newQueue"
	want := []string{
		frameRefusal(0, `"example.com/m/p.newQueue.func1.2("`, "p.newQueue.func1.2(", object),
		frameRefusal(1, `"example.com/m/p.newQueue.func3.1.gowrap1("`, "p.newQueue.func3.1.gowrap1(", object),
	}
	if !slices.Equal(got, want) {
		t.Errorf("refused: got %q, want %q", got, want)
	}
}

const (
	// recQTypes is a type with a pointer and a value method, and an unrenamed type Runtime with a method of its own;
	// recQTypesRenamed renames recQ to recordQueue.
	recQTypes = "package p\n\ntype recQ struct{ q []int }\n\nfunc (r *recQ) run() {}\n\n" +
		"func (r recQ) size() int { return len(r.q) }\n\ntype Runtime struct{}\n\nfunc (r *Runtime) run() {}\n\n"
	recQTypesRenamed = "package p\n\ntype recordQueue struct{ q []int }\n\nfunc (r *recordQueue) run() {}\n\n" +
		"func (r recordQueue) size() int { return len(r.q) }\n\ntype Runtime struct{}\n\nfunc (r *Runtime) run() {}\n\n"
)

// TestKeptFrameTypeMethodRefused: kept entries on a renamed type's method frames are refused, since the frames print
// the type's new name, through a pointer receiver ((*T).m() and a value receiver (.T.m().
func TestKeptFrameTypeMethodRefused(t *testing.T) {
	t.Parallel()
	const frames = "var Pointer = \"internal/runtime.(*recQ).run(\"\n\nvar Value = \"example.com/m/p.recQ.size(\"\n"
	got := keptFrameRefused(t, "p", "recQ", "recordQueue", []string{"p/p.go", recQTypes + frames},
		[]string{"p/p.go", recQTypesRenamed + frames},
		keptEntry("p/p.go", 13, 0, `"internal/runtime.(*recQ).run("`),
		keptEntry("p/p.go", 15, 0, `"example.com/m/p.recQ.size("`))
	want := []string{
		frameRefusal(0, `"internal/runtime.(*recQ).run("`, "(*recQ).run(", "example.com/m/p.recQ"),
		frameRefusal(1, `"example.com/m/p.recQ.size("`, ".recQ.size(", "example.com/m/p.recQ"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("refused: got %q, want %q", got, want)
	}
}

// TestKeptFrameTypeMethodClosureRefused: a closure inside a renamed type's method prints the method's frame name and
// .func<N>.
func TestKeptFrameTypeMethodClosureRefused(t *testing.T) {
	t.Parallel()
	const frames = "var Closure = \"internal/runtime.(*recQ).run.func1(\"\n\n" +
		"var Value = \"example.com/m/p.recQ.size.func2.gowrap1(\"\n"
	got := keptFrameRefused(t, "p", "recQ", "recordQueue", []string{"p/p.go", recQTypes + frames},
		[]string{"p/p.go", recQTypesRenamed + frames},
		keptEntry("p/p.go", 13, 0, `"internal/runtime.(*recQ).run.func1("`),
		keptEntry("p/p.go", 15, 0, `"example.com/m/p.recQ.size.func2.gowrap1("`))
	want := []string{
		frameRefusal(0, `"internal/runtime.(*recQ).run.func1("`, "(*recQ).run.func1(", "example.com/m/p.recQ"),
		frameRefusal(1, `"example.com/m/p.recQ.size.func2.gowrap1("`, ".recQ.size.func2.gowrap1(",
			"example.com/m/p.recQ"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("refused: got %q, want %q", got, want)
	}
}

// TestKeptNonFrameTypeEqual: under a type rename, kept strings that are no frame of the type's methods are not
// refused by the frame rule: an unrenamed type's method frame, a fmt message naming the type, and a field selector
// after the type's name without a call's parenthesis.
func TestKeptNonFrameTypeEqual(t *testing.T) {
	t.Parallel()
	const strs = "var Other = \"internal/runtime.(*Runtime).run(\"\n\nvar Message = \"recQ = %v\"\n\n" +
		"var Field = \".recQ.q\"\n"
	got := keptFrameRefused(t, "p", "recQ", "recordQueue", []string{"p/p.go", recQTypes + strs},
		[]string{"p/p.go", recQTypesRenamed + strs},
		keptEntry("p/p.go", 13, 0, `"internal/runtime.(*Runtime).run("`),
		keptEntry("p/p.go", 15, 0, `"recQ = %v"`),
		keptEntry("p/p.go", 17, 0, `".recQ.q"`))
	if len(got) != 0 {
		t.Errorf("refused: got %q, want none", got)
	}
}

// creatorQueue is a package whose function newQueue is renamed to newWaitQueue; the kept creator lines follow it from
// line 7.
const creatorQueue = "package p\n\nfunc newQueue() int { return 1 }\n\nfunc drain() {}\n\n"

// TestKeptFrameCreatorFunctionRefused: a goroutine stack's creator line prints "created by", the creating function's
// frame name with the whole package path and no "(", then " in goroutine <N>" (runtime/traceback.go,
// printcreatedby1); main.<name> in a main package.
func TestKeptFrameCreatorFunctionRefused(t *testing.T) {
	t.Parallel()
	const lines = "var Creator = \"created by example.com/m/p.newQueue in goroutine %s\"\n\n" +
		"var Short = \"created by p.newQueue\"\n"
	after := strings.Replace(creatorQueue, "func newQueue()", "func newWaitQueue()", 1)
	got := keptFrameRefused(t, "p", "newQueue", "newWaitQueue", []string{"p/p.go", creatorQueue + lines},
		[]string{"p/p.go", after + lines},
		keptEntry("p/p.go", 7, 0, `"created by example.com/m/p.newQueue in goroutine %s"`),
		keptEntry("p/p.go", 9, 0, `"created by p.newQueue"`))
	const object = "example.com/m/p.newQueue"
	want := []string{
		frameRefusal(0, `"created by example.com/m/p.newQueue in goroutine %s"`, "p.newQueue", object),
		frameRefusal(1, `"created by p.newQueue"`, "p.newQueue", object),
	}
	if !slices.Equal(got, want) {
		t.Errorf("refused: got %q, want %q", got, want)
	}
	const mainBefore = "package main\n\nfunc drain() {}\n\nfunc main() { go drain() }\n\n" +
		"var Creator = \"created by main.drain in goroutine 9\"\n"
	mainAfter := strings.ReplaceAll(strings.Replace(mainBefore, "func drain()", "func flush()", 1), "go drain()",
		"go flush()")
	got = keptFrameRefused(t, "cmd/tool", "drain", "flush", []string{"cmd/tool/main.go", mainBefore},
		[]string{"cmd/tool/main.go", mainAfter}, keptEntry("cmd/tool/main.go", 7, 0,
			`"created by main.drain in goroutine 9"`))
	want = []string{frameRefusal(0, `"created by main.drain in goroutine 9"`, "main.drain",
		"example.com/m/cmd/tool.drain")}
	if !slices.Equal(got, want) {
		t.Errorf("refused (main): got %q, want %q", got, want)
	}
}

// TestKeptFrameCreatorPointerMethodRefused: a renamed pointer method's creator line prints the package path,
// (*T).m and no "(".
func TestKeptFrameCreatorPointerMethodRefused(t *testing.T) {
	t.Parallel()
	const line = "var Creator = \"created by internal/runtime.(*Runtime).requestQueued in goroutine 7\"\n"
	got := keptFrameRefused(t, "p", "Runtime.requestQueued", "requestWaiting",
		[]string{"p/p.go", runtimeMethod + line}, []string{"p/p.go", runtimeRenamed + line},
		keptEntry("p/p.go", 7, 0, `"created by internal/runtime.(*Runtime).requestQueued in goroutine 7"`))
	want := []string{frameRefusal(0, `"created by internal/runtime.(*Runtime).requestQueued in goroutine 7"`,
		"(*Runtime).requestQueued", "example.com/m/p.Runtime.requestQueued")}
	if !slices.Equal(got, want) {
		t.Errorf("refused: got %q, want %q", got, want)
	}
}

// fWorld is a package with a function f, renamed to g, and an unrenamed function fx.
const fWorld = "package p\n\nfunc f() {}\n\nfunc fx() {}\n\n"

// TestKeptFrameCreatorClosureRefused: a goroutine started inside a closure of a renamed function names the closure
// as its creator: the function's frame name and the closure's suffixes.
func TestKeptFrameCreatorClosureRefused(t *testing.T) {
	t.Parallel()
	const lines = "var Closure = \"created by p.f.func1 in goroutine 7\"\n\n" +
		"var Nested = \"created by example.com/m/p.f.func3.1\"\n"
	after := strings.Replace(fWorld, "func f()", "func g()", 1)
	got := keptFrameRefused(t, "p", "f", "g", []string{"p/p.go", fWorld + lines}, []string{"p/p.go", after + lines},
		keptEntry("p/p.go", 7, 0, `"created by p.f.func1 in goroutine 7"`),
		keptEntry("p/p.go", 9, 0, `"created by example.com/m/p.f.func3.1"`))
	want := []string{
		frameRefusal(0, `"created by p.f.func1 in goroutine 7"`, "p.f.func1", "example.com/m/p.f"),
		frameRefusal(1, `"created by example.com/m/p.f.func3.1"`, "p.f.func3.1", "example.com/m/p.f"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("refused: got %q, want %q", got, want)
	}
}

// TestKeptFrameCreatorTypeMethodRefused: a renamed type's method, or a closure inside one, names the type in its
// creator line through a pointer receiver ((*T).m) and a value receiver (.T.m).
func TestKeptFrameCreatorTypeMethodRefused(t *testing.T) {
	t.Parallel()
	const lines = "var Pointer = \"created by internal/runtime.(*recQ).run in goroutine 7\"\n\n" +
		"var Value = \"created by example.com/m/p.recQ.size.func1 in goroutine 3\"\n"
	got := keptFrameRefused(t, "p", "recQ", "recordQueue", []string{"p/p.go", recQTypes + lines},
		[]string{"p/p.go", recQTypesRenamed + lines},
		keptEntry("p/p.go", 13, 0, `"created by internal/runtime.(*recQ).run in goroutine 7"`),
		keptEntry("p/p.go", 15, 0, `"created by example.com/m/p.recQ.size.func1 in goroutine 3"`))
	want := []string{
		frameRefusal(0, `"created by internal/runtime.(*recQ).run in goroutine 7"`, "(*recQ).run",
			"example.com/m/p.recQ"),
		frameRefusal(1, `"created by example.com/m/p.recQ.size.func1 in goroutine 3"`, ".recQ.size.func1",
			"example.com/m/p.recQ"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("refused: got %q, want %q", got, want)
	}
}

// TestKeptNonFrameCreatorEqual: under f's rename, creator lines naming no frame of f are not refused: an unrenamed
// function, a longer name (p.fx), and a name going on after a "." (p.f.x).
func TestKeptNonFrameCreatorEqual(t *testing.T) {
	t.Parallel()
	const lines = "var Other = \"created by example.com/m/p.drain in goroutine 7\"\n\n" +
		"var Longer = \"created by p.fx in goroutine 7\"\n\nvar Member = \"created by p.f.x in goroutine 7\"\n"
	after := strings.Replace(fWorld, "func f()", "func g()", 1)
	got := keptFrameRefused(t, "p", "f", "g", []string{"p/p.go", fWorld + lines}, []string{"p/p.go", after + lines},
		keptEntry("p/p.go", 7, 0, `"created by example.com/m/p.drain in goroutine 7"`),
		keptEntry("p/p.go", 9, 0, `"created by p.fx in goroutine 7"`),
		keptEntry("p/p.go", 11, 0, `"created by p.f.x in goroutine 7"`))
	if len(got) != 0 {
		t.Errorf("refused: got %q, want none", got)
	}
}
