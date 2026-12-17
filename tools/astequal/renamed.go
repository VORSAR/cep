package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/vorsar/cep/tools/archcheck/startupfx"
)

// unit is one type-check: a package or one of its test variants, as go list -test names it.
type unit struct {
	// path is the import path without the variant suffix ("github.com/vorsar/cep/internal/runtime";
	// "…/runtime_test" for an external test package).
	path string
	// variant is go list's ImportPath ("…/runtime", "…/runtime [….test]", "…/runtime_test [….test]").
	variant string
	// files are the repo-relative paths of the Go files it compiles, sorted by name (the go command's order).
	files []string
	// importMap is go list's ImportMap: an import path → the variant it resolves to.
	importMap map[string]string
}

// side is one revision as the core sees it: every tracked file it reads, and the module's units.
type side struct {
	// files maps a repo-relative path to its bytes: every Go file of every unit, every changed file, every file the
	// leftover scan reads.
	files map[string][]byte
	// units are the module units only (the main module; gate/proofs is a second module, so none of its packages is one).
	units []unit
	// external imports standard library and third-party packages (participle): the adapter's gc importer over go
	// list's export data; tests use the same kind over the export data of the fixtures' imports (exportImporter).
	external types.Importer
	// module is the module path, "github.com/vorsar/cep".
	module string
	// binaryDeps are the packages each module directory's test binary links, as the go command lists them
	// (testBinaryDeps); nil for a side built without go list, as the tests' fixtures are: nothing is known of its
	// binaries, so none is judged.
	binaryDeps map[string]map[string]bool
	// embedded are the repo-relative paths of the files the module's packages embed, their test files' embeds left out;
	// nil for a side built without go list.
	embedded map[string]bool
	// changed are the repo-relative paths git diff names between the two sides (renames off) that are files of this side.
	changed []string
	// tracked holds every path git tracks at this revision; the path forms anchor to the before side's.
	tracked map[string]bool
	// movedImport, set by movedSide alone, is a before-side import path's after-side one; movedFiles maps each moved
	// file's after-side path to its before-side one.
	movedImport func(string) string
	movedFiles  map[string]string
	// startup is the side's tree as the start-up precondition loaded it (startupRefusals): what a package of the module or
	// a library does when a binary starts. nil for a commit that changes no Go file, and for a side with no tree.
	startup *startupfx.Tree
	// listing is what go list printed for the side's module, for the start-up precondition to load the tree from. nil for
	// a side built without go list.
	listing []byte
	// fileSet is the file set external's positions are in, set by compareRenamedSides: a later type check of this
	// side (a net's mutant) parses into it, so no module file's position is an imported object's.
	fileSet *token.FileSet
}

// verdict is the core's answer. Exit 2 when refused is non-empty, else 1 when differ is non-empty, else 0.
type verdict struct {
	// refused holds one line per refusal, each in its refusal's text.
	refused []string
	// differ holds one line each: a differing key, a differing line, or an identifier whose object changed.
	differ []string
	// linked holds "linked <before key> -> <to>": renames the core derived (linked methods, embedded fields), printed
	// with exit 0 too.
	linked []string
	// checked holds "checked <path>:<line>: <old spelling>": leftover hits in checked files, printed, never refused.
	checked []string
	// read holds "read by the reviewers: <path>": changed .md files, listed and never compared.
	read []string
	// scanned holds the leftover scan's "distinctive: <old>" and "scoped: <old> (<n> other declarations)" lines.
	scanned                       []string
	files, decls, idents, renamed int
}

// typeCheckedUnit is one unit after its type-check: its package and the facts go/types recorded for its files.
type typeCheckedUnit struct {
	unit unit
	pkg  *types.Package
	info *types.Info
}

// typeCheckedSide is one side type-checked: every module unit in the order it was checked (imports first), every Go
// file a unit compiles parsed once, and the file set all their positions are in.
type typeCheckedSide struct {
	fset  *token.FileSet
	files map[string]*ast.File // repo-relative path → its one syntax tree, shared by every unit that compiles it
	units []typeCheckedUnit
	// clauses maps each object a unit's Implicits records for a type switch's *ast.CaseClause to that clause's
	// position (its case or default keyword): go/types declares every clause's object at the switch's symbol, so
	// objectID uses the clause's position to make each clause's object its own id.
	clauses map[types.Object]token.Pos
}

