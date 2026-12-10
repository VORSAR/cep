package main

import (
	"go/ast"
	"go/constant"
	"go/printer"
	"go/types"
	"strings"
)

// addSource takes one top-level declaration of a test file into the harness's source parts (harnessOf).
func (h *harness) addSource(r *rewrittenSide, decl ast.Decl, info *types.Info, pkgPath string) {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		if fn := info.Defs[d.Name]; d.Recv == nil && fn != nil && d.Body != nil {
			h.addFuncSource(r, d, fn.Name(), info, pkgPath)
		}
	case *ast.GenDecl:
		for _, spec := range d.Specs {
			if vs, ok := spec.(*ast.ValueSpec); ok {
				h.addValueSource(r, vs, info, pkgPath)
			}
		}
	}
}

// addFuncSource takes TestMain's body, or an init function's body and the flags it registers, into the source parts.
func (h *harness) addFuncSource(r *rewrittenSide, d *ast.FuncDecl, name string, info *types.Info, pkgPath string) {
	switch name {
	case "TestMain":
		h.testmainSource, h.goleakOnly = bodySource(r, d.Body), isGoleakOnly(d, info)
	case "init":
		h.initSources = append(h.initSources, bodySource(r, d.Body))
		for _, stmt := range d.Body.List {
			if es, ok := stmt.(*ast.ExprStmt); ok && isFlagCall(es.X, info) {
				h.addFlagSource(r, es.X.(*ast.CallExpr), flagVarOf(es.X.(*ast.CallExpr)), info, pkgPath)
			}
		}
	}
}

// addValueSource takes a blank var spec's source and a flag variable's flag call into the source parts.
func (h *harness) addValueSource(r *rewrittenSide, vs *ast.ValueSpec, info *types.Info, pkgPath string) {
	for i, n := range vs.Names {
		if n.Name == "_" {
			bare := *vs
			bare.Doc, bare.Comment = nil, nil
			h.blankSources = append(h.blankSources, sourceOf(r, &bare))
			return
		}
		if i < len(vs.Values) && isFlagCall(vs.Values[i], info) {
			h.addFlagSource(r, vs.Values[i].(*ast.CallExpr), n, info, pkgPath)
		}
	}
}

// addFlagSource records a flag variable's flag call as source and the flag's name, its first constant string argument.
func (h *harness) addFlagSource(r *rewrittenSide, call *ast.CallExpr, v *ast.Ident, info *types.Info, pkgPath string) {
	if v == nil {
		return
	}
	key := packageRelative(v.Name, pkgPath)
	h.flagSources[key] = sourceOf(r, call)
	for _, arg := range call.Args {
		if tv, ok := info.Types[arg]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
			h.flagNames[key] = constant.StringVal(tv.Value)
			return
		}
	}
}

// flagVarOf is the variable a flag.*Var(&x, …) call registers into; nil for another call.
func flagVarOf(call *ast.CallExpr) *ast.Ident {
	if len(call.Args) == 0 {
		return nil
	}
	if addr, ok := call.Args[0].(*ast.UnaryExpr); ok {
		id, _ := addr.X.(*ast.Ident)
		return id
	}
	return nil
}

// isGoleakOnly reports a TestMain whose body is exactly goleak.VerifyTestMain(m), m its parameter, with no option.
func isGoleakOnly(d *ast.FuncDecl, info *types.Info) bool {
	call, param := soleCall(d.Body), soleParam(d)
	if call == nil || param == nil || len(call.Args) != 1 {
		return false
	}
	sel, isSel := call.Fun.(*ast.SelectorExpr)
	arg, isIdent := call.Args[0].(*ast.Ident)
	if !isSel || !isIdent || info.Uses[arg] != info.Defs[param] {
		return false
	}
	fn, isFunc := info.Uses[sel.Sel].(*types.Func)
	return isFunc && fn.Pkg() != nil && fn.Pkg().Path() == "go.uber.org/goleak" && fn.Name() == "VerifyTestMain"
}

// soleParam is a function's one named parameter; nil for any other parameter list.
func soleParam(d *ast.FuncDecl) *ast.Ident {
	if len(d.Type.Params.List) != 1 || len(d.Type.Params.List[0].Names) != 1 {
		return nil
	}
	return d.Type.Params.List[0].Names[0]
}

// soleCall is the call a block holds as its one statement; nil for any other block.
func soleCall(body *ast.BlockStmt) *ast.CallExpr {
	if len(body.List) != 1 {
		return nil
	}
	es, ok := body.List[0].(*ast.ExprStmt)
	if !ok {
		return nil
	}
	call, _ := es.X.(*ast.CallExpr)
	return call
}

// bodySource is a block's statements as source, joined by "; ".
func bodySource(r *rewrittenSide, body *ast.BlockStmt) string {
	stmts := make([]string, len(body.List))
	for i, stmt := range body.List {
		stmts[i] = sourceOf(r, stmt)
	}
	return strings.Join(stmts, "; ")
}

// sourceOf prints node as source on one line, each identifier the rewrite renamed with its spelling before it.
func sourceOf(r *rewrittenSide, node ast.Node) string {
	var renamed []*ast.Ident
	ast.Inspect(node, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if _, was := r.oldSpellings[id]; was {
				renamed = append(renamed, id)
			}
		}
		return true
	})
	keys := make([]string, len(renamed))
	for i, id := range renamed {
		keys[i], id.Name = id.Name, r.oldSpellings[id]
	}
	var b strings.Builder
	err := printer.Fprint(&b, r.side.fset, node)
	for i, id := range renamed {
		id.Name = keys[i]
	}
	if err != nil {
		return "unprintable: " + err.Error()
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
