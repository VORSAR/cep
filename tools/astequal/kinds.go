package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
)

// mapKind is a map's one kind (the rename map's rule 19). A schema-1 map is kindRename.
type mapKind int

const (
	kindRename     mapKind = iota // go, py, files, packages, or literals alone
	kindMove                      // Go moves
	kindPyMove                    // Python moves: renamecheck's, refused here
	kindSplit                     // Python moves with split and the inherited runs they remove: renamecheck's
	kindMerge                     // merges
	kindRemoval                   // removed
	kindBodyChange                // changed
	kindReanchor                  // edits on gate/nets.json alone
)

// kindNames are the kinds' names as the refusals print them, by mapKind.
var kindNames = [...]string{"rename", "move", "move", "split", "merge", "removal", "body change", "re-anchor"}

// String is the kind's name as the refusals print it.
func (k mapKind) String() string { return kindNames[k] }

// kind returns the map's kind; the loader's rule 19 has already refused a map of two.
func (m *renameMap) kind() mapKind {
	switch {
	case m.schema != 2:
		return kindRename
	case m.isReanchor():
		return kindReanchor
	case m.allMovesSplit():
		return kindSplit
	case slices.ContainsFunc(m.moves, testMove.isPyMove):
		return kindPyMove
	case len(m.moves) > 0:
		return kindMove
	case len(m.merges) > 0:
		return kindMerge
	case len(m.removed) > 0:
		return kindRemoval
	case len(m.changed) > 0:
		return kindBodyChange
	}
	return kindRename
}

// pythonMapRefusal refuses a schema-2 map of a kind other than rename that names Python: gate/bench/renamecheck.py
// proves it.
const pythonMapRefusal = "a Python map is renamecheck's"

// renameOutcome is a map's verdict with the kind that proved it and, for a kind other than rename, the lines its proof
// prints with exit 0 in place of the rename counts.
type renameOutcome struct {
	verdict
	kind    mapKind
	printed []string
}

// printOutcome prints a rename map's verdict with its schema-2 lines first, on every exit, as printRenameVerdict
// prints the rest; another kind's refused or differing verdict as printRenameVerdict does, and at exit 0 its own
// lines (the reviewers' read lines, then the kind's) in place of the rename counts.
func printOutcome(o renameOutcome, stdout io.Writer) int {
	lines := o.printed
	if o.kind != kindRename {
		if len(o.refused) > 0 || len(o.differ) > 0 {
			return printRenameVerdict(o.verdict, stdout)
		}
		lines = slices.Concat(o.read, o.printed)
	}
	for _, line := range lines {
		_, _ = fmt.Fprintln(stdout, "astequal:", line)
	}
	if o.kind == kindRename {
		return printRenameVerdict(o.verdict, stdout)
	}
	return 0
}

// bothSides keeps, of two sides' files, those both hold: the files whose directive lists a kind compares.
func bothSides(before, after map[string]*ast.File) (map[string]*ast.File, map[string]*ast.File) {
	maps.DeleteFunc(before, func(name string, _ *ast.File) bool { return after[name] == nil })
	maps.DeleteFunc(after, func(name string, _ *ast.File) bool { return before[name] == nil })
	return before, after
}

// exemptions are what a kind's own steps have proven, so the whole compare skips them: declarations (canonical keys)
// that may be absent after, added after, or differ; the added or deleted _test.go files every declaration of which is
// accounted for; the symbolic-key rewrite of the before side (a move's closure map, a merge's drop → keep); the keys
// left out of both sides' orders; and the order refusals the kind's own steps found.
type exemptions struct {
	absentAfter, addedAfter, mayDiffer map[string]bool // canonical declaration keys, "<ctx>: <decl key>"
	absentObjects, addedObjects        []types.Object  // declarations absent after or added after, by object
	accounted                          map[string]bool // repo paths
	beforeKey                          func(string) string
	// orderSkip holds the symbolic keys left out of both sides' orders: the test functions a kind moves, removes or
	// lists, and the package-level variables a move brings into a package (judged by orderRefused instead).
	orderSkip map[string]bool
	// orderRefused are order and start-up refusals the kind's own steps found (a move's arriving variables
	// initialising in another order than in their source, a start-up effect or an import's start-up a test may
	// observe move), judged with the order check: a refusal only when nothing differs.
	orderRefused []string
}

