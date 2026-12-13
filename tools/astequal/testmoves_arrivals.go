package main

import (
	"fmt"
	"go/types"
	"slices"
	"strings"
)

// writerRefusals judge each arriving variable whose start-up has no effect but reads a package-level variable that a
// variable's start-up in its test binary writes: the writers of what it reads that initialise before it must be the
// same, by package-relative name, in its source's binary before the move and in its destination's after it, or its
// own value may change. An arrival that reads nothing a start-up writes may land anywhere; one with an effect is
// startLastRefusals' and observedEffectRefusals'.
func (mp *moveProof) writerRefusals(arrivals []arrival) []string {
	before, after := initPlaces(mp.bc), initPlaces(mp.ac)
	jb, ja := newStartupJudge(mp.bc), newStartupJudge(mp.ac)
	var refused []string
	for _, a := range arrivals {
		bw, effectful := writersBefore(jb, before, a.before)
		aw, _ := writersBefore(ja, after, a.after)
		if effectful || slices.Equal(bw, aw) {
			continue
		}
		refused = append(refused, fmt.Sprintf("order %s -> %s: the arriving %s reads a variable a start-up writes, "+
			"and other writers initialise before it: before [%s]; after [%s]; an arriving variable that reads what a "+
			"start-up writes must have the same writers initialise before it", before[a.before].dir,
			after[a.after].dir, qualifiedName(a.after), strings.Join(bw, " "), strings.Join(aw, " ")))
	}
	return refused
}

// writersBefore are "<writer> writes <variable>" for each variable of v's test binary that initialises before v and
// whose start-up writes a package-level variable v's start-up reads, the names of v's directory's packages relative
// (dirRelative), sorted; effectful reports that v's own start-up has an effect.
func writersBefore(j *startupJudge, vars map[*types.Var]binaryVar, v *types.Var) (writers []string, effectful bool) {
	bv, held := vars[v]
	if !held {
		return nil, false
	}
	start := j.exprs(bv.info, bv.value)
	if !start.effectFree() || len(start.reads) == 0 {
		return nil, !start.effectFree()
	}
	rel := dirRelative(v)
	for w, wv := range vars {
		if wv.dir != bv.dir || wv.compare(bv.initPlace) >= 0 {
			continue
		}
		for _, e := range j.exprs(wv.info, wv.value).effects {
			if x, ok := strings.CutPrefix(e, "writes "); ok && slices.Contains(start.reads, x) {
				writers = append(writers, rel(varName(w))+" writes "+rel(x))
			}
		}
	}
	slices.Sort(writers)
	return slices.Compact(writers), false
}

// dirRelative rewrites a variable name of v's directory's packages to start with § for the package under test and
// §_test for the external test package, so the names of two directories' binaries compare.
func dirRelative(v *types.Var) func(string) string {
	base := strings.TrimSuffix(v.Pkg().Path(), "_test")
	return func(name string) string {
		if rest, ok := strings.CutPrefix(name, base+"_test."); ok {
			return "§_test." + rest
		}
		if rest, ok := strings.CutPrefix(name, base+"."); ok {
			return "§." + rest
		}
		return name
	}
}