// checkSide type-checks one side, module units from source: it parses every file a unit lists once into fset, then
// checks the units in import order, a unit's module imports resolving through its importMap to the package already
// checked for that variant and every other import to s.external. A file missing from s.files, one that holds a line
// comment (parsePlaced), an import cycle among the units, or a unit's first type error is returned.
func checkSide(s side, fset *token.FileSet) (*typeCheckedSide, error) {
	c := &typeCheckedSide{fset: fset, files: map[string]*ast.File{}, clauses: map[types.Object]token.Pos{}}
	for _, u := range s.units {
		for _, name := range u.files {
			if c.files[name] != nil {
				continue
			}
			body, ok := s.files[name]
			if !ok {
				return nil, fmt.Errorf("type-check %s: %s is not in the side", u.variant, name)
			}
			f, err := parsePlaced(fset, name, body)
			if err != nil {
				return nil, fmt.Errorf("type-check %s: %w", u.variant, err)
			}
			moveMovedImports(f, s.movedImport)
			c.files[name] = f
		}
	}
	order, err := importOrder(s.units, c.files)
	if err != nil {
		return nil, err
	}
	typeChecked := map[string]*types.Package{}
	for _, u := range order {
		files := make([]*ast.File, 0, len(u.files))
		for _, name := range u.files {
			files = append(files, c.files[name])
		}
		info := &types.Info{
			Types:      map[ast.Expr]types.TypeAndValue{},
			Defs:       map[*ast.Ident]types.Object{},
			Uses:       map[*ast.Ident]types.Object{},
			Implicits:  map[ast.Node]types.Object{},
			Selections: map[*ast.SelectorExpr]*types.Selection{},
			Scopes:     map[ast.Node]*types.Scope{},
		}
		conf := types.Config{Importer: unitImporter{importMap: u.importMap, checked: typeChecked, external: s.external}}
		pkg, err := conf.Check(u.path, fset, files, info)
		if err != nil {
			return nil, fmt.Errorf("type-check %s: %w", u.variant, err)
		}
		typeChecked[u.variant] = pkg
		c.units = append(c.units, typeCheckedUnit{unit: u, pkg: pkg, info: info})
		c.recordClauses(info)
	}
	return c, nil
}

// resolveImport is the variant an import path of the unit names: its importMap entry, else the path itself.
func (u unit) resolveImport(importPath string) string {
	if v, ok := u.importMap[importPath]; ok {
		return v
	}
	return importPath
}

// importOrder orders units so that every unit follows the module units it imports, keeping the given order where
// imports do not decide it; an import cycle among them is an error naming it.
func importOrder(units []unit, files map[string]*ast.File) ([]unit, error) {
	index := map[string]int{}
	for i, u := range units {
		index[u.variant] = i
	}
	const visiting, done = 1, 2
	state := make([]int, len(units))
	var order []unit
	var stack []string
	var visit func(i int) error
	visit = func(i int) error {
		u := units[i]
		switch state[i] {
		case done:
			return nil
		case visiting:
			from := slices.Index(stack, u.variant)
			return fmt.Errorf("import cycle: %s", strings.Join(append(slices.Clone(stack[from:]), u.variant), " -> "))
		}
		state[i] = visiting
		stack = append(stack, u.variant)
		deps, err := moduleImports(u, files, index)
		if err != nil {
			return err
		}
		for _, d := range deps {
			if err := visit(index[d]); err != nil {
				return err
			}
		}
		stack = stack[:len(stack)-1]
		state[i] = done
		order = append(order, u)
		return nil
	}
	for i := range units {
		if err := visit(i); err != nil {
			return nil, err
		}
	}
	return order, nil
}