// kindSteps is one kind's own proof: its exemptions for the whole compare, the lines it prints with exit 0 too, its
// differing lines and its refusals.
type kindSteps func(bc, ac *typeCheckedSide, before, after side, m *renameMap) (
	ex exemptions, printed, differ, refused []string)

// kindStepsOf is each Go kind's own proof.
var kindStepsOf = map[mapKind]kindSteps{
	kindMove:       compareTestMoves,
	kindMerge:      compareMerges,
	kindRemoval:    compareRemovals,
	kindBodyChange: compareChanged,
	kindReanchor:   compareReanchor,
}

// compareKindSides proves a schema-2 map of one kind other than rename: both sides type-checked with one file set, the
// kind's own steps, the other changed files judged by v1's rules with the kind's added and deleted test files taken
// out, and one canonical compare of every directory holding a changed .go file under the kind's exemptions. Refusals
// print first (exit 2); differing lines are exit 1.
func compareKindSides(before, after side, m *renameMap, fset *token.FileSet) (renameOutcome, error) {
	k := m.kind()
	if _, isPy := m.languages(); isPy || k == kindPyMove || k == kindSplit {
		return renameOutcome{refused: []string{pythonMapRefusal}, kind: k}, nil
	}
	if refused := kindPathRefusals(m, slices.Concat(before.changed, after.changed),
		changedProduction(before, after)); len(refused) > 0 {
		return renameOutcome{refused: refused, kind: k}, nil
	}
	before.fileSet, after.fileSet = fset, fset
	bc, err := checkSide(before, fset)
	if err != nil {
		return renameOutcome{}, err
	}
	ac, err := checkSide(after, fset)
	if err != nil {
		return renameOutcome{}, err
	}
	return proveKind(bc, ac, before, after, m), nil
}

// proveKind is compareKindSides once both sides type-check: a Go literal refused, the kind's own steps, the other
// changed files, and the compare under the kind's exemptions, whose differing run order, and a change of what a test
// binary links that its tests may observe (binaries.importRefusals), is a refusal only when nothing differs.
func proveKind(bc, ac *typeCheckedSide, before, after side, m *renameMap) renameOutcome {
	k := m.kind()
	if refused := goLiteralKindRefusals(m); len(refused) > 0 {
		return renameOutcome{refused: refused, kind: k}
	}
	changed := slices.Concat(before.changed, after.changed)
	directives := directiveListDiffers(bothSides(changedGoFiles(bc, changed), changedGoFiles(ac, changed)))
	ex, printed, differ, refused := kindStepsOf[k](bc, ac, before, after, m)
	if len(refused) > 0 {
		ex.accounted = oneSidedTestFiles(before, after)
	}
	others := judgeKindOtherFiles(before, after, m, ex.accounted)
	refused = slices.Concat(refused, others.refused, staleProofRefusals(before, after),
		regeneratedRefusals(k, before, after, m),
		minWantsPairRefusals(before.files[registryPath], before.files[lawFilePath], m.edits))
	if len(refused) > 0 {
		return renameOutcome{refused: refused, kind: k}
	}
	ex.orderRefused = append(ex.orderRefused, binaries{k, before, after}.importRefusals()...)
	compareDiffer, orderRefused := compareUnderExemptions(bc, ac, before, after, ex)
	differ = slices.Concat(differ, compareDiffer, others.differ, directives)
	if len(differ) == 0 && len(orderRefused) > 0 {
		return renameOutcome{refused: orderRefused, kind: k}
	}
	return renameOutcome{differ: differ, read: others.read, kind: k, printed: printed}
}

