package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"path"
	"slices"
	"strings"
)

// observedEffectRefusals judge each variable a move brings into another directory whose start-up has an effect
// (startupJudge): the move changes which test binary runs the effect, so it is refused unless nothing can observe the
// change, that is unless no test ran in the destination's binary before the move and, for a moved variable (not a
// copy, whose from stays), no test stays in the source's binary after it. Each refusal names the effect and the first
// such test.
func (mp *moveProof) observedEffectRefusals(arrivals []arrival) []string {
	before, after := initPlaces(mp.bc), initPlaces(mp.ac)
	jb, ja := newStartupJudge(mp.bc), newStartupJudge(mp.ac)
	const rule = "; a variable with a start-up effect moves only when no test stays in its source's binary and none " +
		"runs in its destination's before the move"
	var refused []string
	for _, a := range arrivals {
		from, to := varDir(mp.bc, a.before), varDir(mp.ac, a.after)
		if from == to {
			continue
		}
		at := fmt.Sprintf("start-up %s -> %s: ", from, to)
		if effect := firstEffect(ja, after, a.after); effect != "" {
			if test := firstTestIn(mp.bc, to); test != "" {
				refused = append(refused, fmt.Sprintf("%sthe arriving %s has a start-up effect (%s) and %s's test "+
					"binary already runs %s%s", at, qualifiedName(a.after), effect, to, test, rule))
			}
		}
		if effect := firstEffect(jb, before, a.before); effect != "" && !a.copied {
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

// firstEffect is the first effect of v's start-up; "" when v has no initialiser or its start-up has no effect.
func firstEffect(j *startupJudge, vars map[*types.Var]binaryVar, v *types.Var) string {
	bv, held := vars[v]
	if !held {
		return ""
	}
	if start := j.exprs(bv.info, bv.value); !start.effectFree() {
		return start.effects[0]
	}
	return ""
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
