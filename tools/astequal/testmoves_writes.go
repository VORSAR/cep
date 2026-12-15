package main

import (
	"fmt"
	"go/types"
	"maps"
	"slices"
)

// runWriteRefusals refuse each moved test that shares a package-level variable with another test of its source's
// binary before the move, or of its destination's after it, when one of the two writes it as it runs and the other
// reads it: the reader no longer sees the write, or sees it now. TestMain is the binary's harness, judged as such, and
// neither writes nor reads here.
func (mp *moveProof) runWriteRefusals() []string {
	var refused []string
	b, a := newRunWrites(mp.bc), newRunWrites(mp.ac)
	for i, mv := range mp.m.moves {
		var before, after []string
		for _, p := range mp.pairs {
			if p.move == i && !p.copied && p.before != nil && p.after != nil && isRunTestName(p.before.Name()) {
				before, after = append(before, b.r.k.key(p.before)), append(after, a.r.k.key(p.after))
			}
		}
		at := fmt.Sprintf("writes %s -> %s: ", mv.from, mv.to)
		refused = append(refused, b.refusals(at, mv.from, before)...)
		refused = append(refused, a.refusals(at, mv.to, after)...)
	}
	return refused
}

// runWrites judges what the tests of one side write and read when they run.
type runWrites struct {
	r      *runReader
	writes map[string]map[string]string // a test → the variables it writes, each with how, once judged
	reads  map[string]map[string]bool   // a test → the variables it reads, once judged
}

func newRunWrites(c *typeCheckedSide) *runWrites {
	return &runWrites{r: newRunReader(c), writes: map[string]map[string]string{}, reads: map[string]map[string]bool{}}
}

// refusals refuse each variable one of the moved tests, which dir's test binary holds at this side, writes and another
// test of that binary reads, naming the first such test; and each a moved test reads and a test that is not moved
// writes, naming the first such writer.
func (w *runWrites) refusals(at, dir string, moved []string) []string {
	var refused []string
	for _, test := range moved {
		for _, v := range slices.Sorted(maps.Keys(w.written(test))) {
			for _, other := range w.r.tests[dir] {
				if other != test && w.read(other)[v] {
					refused = append(refused, fmt.Sprintf("%s%s %s, and %s, in %s's test binary, reads %s; a moved test "+
						"may write a package-level variable only when no other test of its source's or its destination's "+
						"binary reads it", at, test, w.written(test)[v], other, dir, v))
					break
				}
			}
		}
		for _, v := range slices.Sorted(maps.Keys(w.read(test))) {
			for _, other := range w.r.tests[dir] {
				if how := w.written(other)[v]; how != "" && !slices.Contains(moved, other) {
					refused = append(refused, fmt.Sprintf("%s%s reads %s, and %s, in %s's test binary, %s; a moved test "+
						"may read a package-level variable only when no test its source's binary keeps or its "+
						"destination's holds writes it", at, test, v, other, dir, how))
					break
				}
			}
		}
	}
	return refused
}

// read are the package-level variables the test's code reads: those it names other than to set them, and those the
// initialisers of these name, whose memory they may hold.
func (w *runWrites) read(test string) map[string]bool {
	if w.reads[test] == nil {
		var named []string
		for _, rc := range w.r.reached(test) {
			named = append(named, rc.reads...)
		}
		w.reads[test] = w.r.holding(named...)
	}
	return w.reads[test]
}

// written are the package-level variables the test's code writes, each with the first way it does: its test-file code
// judged with what its locals may hold (aliases), a production function's by the variables its own code names and the
// parameters it writes behind (testmoves_writes_prod.go).
func (w *runWrites) written(test string) map[string]string {
	if w.writes[test] != nil {
		return w.writes[test]
	}
	a := &aliases{r: w.r, held: map[string]map[string]bool{}, cut: map[string]bool{}, written: map[string]string{}}
	for _, rc := range w.r.reached(test) {
		if rc.isTest {
			a.code = append(a.code, rc)
			continue
		}
		for v := range w.r.ownWrites(rc) {
			a.wrote("runs "+codeName(rc.obj)+", which writes "+v, map[string]bool{v: true})
		}
	}
	a.solve()
	w.writes[test] = a.written
	return a.written
}

// codeName is a function's or a variable's name in a refusal.
func codeName(obj types.Object) string {
	if fn, ok := obj.(*types.Func); ok {
		return fn.FullName()
	}
	return varName(obj)
}

// writesNothing are the packages and functions outside the module that write none of the memory they are given, or,
// for false, only their receiver's.
var writesNothing = map[string]bool{
	"errors": true, "strings": true, "testing": true, "time": true, "unicode": true, "unicode/utf8": true,
	"(*bytes.Buffer).Len": true, "(*bytes.Buffer).String": true, "(*bytes.Buffer).Write": false,
	"(*go/types.Config).Check": true, "(*os/exec.Cmd).Environ": true,
	"(*sync/atomic.Int32).Load": true, "(*sync/atomic.Int64).Load": true,
	"bytes.Clone": true, "bytes.Contains": true, "bytes.Equal": true, "bytes.Fields": true, "bytes.HasPrefix": true,
	"bytes.NewReader": true, "bytes.ReplaceAll": true, "bytes.Split": true, "encoding/json.Marshal": true,
	"encoding/json/v2.Marshal": true, "fmt.Errorf": true, "fmt.Sprint": true, "fmt.Sprintf": true,
	"fmt.Sprintln": true, "maps.Clone": true, "maps.Equal": true, "maps.Keys": true, "maps.Values": true,
	"os.WriteFile": true, "reflect.DeepEqual": true, "slices.Clone": true, "slices.Concat": true,
	"slices.Contains": true, "slices.ContainsFunc": true, "slices.Equal": true, "slices.EqualFunc": true,
	"slices.Index": true, "slices.IndexFunc": true, "slices.IsSorted": true, "slices.Max": true,
	"slices.Min": true, "slices.Sorted": true, "slices.Values": true,
}
