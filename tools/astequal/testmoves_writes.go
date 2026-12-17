package main

import (
	"fmt"
	"go/types"
	"maps"
	"slices"
)

// runWriteRefusals refuse each moved test that shares a package-level variable with another test of its source's
// binary before the move, or of its destination's after it, when one of the two reads it and the other, as it runs,
// writes it or uses it in a way this check does not follow (testmoves_writes_uses.go): the reader may no longer see a
// write, or see one now. So is a moved test beside one that sets something for the whole process. TestMain is the
// binary's harness, judged as such, and neither writes nor reads here.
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
		refused = slices.Concat(refused, b.refusals(at, mv.from, before), b.processRefusals(at, mv.from, before),
			a.refusals(at, mv.to, after), a.processRefusals(at, mv.to, after))
	}
	return refused
}

// runWrites judges what the tests of one side write and read when they run.
type runWrites struct {
	r     *runReader
	code  map[string]*testCode       // a test → the code it may run, once asked for
	reads map[string]map[string]bool // a test → the variables it reads, once asked for
	names map[string]map[string]bool // a test → the variables it reads or sets, once asked for
}

func newRunWrites(c *typeCheckedSide) *runWrites {
	return &runWrites{r: newRunReader(c), code: map[string]*testCode{}, reads: map[string]map[string]bool{},
		names: map[string]map[string]bool{}}
}

// codeOf is the code the test may run, gathered once.
func (w *runWrites) codeOf(test string) *testCode {
	if w.code[test] == nil {
		w.code[test] = newTestCode(w.r, test)
	}
	return w.code[test]
}

// written is how the test's code writes the variable v, "" when it only reads it.
func (w *runWrites) written(test, v string) string { return w.codeOf(test).written(v) }

// refusals refuse each variable one of the moved tests, which dir's test binary holds at this side, writes and another
// test of that binary reads, naming the first such test; and each a moved test reads and a test that is not moved
// writes, naming the first such writer.
func (w *runWrites) refusals(at, dir string, moved []string) []string {
	var refused []string
	for _, test := range moved {
		for _, v := range slices.Sorted(maps.Keys(w.named(test))) {
			other := w.reader(v, dir, test)
			if other == "" {
				continue
			}
			if how := w.written(test, v); how != "" {
				refused = append(refused, fmt.Sprintf("%s%s %s, and %s, in %s's test binary, reads %s; a moved test may "+
					"write a package-level variable, or use one in a way this check does not follow, only when no other "+
					"test of its source's or its destination's binary reads it", at, test, how, other, dir, v))
			}
		}
		for _, v := range slices.Sorted(maps.Keys(w.read(test))) {
			for _, other := range w.r.tests[dir] {
				if slices.Contains(moved, other) || !w.named(other)[v] {
					continue
				}
				if how := w.written(other, v); how != "" {
					refused = append(refused, fmt.Sprintf("%s%s reads %s, and %s, in %s's test binary, %s; a moved test "+
						"may read a package-level variable only when no test its source's binary keeps or its "+
						"destination's holds writes it, or uses it in a way this check does not follow", at, test, v, other,
						dir, how))
					break
				}
			}
		}
	}
	return refused
}

// reader is the first test of dir's binary, other than test, that reads the variable v; "" for none.
func (w *runWrites) reader(v, dir, test string) string {
	for _, other := range w.r.tests[dir] {
		if other != test && w.read(other)[v] {
			return other
		}
	}
	return ""
}

// read are the package-level variables the test's code reads: those it names other than to set them, and those whose
// memory these may refer to.
func (w *runWrites) read(test string) map[string]bool {
	if w.reads[test] == nil {
		w.reads[test] = w.r.allHolding(w.r.reached(test), func(rc *runCode) []string { return rc.reads })
	}
	return w.reads[test]
}

// named is read with the variables the code only sets.
func (w *runWrites) named(test string) map[string]bool {
	if w.names[test] == nil {
		w.names[test] = w.r.allHolding(w.r.reached(test), func(rc *runCode) []string {
			return slices.Collect(maps.Keys(rc.vars))
		})
	}
	return w.names[test]
}

// codeName is a function's or a variable's name in a refusal.
func codeName(obj types.Object) string {
	if fn, ok := obj.(*types.Func); ok {
		return fn.FullName()
	}
	return varName(obj)
}
