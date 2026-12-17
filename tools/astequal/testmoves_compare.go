package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"slices"
	"strings"
)

// movedPair is one moved or copied declaration of a move: the map's path for it, its after path, and its object at
// each side, which proveTestMoves refuses where the side does not declare it (unfoundRefusals).
type movedPair struct {
	at              string // the refusal prefix, "moves[<i>]: decls[<j>]:" or "moves[<i>]: copies[<j>]:"
	path, afterPath string
	before, after   types.Object
	copied          bool
	move            int // the index of its move in the map
}

// String is a test object path in the map's grammar: [<dir>/]<package>.<Name>[.<Member>].
func (o testObject) String() string {
	s := o.place() + "." + o.name
	if o.member != "" {
		s += "." + o.member
	}
	return s
}

// resolvedMovePairs are move i's moved declarations and copies resolved at both sides; a declaration's after place is
// the one package of to declaring it.
func resolvedMovePairs(bc, ac *typeCheckedSide, i int, mv testMove) []movedPair {
	var pairs []movedPair
	for j, d := range mv.decls {
		o, ok := parseTestObject(d)
		if !ok {
			continue
		}
		p := movedPair{at: fmt.Sprintf("moves[%d]: decls[%d]:", i, j), path: d, before: lookupTestObject(bc, o),
			move: i}
		if pkgs := packagesDeclaring(ac, mv.to, o); len(pkgs) == 1 {
			to := testObject{dir: mv.to, pkg: pkgs[0], name: o.name, member: o.member}
			p.afterPath, p.after = to.String(), lookupTestObject(ac, to)
		}
		pairs = append(pairs, p)
	}
	for j, cp := range mv.copies {
		from, okFrom := parseTestObject(cp.from)
		to, okTo := parseTestObject(cp.to)
		if okFrom && okTo {
			pairs = append(pairs, movedPair{at: fmt.Sprintf("moves[%d]: copies[%d]:", i, j), path: cp.from,
				afterPath: cp.to, before: lookupTestObject(bc, from), after: lookupTestObject(ac, to), copied: true,
				move: i})
		}
	}
	return pairs
}

// closureMap is κ: each moved or copied declaration's before key read as its after key, and every key under it (a
// member after '.', a local after '#') likewise; any other key is itself.
type closureMap map[string]string

// apply is κ of key: the longest mapped prefix ending at a '.' or '#' boundary, or the whole key.
func (k closureMap) apply(key string) string {
	if to, ok := k[key]; ok {
		return to
	}
	for i := len(key) - 1; i > 0; i-- {
		if key[i] != '.' && key[i] != '#' {
			continue
		}
		if to, ok := k[key[:i]]; ok {
			return to + key[i:]
		}
	}
	return key
}

// closureInto is κ as a declaration that lands in the package dest reads it: the moves may copy one declaration into
// several packages, and there the copy in dest is meant.
func closureInto(dest *types.Package, pairs []movedPair, kb, ka *symbolicKeyer) closureMap {
	kappa := closureMap{}
	for _, lands := range []bool{false, true} { // those that land in dest last, over any other copy of theirs
		for _, p := range pairs {
			if p.before != nil && p.after != nil && (p.after.Pkg().Path() == dest.Path()) == lands {
				kappa[kb.key(p.before)] = ka.key(p.after)
			}
		}
	}
	return kappa
}

// moveProof is one map's Go moves at both sides: the sides, their keyers and the resolved pairs.
type moveProof struct {
	bc, ac        *typeCheckedSide
	before, after side
	kb, ka        *symbolicKeyer
	m             *renameMap
	pairs         []movedPair
	usesB         *textReader // follows the texts of the moved code
}