// oneSidedTestFiles are the changed _test.go files that one side alone has, a test's data left out. A kind whose steps
// refuse has accounted for none of them yet, so nothing tells which its map does not explain.
func oneSidedTestFiles(before, after side) map[string]bool {
	files := map[string]bool{}
	for _, p := range slices.Concat(before.changed, after.changed) {
		if strings.HasSuffix(p, "_test.go") && !isGoldenOrTestdata(p) && before.tracked[p] != after.tracked[p] {
			files[p] = true
		}
	}
	return files
}

// compareKindRevisions is compareKindSides for the adapter: a type error names its revision, and the refusals name the
// two revisions, revs before and after.
func compareKindRevisions(b, a side, m *renameMap, fset *token.FileSet, revs [2]string) (renameOutcome, error) {
	v, err := compareKindSides(b, a, m, fset)
	if err != nil {
		return renameOutcome{}, renamesErrorAt(err, b, revs[0], revisionName(revs[1]))
	}
	nameRevisions(v.refused, revs[0], revs[1])
	return v, nil
}

// kindPathRefusals is step 1 of every kind but a rename: every changed .go path is a test file, production
// (changedProduction) is empty, and no rename map but the map being proven (m.path) changes; a re-anchor changes
// gate/nets.json and its own map only.
func kindPathRefusals(m *renameMap, changed, production []string) []string {
	k := m.kind()
	var refused []string
	for _, p := range slices.Compact(slices.Sorted(slices.Values(changed))) {
		switch {
		case p == m.path:
		case k == kindReanchor:
			if p != netsFile {
				refused = append(refused, fmt.Sprintf("re-anchor: %s is not %s or its map", p, netsFile))
			}
		case isUnderMapDir(p):
			refused = append(refused, fmt.Sprintf("%s: %s is a rename map; a %s commit changes no map but its own",
				k, p, k))
		case strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go"), slices.Contains(production, p):
			refused = append(refused, fmt.Sprintf("%s: %s is not a test file; a %s changes test files only", k, p, k))
		}
	}
	return refused
}

// goLiteralKindRefusals refuses a literals entry on a .go file: the kind pipeline applies no Go literal, so a Go string
// changes only in a rename or string-only commit; a literal on a data file is rule T's.
func goLiteralKindRefusals(m *renameMap) []string {
	var refused []string
	for i, l := range m.literals {
		if strings.HasSuffix(l.file, ".go") {
			refused = append(refused, fmt.Sprintf(
				"literals[%d]: a Go literal changes only in a rename or string-only commit", i))
		}
	}
	return refused
}

// regeneratedRefusals refuses a changed path whose v1 rule is G (api/exports.golden) or R (a regenerated golden): it
// is regenerated only in a rename commit.
func regeneratedRefusals(k mapKind, before, after side, m *renameMap) []string {
	changed := slices.Compact(slices.Sorted(slices.Values(slices.Concat(before.changed, after.changed))))
	kinds := changedFileRules(changed, m, "", before, after)
	var refused []string
	for _, p := range changed {
		if kinds[p] == changedFileRuleG || kinds[p] == changedFileRuleR {
			refused = append(refused, fmt.Sprintf("%s: %s is regenerated only in a rename commit", k, p))
		}
	}
	return refused
}

// judgeKindOtherFiles is judgeOtherFiles with the added and deleted _test.go files and the plant files the kind
// accounts for taken out of both sides' changed lists, so unpairedPaths refuses only a path the map does not explain;
// every other path is judged by v1's rule for it, the map being proven as the map (step 1 refused any other).
func judgeKindOtherFiles(before, after side, m *renameMap, accounted map[string]bool) otherFilesJudgement {
	drop := func(p string) bool { return accounted[p] }
	before.changed = slices.DeleteFunc(slices.Clone(before.changed), drop)
	after.changed = slices.DeleteFunc(slices.Clone(after.changed), drop)
	return judgeOtherFiles(before, after, m)
}

