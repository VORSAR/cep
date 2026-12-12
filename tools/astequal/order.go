package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"regexp"
	"slices"
	"strings"
)

// orderedKinds are the orders a package's behaviour depends on, as a refusal names them: the variable
// initialisation order, then the order of the functions go test runs, each kind a list of its own.
var orderedKinds = [...]string{"variable initialisation", "Test function", "Benchmark function", "Fuzz function",
	"Example function"}

// packageOrders holds one unit's orders, one per orderedKinds entry: the symbolic keys, in order.
type packageOrders [len(orderedKinds)][]string

// orderRefusals compares, for every unit of the compared directories both sides hold, the orders its behaviour
// depends on, under the rename: types.Info.InitOrder, and the Test, Benchmark, Fuzz and Example functions in the
// order go test runs them (file by file, then source order; an example without an output comment never runs). It
// returns "package <p>: <kind> order differs" per package and kind, sorted; a moved package's units pair because the
// before side is read as movedSide names it. Both sides must be rewritten and not yet
// in canonical form. The order of init functions needs no entry: their symbolic keys are numbered over the package.
func orderRefusals(b, a *rewrittenSide, dirs map[string]bool) []string {
	before, after := b.packageOrders(dirs), a.packageOrders(dirs)
	var refused []string
	for _, cu := range b.side.units {
		afterOrders, held := after[cu.unit.variant]
		if !held {
			continue // no compared unit, or its declarations differ
		}
		for i, kind := range orderedKinds {
			if !slices.Equal(before[cu.unit.variant][i], afterOrders[i]) {
				refused = append(refused, fmt.Sprintf("package %s: %s order differs", cu.unit.path, kind))
			}
		}
	}
	slices.Sort(refused)
	return slices.Compact(refused)
}

// packageOrders maps each unit's variant to its orders, for the units of the compared directories; a unit with no
// files (a directory holding only external tests) has none.
func (r *rewrittenSide) packageOrders(dirs map[string]bool) map[string]packageOrders {
	initialisers := r.initialiserKeys()
	orders := map[string]packageOrders{}
	for _, cu := range r.side.units {
		if len(cu.unit.files) > 0 && dirs[path.Dir(cu.unit.files[0])] {
			orders[cu.unit.variant] = r.ordersOf(cu, initialisers)
		}
	}
	return orders
}

// initialiserKeys maps each initialiser to its declaration's canonical key and its place in it.
func (r *rewrittenSide) initialiserKeys() map[ast.Expr]string {
	initialisers := map[ast.Expr]string{}
	for key, node := range r.decls {
		if spec, ok := node.(*ast.ValueSpec); ok {
			for i, rhs := range spec.Values {
				initialisers[rhs] = fmt.Sprintf("%s[%d]", key, i)
			}
		}
	}
	return initialisers
}

// orderFreeEntries are the entries of the compared units' initialisation orders whose start-up is order-free
// (startup.orderFree): with no effect and no package-level variable read, the initialiser gives the same value at any
// place in the order, and no initialiser whose reads Go's order follows can observe where it ran. dynamic are the
// entries whose start-up makes a call the judge does not follow (startup.dynamic): through an interface method, a
// function value or a function outside the test files, such an initialiser may read an order-free variable with no
// initialisation dependency on it, so it sees the variable set only when the variable comes first.
func (r *rewrittenSide) orderFreeEntries(dirs map[string]bool) (free, dynamic map[string]bool) {
	initialisers := r.initialiserKeys()
	j := newStartupJudge(r.side)
	free, dynamic = map[string]bool{}, map[string]bool{}
	for _, cu := range r.side.units {
		if len(cu.unit.files) == 0 || !dirs[path.Dir(cu.unit.files[0])] {
			continue
		}
		for _, initializer := range cu.info.InitOrder {
			key, s := r.initializerKey(initializer, initialisers), j.exprs(cu.info, initializer.Rhs)
			free[key], dynamic[key] = s.orderFree(), s.dynamic
		}
	}
	return free, dynamic
}

