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

// What a function outside the module writes of the memory it is given, beside the index of the one argument whose.
const (
	onlyReceiver = -1
	nothing      = -2
)

// libraryWrites are the packages and functions outside the module that write nothing of the memory they are given, or
// only the receiver's or the named argument's; any other may write all of it.
var libraryWrites = map[string]int{
	"errors": nothing, "strings": nothing, "testing": nothing, "time": nothing, "unicode": nothing,
	"unicode/utf8":        nothing,
	"(*bytes.Buffer).Len": nothing, "(*bytes.Buffer).String": nothing, "(*bytes.Buffer).Write": onlyReceiver,
	"(*go/types.Config).Check": nothing, "(*os/exec.Cmd).Environ": nothing,
	"(*sync/atomic.Int32).Load": nothing, "(*sync/atomic.Int64).Load": nothing,
	"(encoding/binary.bigEndian).Uint16": nothing, "(encoding/binary.bigEndian).Uint32": nothing,
	"(encoding/binary.bigEndian).Uint64": nothing, "(encoding/binary.littleEndian).Uint16": nothing,
	"(encoding/binary.littleEndian).Uint32": nothing, "(encoding/binary.littleEndian).Uint64": nothing,
	"bytes.Clone": nothing, "bytes.Contains": nothing, "bytes.Equal": nothing, "bytes.Fields": nothing,
	"bytes.HasPrefix": nothing, "bytes.NewReader": nothing, "bytes.ReplaceAll": nothing, "bytes.Split": nothing,
	"bytes.TrimSpace": nothing, "crypto/sha256.Sum256": nothing, "encoding/hex.EncodeToString": nothing,
	"encoding/json.Marshal": nothing, "encoding/json.Unmarshal": 1, "encoding/json/v2.Marshal": nothing,
	"encoding/json/v2.Unmarshal": 1, "fmt.Errorf": nothing, "fmt.Fprint": 0, "fmt.Fprintf": 0, "fmt.Fprintln": 0,
	"fmt.Sprint": nothing, "fmt.Sprintf": nothing, "fmt.Sprintln": nothing, "maps.Clone": nothing, "maps.Copy": 0,
	"maps.Equal": nothing, "maps.Keys": nothing, "maps.Values": nothing, "os.WriteFile": nothing,
	"reflect.DeepEqual": nothing, "slices.BinarySearch": nothing, "slices.Clone": nothing, "slices.Concat": nothing,
	"slices.Contains": nothing, "slices.ContainsFunc": nothing, "slices.Equal": nothing, "slices.EqualFunc": nothing,
	"slices.Index": nothing, "slices.IndexFunc": nothing, "slices.IsSorted": nothing, "slices.Max": nothing,
	"slices.Min": nothing, "slices.Sorted": nothing, "slices.Values": nothing,
}