// compareUnderExemptions is compareRewritten's compare for a schema-2 kind: the directories holding a changed .go file,
// both sides rewritten to symbolic keys (the before side's then passed through ex.beforeKey), the canonical forms with
// the exempt declarations taken out, non-blank imports not compared (each side's type check already holds every import
// used), and compareCanon on the rest; a differing order of what ex.orderSkip leaves, and each of ex.orderRefused, is
// a refusal when nothing else differs.
func compareUnderExemptions(bc, ac *typeCheckedSide, before, after side, ex exemptions) (differ, refused []string) {
	dirs := comparedPackageDirs(bc, slices.Concat(before.changed, after.changed), nil)
	b := rewriteToSymbolicKeys(bc, newSymbolicKeyer(bc, map[string]string{}), dirs)
	a := rewriteToSymbolicKeys(ac, newSymbolicKeyer(ac, map[string]string{}), dirs)
	remapKeys(b, ex.beforeKey)
	refused = slices.Sorted(slices.Values(slices.Concat(kindOrderRefusals(b, a, dirs, ex.orderSkip), ex.orderRefused)))
	bHeads, aHeads := fileHeads(b), fileHeads(a)
	absent, added := declKeysHolding(b, ex.absentObjects), declKeysHolding(a, ex.addedObjects)
	bForm, aForm := b.canonicalForm(before), a.canonicalForm(after)
	for _, form := range []map[string]string{bForm, aForm} {
		maps.DeleteFunc(form, func(key, _ string) bool {
			return ex.absentAfter[key] || ex.addedAfter[key] || ex.mayDiffer[key] || absent[key] || added[key] ||
				isComparedImportFree(key)
		})
	}
	excuseAccountedHeads(bForm, aForm, bHeads, aHeads, ex.accounted)
	keys, _ := compareCanon(bForm, aForm)
	for _, key := range keys {
		differ = append(differ, key+" differs")
		differ = append(differ, renamedIdentifierLines(bc.fset, b, a, key)...)
	}
	return differ, refused
}

// remapKeys sets each rewritten identifier of r, and each key its keyer gives (which the run orders read), to
// beforeKey of its key, or of each when it names several objects; a nil beforeKey is the identity.
func remapKeys(r *rewrittenSide, beforeKey func(string) string) {
	if beforeKey == nil {
		return
	}
	for id := range r.oldSpellings {
		keys := strings.Split(id.Name, keySeparator)
		for i := range keys {
			keys[i] = beforeKey(keys[i])
		}
		id.Name = strings.Join(keys, keySeparator)
	}
	for obj, key := range r.keyer.keys {
		r.keyer.keys[obj] = beforeKey(key)
	}
	r.decls = map[string]ast.Node{}
	r.indexDecls()
}

// declKeysHolding are the canonical declaration keys of r whose declaration or spec holds one of objs.
func declKeysHolding(r *rewrittenSide, objs []types.Object) map[string]bool {
	keys := map[string]bool{}
	for key, node := range r.decls {
		holds := func(obj types.Object) bool { return node.Pos() <= obj.Pos() && obj.Pos() < node.End() }
		if slices.ContainsFunc(objs, holds) {
			keys[key] = true
		}
	}
	return keys
}

// isComparedImportFree reports an import key the kinds' compare leaves out: every import but a blank or a dot one,
// whose effect (an init, the names it brings into scope) the type check does not hold.
func isComparedImportFree(key string) bool {
	_, rest, ok := strings.Cut(key, ": import ")
	return ok && !strings.HasSuffix(rest, " as _") && !strings.HasSuffix(rest, " as .")
}