// moduleImports returns the variants of units (index: variant → position) the unit's files import, sorted.
func moduleImports(u unit, files map[string]*ast.File, index map[string]int) ([]string, error) {
	deps := map[string]bool{}
	for _, name := range u.files {
		for _, spec := range files[name].Imports {
			p, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return nil, fmt.Errorf("type-check %s: %s: import path %s: %w", u.variant, name, spec.Path.Value, err)
			}
			if _, ok := index[u.resolveImport(p)]; ok {
				deps[u.resolveImport(p)] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(deps)), nil
}

// unitImporter resolves one unit's imports: a module variant already checked, else the side's external importer.
type unitImporter struct {
	importMap map[string]string
	checked   map[string]*types.Package // variant → its checked package
	external  types.Importer
}

// Import returns the package an import path of the unit names; the external importer is asked for the resolved path.
func (im unitImporter) Import(importPath string) (*types.Package, error) {
	v := unit{importMap: im.importMap}.resolveImport(importPath)
	if pkg, ok := im.checked[v]; ok {
		return pkg, nil
	}
	return im.external.Import(v)
}

// objectID names an object within this side, so that one declaration reached from several units is one id. An
// object declared in a module file is "<declaring package path>@<file>:<line>:<col>" (a package and its in-package
// test variant share the path and the syntax tree, so their objects for one declaration share the id); any other
// object is "<package path or universe>.<name>", a field or method of such a type naming the struct or receiver type
// before the name ("image.image.Point.X", "strings.*strings.Builder.Len", "universe.error.Error"). A type switch
// clause's object takes its clause's position (c.clauses), so each clause's object is its own id.
func (c *typeCheckedSide) objectID(obj types.Object) string {
	at := obj.Pos()
	if clause, ok := c.clauses[obj]; ok {
		at = clause
	}
	if pos := c.fset.Position(at); obj.Pkg() != nil && c.files[pos.Filename] != nil {
		return fmt.Sprintf("%s@%s:%d:%d", obj.Pkg().Path(), pos.Filename, pos.Line, pos.Column)
	}
	pkg := "universe"
	if obj.Pkg() != nil {
		pkg = obj.Pkg().Path()
	}
	name := obj.Name()
	switch o := obj.(type) {
	case *types.Func:
		if recv := o.Origin().Signature().Recv(); recv != nil {
			name = types.TypeString(recv.Type(), nil) + "." + name
		}
	case *types.Var:
		if owner := fieldOwner(o.Origin()); o.IsField() && owner != "" {
			name = owner + "." + name
		}
	}
	return pkg + "." + name
}

// fieldOwner names the struct a non-module field belongs to: a package-level named type's string form, followed by
// the field names leading to it through anonymous structs nested in that type; "" for a non-field, or when no
// package-level type holds it.
func fieldOwner(field *types.Var) string {
	if !field.IsField() || field.Pkg() == nil {
		return ""
	}
	scope := field.Pkg().Scope()
	for _, n := range scope.Names() {
		tn, ok := scope.Lookup(n).(*types.TypeName)
		if !ok {
			continue
		}
		if st, ok := tn.Type().Underlying().(*types.Struct); ok {
			if at := structPath(st, field); at != "" {
				return types.TypeString(tn.Type(), nil) + strings.TrimSuffix(at, "."+field.Name())
			}
		}
	}
	return ""
}

// structPath returns ".f.g….<field>" when st holds field through the anonymous struct fields f, g, …; "" when it
// does not.
func structPath(st *types.Struct, field *types.Var) string {
	for f := range st.Fields() {
		if f == field {
			return "." + f.Name()
		}
		if inner, ok := f.Type().(*types.Struct); ok {
			if at := structPath(inner, field); at != "" {
				return "." + f.Name() + at
			}
		}
	}
	return ""
}

// nothingComparedRefusal is the refusal when the map renames Go objects and no Go file differs.
const nothingComparedRefusal = "the map renames Go objects but no .go file differs between the sides; " +
	"nothing was compared"

// compareRenamed is the pure core: both sides type-checked with one file set; the refusals in order (resolution,
// production code a map of tests changes, scope, link, reflective, directives, a kept stack frame, nothing compared,
// the Go literals, every other changed file), any of which stops it; then the listed Go literals applied to the
// before side, the compared files' identifiers rewritten to their symbolic keys, the before side's under the map,
// and the two canonical forms compared (compareRewritten), the other files' differing lines and read lines joining
// the verdict. A type error is the error.
func compareRenamed(before, after side, m *renameMap, fset *token.FileSet) (verdict, error) {
	v, _, err := compareRenamedSides(before, after, m, fset)
	return v, err
}

// renamedSides is what compareRenamedSides keeps for the leftover scan: the before side as movedSide names it and its
// type check, the map as movedMap names it and its resolved objects.
type renamedSides struct {
	before  *typeCheckedSide
	moved   side
	renames *renameMap
	targets []target
	printed []string // the reshapes' lines, printed with exit 0 too
}

// compareRenamedSides is compareRenamed, keeping the before side's type check and the targets for the leftover scan
// (scanAfterSide), which the adapter runs once the compare finds no difference. A move or a changed Go file the compare
// cannot judge is refused first; then the before side is read as movedSide names it.
func compareRenamedSides(before, after side, m *renameMap, fset *token.FileSet) (verdict, renamedSides, error) {
	before.fileSet, after.fileSet = fset, fset
	others := judgeOtherFiles(before, after, m)
	refused := append(moveRefusals(before, after, m), unbuiltRefusals(before, after, m)...)
	if len(refused) > 0 {
		return verdict{refused: append(refused, others.refused...)}, renamedSides{}, nil
	}
	original, originalMap := before, m
	before, m = movedSide(before, m), movedMap(before, m)
	bc, err := checkSide(before, fset)
	if err != nil {
		return verdict{}, renamedSides{}, err
	}
	ac, err := checkSide(after, fset)
	if err != nil {
		return verdict{}, renamedSides{}, err
	}
	reshaped := judgeReshapes(typedSides{original, after, bc, ac}, originalMap, m, others)
	others = reshaped.others
	targets, refused := bc.resolveTargets(m)
	spellings := newSpellings(targets, m)
	refused = append(refused, testsOnlyRefusals(bc, before, after, m, targets)...)
	refused = append(refused, scopeRefusals(bc, m, targets, spellings)...)
	linkRefused, linked := linkRefusals(bc, ac, m, targets, spellings)
	refused = append(refused, linkRefused...)
	refused = append(refused, reflectiveRefusals(bc, before.module, m, targets)...)
	refused = append(refused, directiveRefusals(bc, before, m, targets)...)
	refused = append(refused, keptFrameRefusals(m, targets)...)
	if len(m.goNames) > 0 && !goFileDiffers(before, after) {
		refused = append(refused, nothingComparedRefusal)
	}
	literals, literalRefused := locateGoLiterals(bc, before, after, m)
	refused = slices.Concat(refused, literalRefused, others.refused, reshaped.refused, staleProofRefusals(original, after),
		minWantsPairRefusals(original.files[registryPath], original.files[lawFilePath], m.edits))
	kept := renamedSides{before: bc, moved: before, renames: m, targets: targets, printed: reshaped.printed}
	if len(refused) > 0 {
		return verdict{refused: refused}, kept, nil
	}
	grammarNames := grammarTypeNamesLeft(bc, before.module, m, targets) // before the literals are applied
	applyGoLiterals(literals)
	golden, goldenRefusal := compareGolden(bc, before, after, targets, spellings)
	if goldenRefusal != "" {
		return verdict{refused: []string{goldenRefusal}}, kept, nil
	}
	v := compareRewrittenSkipping(typedSides{before, after, bc, ac}, targets, spellings, reshaped.orderSkip)
	v.differ = slices.Concat(v.differ, grammarNames, others.differ, golden, reshaped.differ)
	v.linked, v.read = linked, others.read
	return v, kept, nil
}

// otherFilesJudgement is the changed-file table over every changed path that is not a compared Go file of the main
// module.
type otherFilesJudgement struct {
	refused, differ, read []string
}

// judgeOtherFiles examines each path of the union of both sides' changed lists by the one rule changedFileRules picks:
// rules T, J and N compared, the Python-owned and golden-not-in-text kinds refused, a .md the code does not read
// listed as read, the map itself passed; rule G's file is compared by compareRenamed (compareGolden: it needs the
// before side's type check) and rule R's by the adapter (it regenerates the file in the after side's tree). The
// unpaired added or deleted paths are refused first.
func judgeOtherFiles(before, after side, m *renameMap) otherFilesJudgement {
	before, after, corpora := pairCorpora(before, after, m)
	changed := slices.Compact(slices.Sorted(slices.Values(slices.Concat(before.changed, after.changed))))
	mapPath := ""
	if i := slices.IndexFunc(changed, isRenameMap); i >= 0 {
		mapPath = changed[i]
	}
	j := otherFilesJudgement{refused: append(corpora, unpairedPaths(before.changed, after.changed, m, mapPath)...)}
	kinds := changedFileRules(changed, m, mapPath, before, after)
	for _, p := range changed {
		j.judgeChangedPath(p, kinds[p], before, after, m)
	}
	return j
}

// judgeChangedPath examines one changed path by its kind.
func (j *otherFilesJudgement) judgeChangedPath(p string, kind changedFileKind, before, after side, m *renameMap) {
	if kind == changedFileGoCompare || kind == changedFileTheMap || !j.hasLoadedBytes(p, before, after) ||
		j.judgeWithoutComparing(p, kind) {
		return
	}
	_, inBefore := before.files[p]
	_, inAfter := after.files[p]
	switch {
	case !inBefore || !inAfter:
		if isPairedPath(p, m, pathMoveFrom) || isPairedPath(p, m, pathMoveTo) {
			j.refused = append(j.refused, p+" is moved by files or packages; the proof cannot judge a moved "+
				"non-Go file yet")
		}
		// an unpaired added or deleted path is refused by unpairedPaths
	default:
		differ, refused := compareOtherFile(p, kind, before, after, m)
		j.differ, j.refused = append(j.differ, differ...), append(j.refused, refused...)
	}
}

// compareOtherFile compares one changed path present at both sides by its rule: J, N, or else T.
func compareOtherFile(p string, kind changedFileKind, before, after side, m *renameMap) (differ, refused []string) {
	beforeBytes, afterBytes := before.files[p], after.files[p]
	switch kind {
	case changedFileRuleJ:
		return compareRuleJ(p, beforeBytes, afterBytes, m, pathFormsAnchor{before.module, before.tracked})
	case changedFileRuleN:
		return judgeNets(beforeBytes, afterBytes, before, after, m)
	}
	return compareRuleT(p, beforeBytes, afterBytes, m)
}

// judgeWithoutComparing records the kinds judged without comparing bytes here (a read line or a refusal) and reports
// whether kind was one; rules T, J and N are not. Rule G's file is compared by compareGolden, rule R's by the adapter.
func (j *otherFilesJudgement) judgeWithoutComparing(p string, kind changedFileKind) bool {
	switch kind {
	case changedFileReadByReviewers:
		j.read = append(j.read, "read by the reviewers: "+p)
	case changedFilePythonOwned:
		j.refused = append(j.refused, pythonOwnedRefusal(p))
	case changedFileGoldenNotInText:
		j.refused = append(j.refused, goldenNotInTextRefusal(p))
	case changedFileRuleG, changedFileRuleR:
	default:
		return false
	}
	return true
}

// hasLoadedBytes reports whether p's bytes are in each side's files where the side tracks it; a missing side is
// refused.
func (j *otherFilesJudgement) hasLoadedBytes(p string, before, after side) bool {
	ok := true
	for _, s := range []struct {
		name  string
		files map[string][]byte
		has   bool
	}{{"before", before.files, before.tracked[p]}, {"after", after.files, after.tracked[p]}} {
		if _, in := s.files[p]; s.has && !in {
			j.refused = append(j.refused, p+" changed but its bytes were not loaded at the "+s.name+" side")
			ok = false
		}
	}
	return ok
}
