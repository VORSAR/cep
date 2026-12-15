package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"slices"
	"strings"
)

// movedPair is one moved or copied declaration of a move: the map's path for it, its after path, and its object at
// each side (nil where the side does not declare it).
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

// moveProof is one map's Go moves at both sides: the sides, their keyers, the resolved pairs and κ.
type moveProof struct {
	bc, ac        *typeCheckedSide
	before, after side
	kb, ka        *symbolicKeyer
	m             *renameMap
	pairs         []movedPair
	kappa         closureMap
}

// proveTestMoves is K5's proof as far as it is built: both resolutions, the closure map, what the moved code reaches,
// the name it lands on, the pairwise compare and the exemptions the whole compare takes.
func proveTestMoves(bc, ac *typeCheckedSide, before, after side, m *renameMap) (
	ex exemptions, printed, differ, refused []string) {
	mp := &moveProof{bc: bc, ac: ac, before: before, after: after, m: m, kappa: closureMap{},
		kb: newSymbolicKeyer(bc, map[string]string{}), ka: newSymbolicKeyer(ac, map[string]string{})}
	for i, mv := range m.moves {
		mp.pairs = append(mp.pairs, resolvedMovePairs(bc, ac, i, mv)...)
	}
	for _, p := range mp.pairs {
		if p.before != nil && p.after != nil {
			mp.kappa[mp.kb.key(p.before)] = mp.ka.key(p.after)
		}
	}
	movedNodes, copied := declNodes(bc, mp.pairs), copiedFroms(m)
	for _, p := range mp.pairs {
		refused = append(refused, reachRefusals(bc, mp.kb, p, movedNodes)...)
		refused = append(refused, embedRefusal(bc, p))
		refused = append(refused, directoryRefusals(bc, p, before.tracked)...)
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
	moved := movedOnly(mp.kappa, mp.kb, mp.pairs) // before the pairwise compare, whose rewrite remaps kb's keys
	differ = slices.Concat(mp.existingCopyDiffer(), mp.buildDiffer(), boundDiffer, mp.pairwiseDiffer())
	return mp.exemptions(moved), append(boundPrinted, mp.countsLine(differ)...), differ, nil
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

// movedOnly is κ without the copies: the whole compare reads the moved declarations at their after keys, while a
// copy's from stays at from, where the unmoved code still uses it.
func movedOnly(kappa closureMap, kb *symbolicKeyer, pairs []movedPair) closureMap {
	moved := closureMap{}
	for _, p := range pairs {
		if !p.copied && p.before != nil {
			if to, ok := kappa[kb.key(p.before)]; ok {
				moved[kb.key(p.before)] = to
			}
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
// to their symbolic keys, the before side's read through κ, and printed with a package's qualifier left out (a
// selector on an imported package name prints as its object alone); the qualifiers are judged apart.
func (mp *moveProof) pairwiseDiffer() []string {
	bc, ac := mp.bc, mp.ac
	bDirs, aDirs := map[string]bool{}, map[string]bool{}
	for _, mv := range mp.m.moves {
		bDirs[mv.from], aDirs[mv.to] = true, true
	}
	rb, ra := rewriteToSymbolicKeys(bc, mp.kb, bDirs), rewriteToSymbolicKeys(ac, mp.ka, aDirs)
	defer restoreSpellings(rb)
	defer restoreSpellings(ra)
	remapKeys(rb, mp.kappa.apply)
	var differ []string
	for _, p := range mp.pairs {
		bNode, aNode := declNodeOf(bc, p.before), declNodeOf(ac, p.after)
		if bNode == nil || aNode == nil {
			continue
		}
		bForm := &pathForm{dir: mustTestObject(p.path).dir, tracked: mp.before.tracked}
		aForm := &pathForm{dir: mustTestObject(p.afterPath).dir, tracked: mp.after.tracked}
		bText, aText := unqualifiedText(bc, bNode, bForm), unqualifiedText(ac, aNode, aForm)
		if bText != aText {
			differ = append(differ, fmt.Sprintf("%s differs from %s moved", p.afterPath, p.path))
			differ = append(differ, firstDifferingToken(bText, aText))
		}
	}
	return differ
}

// restoreSpellings sets each identifier a rewrite renamed back to its spelling.
func restoreSpellings(r *rewrittenSide) {
	for id, spelling := range r.oldSpellings {
		id.Name = spelling
	}
}

// unqualifiedText prints a declaration node as one token per line: each node's type with its identifier name,
// literal value or operator, a selector on an imported package name as its object alone, a path-shaped string literal
// as form reads it (when form is set), comments left out, and a closing line after each node's children; an Example's
// output comment, which go test checks, follows as the canonical form prints it.
func unqualifiedText(c *typeCheckedSide, node ast.Node, form *pathForm) string {
	name := c.fset.Position(node.Pos()).Filename
	info := c.typeInfoOfFile(name)
	reads := fileReadArgs(info, node)
	var b strings.Builder
	ast.Inspect(node, func(n ast.Node) bool {
		switch x := n.(type) {
		case nil:
			b.WriteString(")\n")
			return false
		case *ast.CommentGroup, *ast.Comment:
			return false
		case *ast.BasicLit:
			if p, ok := form.literal(x, reads[x]); ok {
				fmt.Fprintf(&b, "%T path:%s\n", x, p)
				return true
			}
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && isPackageName(info, id) {
				fmt.Fprintf(&b, "%T %s\n)\n", x.Sel, x.Sel.Name)
				return false
			}
		}
		fmt.Fprintf(&b, "%T%s\n", n, tokenOf(n))
		return true
	})
	if fn, ok := node.(*ast.FuncDecl); ok {
		if output := exampleOutput(fn, c.files[name].Comments); output != "" {
			b.WriteString("output comment:\n" + output)
		}
	}
	return b.String()
}

// isPackageName reports an identifier naming an imported package.
func isPackageName(info *types.Info, id *ast.Ident) bool {
	_, ok := info.Uses[id].(*types.PkgName)
	return ok
}

// tokenOf is the part of a node its children do not print: a name, a literal, an operator or a token.
func tokenOf(n ast.Node) string {
	switch x := n.(type) {
	case *ast.Ident:
		return " " + x.Name
	case *ast.BasicLit:
		return " " + x.Value
	case *ast.ChanType:
		return fmt.Sprintf(" %d", x.Dir)
	case *ast.CallExpr:
		return fmt.Sprintf(" ellipsis=%t", x.Ellipsis.IsValid())
	case *ast.SliceExpr:
		return fmt.Sprintf(" slice3=%t", x.Slice3)
	}
	if tok := operatorOf(n); tok != token.ILLEGAL {
		return " " + tok.String()
	}
	return ""
}

// operatorOf is the operator or keyword token a node holds outside its children; ILLEGAL for none.
func operatorOf(n ast.Node) token.Token {
	switch x := n.(type) {
	case *ast.BinaryExpr:
		return x.Op
	case *ast.UnaryExpr:
		return x.Op
	case *ast.AssignStmt:
		return x.Tok
	case *ast.IncDecStmt:
		return x.Tok
	case *ast.BranchStmt:
		return x.Tok
	case *ast.GenDecl:
		return x.Tok
	case *ast.RangeStmt:
		return x.Tok
	}
	return token.ILLEGAL
}

// firstDifferingToken names the first line at which two printed declarations differ.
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
// accounted for, the before side read through moved (κ without the copies), and the moved tests and arriving
// variables left out of both sides' orders, the arrivals' own order judged against their source's; the start-up
// refusals the whole compare reports with the order's are the arrivals' and the imports' (importRefusals).
func (mp *moveProof) exemptions(moved closureMap) exemptions {
	ex := exemptions{accounted: map[string]bool{}, beforeKey: moved.apply, orderSkip: map[string]bool{}}
	ex.orderRefused = slices.Concat(mp.skipArrivals(ex.orderSkip), mp.importRefusals(), mp.runWriteRefusals())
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

// mustTestObject parses a path the loader has accepted.
func mustTestObject(p string) testObject {
	o, _ := parseTestObject(p)
	return o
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