// fileHeads maps each compared file of r to its head line as the canonical form writes it ("package <name> in
// <context>"), read before canonicalForm strips the file's comments.
func fileHeads(r *rewrittenSide) map[string]string {
	heads := map[string]string{}
	for _, name := range r.names {
		f := r.side.files[name]
		build, _ := fileDirectives(f)
		heads[name] = "package " + f.Name.Name + " in " + fileContext(name, f.Name.Name, build)
	}
	return heads
}

// excuseAccountedHeads takes a directory's head key out of both forms when every head line present at one side only
// names files of that side every one of which is accounted: a test package added or emptied by the kind.
func excuseAccountedHeads(bForm, aForm map[string]string, bHeads, aHeads map[string]string, accounted map[string]bool) {
	keys := slices.AppendSeq(slices.Collect(maps.Keys(bForm)), maps.Keys(aForm))
	for _, key := range slices.Compact(slices.Sorted(slices.Values(keys))) {
		dir, isHead := strings.CutSuffix(key, headKey)
		if !isHead || bForm[key] == aForm[key] {
			continue
		}
		bLines, aLines := headLines(bForm[key]), headLines(aForm[key])
		if onlyAccounted(dir, bLines, aLines, bHeads, accounted) && onlyAccounted(dir, aLines, bLines, aHeads, accounted) {
			delete(bForm, key)
			delete(aForm, key)
		}
	}
}

// headLines is a head key's text as a set of its lines; an empty text has none.
func headLines(text string) map[string]bool {
	lines := map[string]bool{}
	for line := range strings.SplitSeq(text, "\n") {
		if line != "" {
			lines[line] = true
		}
	}
	return lines
}

// onlyAccounted reports whether every line of lines that other lacks names files of dir (by heads) every one of which
// is accounted.
func onlyAccounted(dir string, lines, other map[string]bool, heads map[string]string, accounted map[string]bool) bool {
	for line := range lines {
		if other[line] {
			continue
		}
		for name, head := range heads {
			if path.Dir(name) == dir && head == line && !accounted[name] {
				return false
			}
		}
	}
	return true
}

// kindOrderRefusals is orderRefusals with the keys of skip (test functions, arriving variables) left out of both
// sides' orders, and each side's order-free variables (orderFreeEntries) out of its initialisation order: "package <p>:
// <kind> order differs" per package and kind, sorted.
func kindOrderRefusals(b, a *rewrittenSide, dirs, skip map[string]bool) []string {
	before, after := b.packageOrders(dirs), a.packageOrders(dirs)
	freeBefore, freeAfter := b.orderFreeEntries(dirs), a.orderFreeEntries(dirs)
	var refused []string
	for _, cu := range b.side.units {
		afterOrders, held := after[cu.unit.variant]
		if !held {
			continue
		}
		for i, kind := range orderedKinds { // no test function's key is a variable's
			if !slices.Equal(relaxedOrder(before[cu.unit.variant][i], skip, freeBefore),
				relaxedOrder(afterOrders[i], skip, freeAfter)) {
				refused = append(refused, fmt.Sprintf("package %s: %s order differs", cu.unit.path, kind))
			}
		}
	}
	slices.Sort(refused)
	return slices.Compact(refused)
}

// relaxedOrder is an order with the entries of skip and the order-free ones left out.
func relaxedOrder(keys []string, skip, free map[string]bool) []string {
	return slices.DeleteFunc(slices.Clone(keys), func(key string) bool { return free[key] || skippedEntry(key, skip) })
}

// skippedEntry reports whether skip holds an order entry, or every key of an initialisation-order entry, which joins
// with "," the keys of the variables one initialiser sets (a var spec of several names moves whole).
func skippedEntry(entry string, skip map[string]bool) bool {
	return skip[entry] || !slices.ContainsFunc(strings.Split(entry, ","), func(key string) bool { return !skip[key] })
}

// isLiteralsOnly reports a string-only commit's map: literals and no rename-group key, so each listed literal edit is
// itself the change it allows.
func (m *renameMap) isLiteralsOnly() bool { return len(m.literals) > 0 && !m.hasGroupKey() }