// proveTestMoves is K5's proof as far as it is built: both resolutions, what the moved code reaches,
// the name it lands on, the pairwise compare and the exemptions the whole compare takes.
func proveTestMoves(bc, ac *typeCheckedSide, before, after side, m *renameMap) (
	ex exemptions, printed, differ, refused []string) {
	mp := &moveProof{bc: bc, ac: ac, before: before, after: after, m: m,
		kb: newSymbolicKeyer(bc, map[string]string{}), ka: newSymbolicKeyer(ac, map[string]string{})}
	for i, mv := range m.moves {
		mp.pairs = append(mp.pairs, resolvedMovePairs(bc, ac, i, mv)...)
	}
	for _, p := range mp.pairs {
		refused = append(refused, unfoundRefusals(bc, ac, p)...)
	}
	if len(refused) > 0 {
		return exemptions{}, nil, nil, refused
	}
	movedNodes, copied := declNodes(bc, mp.pairs), copiedFroms(m)
	run := newRunReader(bc)
	mp.usesB = newTextReader(run, movedNodes)
	places := movedPlaces(run, mp.pairs)
	for _, p := range mp.pairs {
		refused = append(refused, reachRefusals(bc, mp.kb, p, movedNodes)...)
		refused = append(refused, embedRefusal(bc, p))
		refused = append(refused, directoryRefusals(bc, p, before.tracked, mp.usesB)...)
		refused = append(refused, places.refusals(p)...)
		if !p.copied {
			refused = append(refused, landingRefusal(bc, p))
		} else {
			refused = append(refused, copyUseRefusal(ac, p, copied[p.move]))
		}
	}
	for i, mv := range m.moves {
		refused = append(refused, mp.qualifierRefusals(i, mv)...)
	}
	if refused = slices.DeleteFunc(refused, func(s string) bool { return s == "" }); len(refused) > 0 {
		return exemptions{}, nil, nil, refused
	}
	boundPrinted, boundDiffer, boundRefused := mp.harnessAndRowLines()
	if len(boundRefused) > 0 {
		return exemptions{}, boundPrinted, nil, boundRefused
	}
	differ = slices.Concat(mp.existingCopyDiffer(), mp.buildDiffer(), boundDiffer, mp.pairwiseDiffer())
	return mp.exemptions(mp.movedOnly()), append(boundPrinted, mp.countsLine(differ)...), differ, nil
}

// harnessAndRowLines are what binds a moved test to its binary and its rows: the harness checks, then the row kinds
// (moveRowLines), a refusal of either stopping the move.
func (mp *moveProof) harnessAndRowLines() (printed, differ, refused []string) {
	printed, differ, refused = mp.harnessLines()
	if len(refused) > 0 {
		return printed, nil, refused
	}
	rowPrinted, rowDiffer, rowRefused := moveRowLines(mp.bc, mp.ac, mp.before, mp.after, mp.m)
	return slices.Concat(printed, rowPrinted), slices.Concat(differ, rowDiffer), rowRefused
}

// unfoundRefusals refuse a pair a side of which has no declaration to compare: the side has no such object, or one
// that no file of the module declares, as a method that a type of a library, embedded in the moved one, gives it once
// its own is gone.
func unfoundRefusals(bc, ac *typeCheckedSide, p movedPair) []string {
	var refused []string
	if declNodeOf(bc, p.before) == nil {
		refused = append(refused, fmt.Sprintf("%s %s is declared in no file of the module before the move", p.at, p.path))
	}
	if declNodeOf(ac, p.after) == nil {
		refused = append(refused, fmt.Sprintf("%s %s is declared in no file of the module after the move", p.at,
			cmp.Or(p.afterPath, p.path)))
	}
	return refused
}

// movedOnly is κ without the copies: the whole compare reads the moved declarations at their after keys, while a
// copy's from stays at from, where the unmoved code still uses it.
func (mp *moveProof) movedOnly() closureMap {
	moved := closureMap{}
	for _, p := range mp.pairs {
		if !p.copied && p.before != nil {
			moved[mp.kb.key(p.before)] = mp.ka.key(p.after)
		}
	}
	return moved
}

// declNodes are the before side's declaration nodes of the pairs' objects.
func declNodes(c *typeCheckedSide, pairs []movedPair) []ast.Node {
	var nodes []ast.Node
	for _, p := range pairs {
		if n := declNodeOf(c, p.before); n != nil {
			nodes = append(nodes, n)
		}
	}
	return nodes
}

// declNodeOf is the node declaring the package-level object or method obj at the side c: its function declaration,
// type spec or value spec; nil when no file of c declares it. It reads start positions only, the last declaration
// (and spec) starting at or before obj, since a rewrite to symbolic keys lengthens names and so moves every End.
func declNodeOf(c *typeCheckedSide, obj types.Object) ast.Node {
	if obj == nil {
		return nil
	}
	file := c.files[c.fset.Position(obj.Pos()).Filename]
	if file == nil {
		return nil
	}
	i := lastStartingBy(len(file.Decls), func(k int) token.Pos { return file.Decls[k].Pos() }, obj.Pos())
	if i < 0 {
		return nil
	}
	gd, ok := file.Decls[i].(*ast.GenDecl)
	if !ok {
		return file.Decls[i]
	}
	if j := lastStartingBy(len(gd.Specs), func(k int) token.Pos { return gd.Specs[k].Pos() }, obj.Pos()); j >= 0 {
		return gd.Specs[j]
	}
	return gd
}

// lastStartingBy is the last of n nodes, in source order, whose start (at) is at or before pos; -1 for none.
func lastStartingBy(n int, at func(int) token.Pos, pos token.Pos) int {
	last := -1
	for k := range n {
		if at(k) <= pos {
			last = k
		}
	}
	return last
}

