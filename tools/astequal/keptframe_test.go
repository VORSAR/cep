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
	// runtimeMethod is the G5-146 shape: a pointer-receiver method of Runtime, renamed to requestWaiting.
	runtimeMethod  = "package p\n\ntype Runtime struct{}\n\nfunc (r *Runtime) requestQueued() bool { return true }\n\n"
	runtimeRenamed = "package p\n\ntype Runtime struct{}\n\nfunc (r *Runtime) requestWaiting() bool { return true }\n\n"
	// runtimeFrame is line 7: the frame a lifecycle test matches against goroutine stacks.
	runtimeFrame = "var Parked = \"internal/runtime.(*Runtime).requestQueued(\"\n"
	// runtimeNotFrames are lines 7 and 9: the method's qualified spelling without the call's parenthesis, and a fmt
	// message naming the method.
	runtimeNotFrames = "var Parked = \"internal/runtime.(*Runtime).requestQueued\"\n\n" +
		"var Message = \"requestQueued = %q\"\n"
)

// TestKeptFramePointerMethodRefused is G5-146's planned kept entry: the renamed method's frame, kept, would leave the
// lifecycle tests matching a frame no goroutine prints.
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