// ordersOf is one unit's orders.
func (r *rewrittenSide) ordersOf(cu typeCheckedUnit, initialisers map[ast.Expr]string) packageOrders {
	orders := packageOrders{r.initialisationOrder(cu, initialisers)}
	for _, name := range cu.unit.files {
		if !strings.HasSuffix(name, "_test.go") {
			continue
		}
		file := r.side.files[name]
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil {
				continue
			}
			obj := cu.info.Defs[fn.Name]
			if kind := goTestKind(obj); kind > 0 && (kind < 4 || exampleOutput(fn, file.Comments) != "") {
				orders[kind] = append(orders[kind], r.keyer.key(obj))
			}
		}
	}
	return orders
}

// initialisationOrder is the unit's types.Info.InitOrder, each initialiser by its initializerKey.
func (r *rewrittenSide) initialisationOrder(cu typeCheckedUnit, initialisers map[ast.Expr]string) []string {
	var order []string
	for _, initializer := range cu.info.InitOrder {
		order = append(order, r.initializerKey(initializer, initialisers))
	}
	return order
}

// initializerKey names an initialiser by its variables' symbolic keys, one that sets only blank variables by its
// declaration's canonical key and its place in it.
func (r *rewrittenSide) initializerKey(initializer *types.Initializer, initialisers map[ast.Expr]string) string {
	var keys []string
	for _, v := range initializer.Lhs {
		if v.Name() != "_" {
			keys = append(keys, r.keyer.key(v))
		}
	}
	if len(keys) == 0 {
		return initialisers[initializer.Rhs]
	}
	return strings.Join(keys, ",")
}

// goTestKind is the orderedKinds index of a package-level function go test runs by its name, 0 for any other
// (TestMain and a helper included).
func goTestKind(obj types.Object) int {
	if obj == nil || !isTestFunctionName(obj.Name()) {
		return 0
	}
	parameter := ""
	for p := range obj.Type().(*types.Signature).Params().Variables() {
		parameter += p.Type().String()
	}
	switch parameter {
	case "*testing.T":
		return 1
	case "*testing.B":
		return 2
	case "*testing.F":
		return 3
	case "":
		return 4
	}
	return 0
}

// exampleOutputPrefix is go/doc's output comment of an example: "Output:" or "Unordered output:", in any case.
var exampleOutputPrefix = regexp.MustCompile(`(?i)^[[:space:]]*(unordered )?output:`)

// exampleOutput is the output comment of an example function as go test reads it, the last comment of its body when
// that begins with exampleOutputPrefix: the whole text of the group. "" for any other function.
func exampleOutput(fn *ast.FuncDecl, comments []*ast.CommentGroup) string {
	name := fn.Name.Name[strings.LastIndexByte(fn.Name.Name, '.')+1:] // a rewritten name is its symbolic key
	if fn.Recv != nil || fn.Body == nil || !strings.HasPrefix(name, "Example") || !isTestFunctionName(name) {
		return ""
	}
	last := ""
	for _, group := range comments {
		if group.Pos() >= fn.Body.Pos() && group.End() <= fn.Body.End() {
			last = group.Text()
		}
	}
	if !exampleOutputPrefix.MatchString(last) {
		return ""
	}
	return last
}

// exampleOutputs maps each example function of a _test.go file to its output comment, by the declaration's position:
// what go test compares, so it is compared with the declaration as a directive is.
func exampleOutputs(name string, file *ast.File) map[token.Pos]string {
	if !strings.HasSuffix(name, "_test.go") {
		return nil
	}
	outputs := map[token.Pos]string{}
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok {
			if output := exampleOutput(fn, file.Comments); output != "" {
				outputs[fn.Pos()] = "output comment:\n" + output
			}
		}
	}
	return outputs
}