// within reports whether pos lies inside one of nodes.
func within(pos token.Pos, nodes []ast.Node) bool {
	return slices.ContainsFunc(nodes, func(n ast.Node) bool { return n.Pos() <= pos && pos < n.End() })
}

// reachRefusals judge what a moved or copied declaration uses at the before side: a test declaration neither moved
// nor copied, and an unexported production object of a package the destination is not; each object once, at its
// first use.
func reachRefusals(c *typeCheckedSide, k *symbolicKeyer, p movedPair, moved []ast.Node) []string {
	node := declNodeOf(c, p.before)
	if node == nil || p.after == nil {
		return nil
	}
	info := c.typeInfoOfFile(c.fset.Position(p.before.Pos()).Filename)
	seen := map[types.Object]bool{}
	var refused []string
	ast.Inspect(node, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		used := info.Uses[id]
		if used == nil || seen[used] || within(used.Pos(), moved) {
			return true
		}
		seen[used] = true
		if msg := reachRefusal(c, used, p.after.Pkg()); msg != "" {
			refused = append(refused, fmt.Sprintf("%s %s uses %s (%s)%s", p.at, p.path, k.key(used),
				positionOf(c, id.Pos()), msg))
		}
		return true
	})
	return refused
}

// reachRefusal is the tail of a reach refusal for one used object, or "" when the destination reaches it.
func reachRefusal(c *typeCheckedSide, used types.Object, dest *types.Package) string {
	file := c.fset.Position(used.Pos()).Filename
	if _, isPkgName := used.(*types.PkgName); isPkgName || c.files[file] == nil || used.Pkg() == nil {
		return ""
	}
	if strings.HasSuffix(file, "_test.go") {
		return fmt.Sprintf(", a test declaration of %s that is neither moved nor copied", path.Dir(file))
	}
	if !used.Exported() && isMemberOrPackageLevel(used) && used.Pkg().Path() != dest.Path() {
		return ", which " + dest.Name() + " cannot reach"
	}
	return ""
}

// isMemberOrPackageLevel reports a package-level object, a field or a method: what another package names.
func isMemberOrPackageLevel(obj types.Object) bool {
	if v, ok := obj.(*types.Var); ok && v.IsField() {
		return true
	}
	if fn, ok := obj.(*types.Func); ok && fn.Signature().Recv() != nil {
		return true
	}
	return obj.Parent() == obj.Pkg().Scope()
}

// positionOf is pos as file:line.
func positionOf(c *typeCheckedSide, pos token.Pos) string {
	at := c.fset.Position(pos)
	return fmt.Sprintf("%s:%d", at.Filename, at.Line)
}

// landingRefusal refuses a moved declaration whose name the destination package already declares at the before side.
func landingRefusal(c *typeCheckedSide, p movedPair) string {
	if p.after == nil {
		return ""
	}
	to, ok := parseTestObject(p.afterPath)
	if !ok {
		return ""
	}
	held := lookupTestObject(c, testObject{dir: to.dir, pkg: to.pkg, name: to.name})
	if held == nil || to.member != "" {
		return ""
	}
	return fmt.Sprintf("%s %q is already declared at %s in %s", p.at, to.name, positionOf(c, held.Pos()), to.pkg)
}

// pairwiseDiffer compares each moved or copied declaration with its after place: both sides' declarations rewritten
// to their symbolic keys, the before side's read through κ, and printed with a package's qualifier left out
// (unqualifiedText); the qualifiers are judged apart. The before side is rewritten once for each package the
// declarations land in (closureInto).
func (mp *moveProof) pairwiseDiffer() []string {
	bDirs, aDirs := map[string]bool{}, map[string]bool{}
	for _, mv := range mp.m.moves {
		bDirs[mv.from], aDirs[mv.to] = true, true
	}
	defer restoreSpellings(rewriteToSymbolicKeys(mp.ac, mp.ka, aDirs))
	var after []ast.Node
	into := map[string][]int{} // the pairs, by index, that land in each package
	for i, p := range mp.pairs {
		after = append(after, declNodeOf(mp.ac, p.after))
		into[p.after.Pkg().Path()] = append(into[p.after.Pkg().Path()], i)
	}
	usesA := newTextReader(newRunReader(mp.ac), after)
	differ := make([][]string, len(mp.pairs))
	for _, pairs := range into {
		kb := newSymbolicKeyer(mp.bc, map[string]string{}) // its own: the rewrite remaps its keys
		kappa := closureInto(mp.pairs[pairs[0]].after.Pkg(), mp.pairs, kb, mp.ka)
		rb := rewriteToSymbolicKeys(mp.bc, kb, bDirs)
		remapKeys(rb, kappa.apply)
		for _, i := range pairs {
			differ[i] = mp.pairDiffer(mp.pairs[i], after[i], usesA)
		}
		restoreSpellings(rb)
	}
	return slices.Concat(differ...)
}

