package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"path"
	"slices"
	"strings"
)

// observedEffectRefusals judge each variable a move brings into another directory that registers a flag, the one
// start-up effect the precondition allows: the move changes which test binary knows the flag, so it is refused unless
// nothing can observe the change, that is unless no test ran in the destination's binary before the move and, for a
// moved variable (not a copy, whose from stays), no test stays in the source's binary after it. Each refusal names the
// registering call and the first such test.
func (mp *moveProof) observedEffectRefusals(arrivals []arrival) []string {
	before, after := initPlaces(mp.bc), initPlaces(mp.ac)
	const rule = "; a variable with a start-up effect moves only when no test stays in its source's binary and none " +
		"runs in its destination's before the move"
	var refused []string
	for _, a := range arrivals {
		from, to := varDir(mp.bc, a.before), varDir(mp.ac, a.after)
		if from == to {
			continue
		}
		at := fmt.Sprintf("start-up %s -> %s: ", from, to)
		if effect := registeredFlag(after[a.after]); effect != "" {
			if test := firstTestIn(mp.bc, to); test != "" {
				refused = append(refused, fmt.Sprintf("%sthe arriving %s has a start-up effect (%s) and %s's test "+
					"binary already runs %s%s", at, qualifiedName(a.after), effect, to, test, rule))
			}
		}
		if effect := registeredFlag(before[a.before]); effect != "" && !a.copied {
			if test := firstTestIn(mp.ac, from); test != "" {
				refused = append(refused, fmt.Sprintf("%sthe departing %s had a start-up effect (%s) and %s's test "+
					"binary still runs %s%s", at, qualifiedName(a.before), effect, from, test, rule))
			}
		}
	}
	return refused
}

// varDir is the module-relative directory of the file declaring v at the side c.
func varDir(c *typeCheckedSide, v *types.Var) string {
	return path.Dir(c.fset.Position(v.Pos()).Filename)
}

// registeredFlag is the call with which a variable's initialiser registers a flag ("calls flag.Bool"); "" for another
// initialiser or none. The precondition allows a registration only as a whole initialiser, and of package flag's other
// functions only NewFlagSet, which registers nothing.
func registeredFlag(bv binaryVar) string {
	call, ok := ast.Unparen(bv.value).(*ast.CallExpr)
	if !ok {
		return ""
	}
	fn := calledFunc(bv.info, &ast.CallExpr{Fun: ast.Unparen(call.Fun)})
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "flag" || fn.Name() == "NewFlagSet" {
		return ""
	}
	return "calls " + fn.FullName()
}

// firstTestIn is the first, by name, of the tests, benchmarks, fuzz targets and examples go test finds in dir's test
// files at the side c; "" for none.
func firstTestIn(c *typeCheckedSide, dir string) string {
	var tests []string
	for name, f := range c.files {
		if path.Dir(name) != dir || !strings.HasSuffix(name, "_test.go") {
			continue
		}
		for _, decl := range f.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Recv == nil && isRunTestName(fd.Name.Name) {
				tests = append(tests, fd.Name.Name)
			}
		}
	}
	if len(tests) == 0 {
		return ""
	}
	return slices.Min(tests)
}