// pairDiffer is pairwiseDiffer for one pair, whose node at the after side is aNode, once both sides are rewritten.
func (mp *moveProof) pairDiffer(p movedPair, aNode ast.Node, usesA *textReader) []string {
	bForm := &pathForm{dir: mustTestObject(p.path).dir, tracked: mp.before.tracked, uses: mp.usesB}
	aForm := &pathForm{dir: mustTestObject(p.afterPath).dir, tracked: mp.after.tracked, uses: usesA}
	bText := unqualifiedText(mp.bc, declNodeOf(mp.bc, p.before), bForm)
	aText := unqualifiedText(mp.ac, aNode, aForm)
	if bText == aText {
		return nil
	}
	return []string{fmt.Sprintf("%s differs from %s moved", p.afterPath, p.path), firstDifferingToken(bText, aText)}
}

// restoreSpellings sets each identifier a rewrite renamed back to its spelling.
func restoreSpellings(r *rewrittenSide) {
	for id, spelling := range r.oldSpellings {
		id.Name = spelling
	}
}

// isPackageName reports an identifier naming an imported package.
func isPackageName(info *types.Info, id *ast.Ident) bool {
	_, ok := info.Uses[id].(*types.PkgName)
	return ok
}

// firstDifferingToken names the first line at which two printed declarations (unqualifiedText) differ.
func firstDifferingToken(bText, aText string) string {
	b, a := strings.Split(bText, "\n"), strings.Split(aText, "\n")
	for i := range min(len(b), len(a)) {
		if b[i] != a[i] {
			return fmt.Sprintf("first difference: before %q; after %q", b[i], a[i])
		}
	}
	return fmt.Sprintf("first difference: before %d tokens; after %d", len(b), len(a))
}

// exemptions are what the moves prove for the whole compare: each moved declaration absent at its before place and
// added at its after place, each copy's to added when the before side lacks it, every file the moves empty or fill
// accounted for, the before side read through moved (κ without the copies), the moved tests and arriving variables out
// of both sides' orders, and the start-up refusals of the arrivals and the moved tests.
func (mp *moveProof) exemptions(moved closureMap) exemptions {
	ex := exemptions{accounted: map[string]bool{}, beforeKey: moved.apply, orderSkip: map[string]bool{}}
	ex.orderRefused = slices.Concat(mp.skipArrivals(ex.orderSkip),
		binaries{kindMove, mp.before, mp.after}.movedImportRefusals(mp.m.moves), mp.runWriteRefusals())
	var beforeObjs, afterObjs []types.Object
	for _, p := range mp.pairs {
		if p.before != nil && !p.copied {
			ex.absentObjects, beforeObjs = append(ex.absentObjects, p.before), append(beforeObjs, p.before)
		}
		if p.after == nil {
			continue
		}
		afterObjs = append(afterObjs, p.after)
		if !p.copied || lookupTestObject(mp.bc, mustTestObject(p.afterPath)) == nil {
			ex.addedObjects = append(ex.addedObjects, p.after)
		}
		if !p.copied && isRunTestName(p.after.Name()) {
			ex.orderSkip[mp.ka.key(p.after)] = true
		}
	}
	for _, f := range slices.Concat(accountedFiles(mp.bc, mp.before, mp.after, beforeObjs),
		accountedFiles(mp.ac, mp.after, mp.before, afterObjs)) {
		ex.accounted[f] = true
	}
	return ex
}

// accountedFiles are the changed _test.go files of side s (type-checked as c) that the other side lacks and every
// declaration of which is one of objs.
func accountedFiles(c *typeCheckedSide, s, other side, objs []types.Object) []string {
	var files []string
	for _, name := range s.changed {
		_, held := other.files[name]
		file := c.files[name]
		if held || file == nil || !strings.HasSuffix(name, "_test.go") {
			continue
		}
		info := c.typeInfoOfFile(name)
		all := true
		for _, decl := range file.Decls {
			for _, obj := range declaredObjects(decl, info) {
				all = all && slices.Contains(objs, obj)
			}
		}
		if all {
			files = append(files, name)
		}
	}
	return files
}

// countsLine is K5's exit-0 line, when nothing differs: the declarations moved and copied, and the moved test
// functions among them.
func (mp *moveProof) countsLine(differ []string) []string {
	if len(differ) > 0 {
		return nil
	}
	var moved, copied, tests int
	for _, p := range mp.pairs {
		switch {
		case p.copied:
			copied++
		default:
			moved++
			if p.before != nil && isRunTestName(p.before.Name()) {
				tests++
			}
		}
	}
	return []string{fmt.Sprintf("%d declarations moved, %d copied, %d tests; harness, rows and paths equal", moved,
		copied, tests)}
}
