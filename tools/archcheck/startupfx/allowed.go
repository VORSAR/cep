package startupfx

import (
	"go/ast"
	"go/types"
)

// argRule is what an allowed function asks of its call beyond pure arguments.
type argRule int

const (
	pureArgs       argRule = iota // nothing more
	constArgs                     // every argument a constant
	fmtArgs                       // every argument one fmt calls no method of
	utcDate                       // time.Date's location is time.UTC
	utcFormat                     // (time.Time).Format's time is in UTC
	definitionArgs                // a parser definition built from constants (participle.go)
	flagCommand                   // a flag registration: allowed only as a whole initialiser (judgeInit)
)

// allowed are the library functions a start-up may call whose bodies the judge does not follow, by
// types.Func.FullName: each computes its result from its arguments and does nothing else, under its rule. A panic on
// bad input is allowed (regexp.MustCompile): a binary whose start-up panics fails every test it holds.
//   - fmt's functions call an argument's Error or String method, which may be the module's: their arguments are
//     constants, values of a basic type, nil, or package-level errors built by errors.New or fmt.Errorf.
//   - time.Date and (time.Time).Format use the process time zone, loaded from TZ once per binary, for a time in
//     time.Local: allowed only for a time known to be in UTC.
//   - flag's pointer forms register a flag on flag.CommandLine, which parsing (run time, not start-up) reads; the *Var
//     forms return nothing, so they can never be an initialiser.
//   - participle's parser builders build from a constant definition (participle.go).
//   - reflect.TypeOf gives the descriptor the compiler made of its argument's type, and calls none of its methods
//     (isTypeDescriptor allows that descriptor's Elem).
//   - sync.OnceValue and OnceValues keep their function for a later call.
var allowed = map[string]argRule{
	"errors.New":              pureArgs,
	"fmt.Errorf":              fmtArgs,
	"fmt.Sprintf":             fmtArgs,
	"math.Copysign":           pureArgs,
	"path/filepath.Join":      pureArgs,
	"reflect.TypeOf":          pureArgs,
	"regexp.MustCompile":      constArgs,
	"regexp.MustCompilePOSIX": constArgs,
	"strings.Count":           pureArgs,
	"strings.NewReplacer":     constArgs,
	"strings.Repeat":          pureArgs,
	"strings.Replace":         pureArgs,
	"sync.OnceValue":          pureArgs,
	"sync.OnceValues":         pureArgs,
	"time.Date":               utcDate,
	"time.UnixMilli":          pureArgs,
	"(time.Time).Format":      utcFormat,
	"(time.Time).UTC":         pureArgs,
	"(time.Time).UnixMilli":   pureArgs,
	"github.com/alecthomas/participle/v2.Lexer":            definitionArgs,
	"github.com/alecthomas/participle/v2.MustBuild":        definitionArgs,
	"github.com/alecthomas/participle/v2.UseLookahead":     definitionArgs,
	"github.com/alecthomas/participle/v2/lexer.MustSimple": definitionArgs,
	"flag.Bool":                flagCommand,
	"flag.Duration":            flagCommand,
	"flag.Float64":             flagCommand,
	"flag.Int":                 flagCommand,
	"flag.Int64":               flagCommand,
	"flag.String":              flagCommand,
	"flag.Uint":                flagCommand,
	"flag.Uint64":              flagCommand,
	"(*flag.FlagSet).Bool":     flagCommand,
	"(*flag.FlagSet).Duration": flagCommand,
	"(*flag.FlagSet).Float64":  flagCommand,
	"(*flag.FlagSet).Int":      flagCommand,
	"(*flag.FlagSet).Int64":    flagCommand,
	"(*flag.FlagSet).String":   flagCommand,
	"(*flag.FlagSet).Uint":     flagCommand,
	"(*flag.FlagSet).Uint64":   flagCommand,
}

// allowedCall judges a call of an allowed function whose receiver and arguments are pure and that loads no time zone
// (zoneFault).
func (w *walker) allowedCall(rule argRule, fn *types.Func, c *ast.CallExpr) string {
	name := fn.Origin().FullName()
	switch rule {
	case constArgs:
		if a := firstNot(c.Args, func(a ast.Expr) bool { return w.k.info.Types[a].Value != nil }); a != nil {
			return "calls " + name + " with an argument that is not a constant (" + types.ExprString(a) + ")"
		}
	case fmtArgs:
		if a := firstNot(c.Args, w.fmtSafe); a != nil {
			return "calls " + name + " with an argument whose methods fmt may call (" + types.ExprString(a) + ")"
		}
	case definitionArgs:
		return w.constantDefinition(name, c.Args)
	case flagCommand:
		return "calls " + name + " other than as a package-level variable's whole initialiser"
	}
	return ""
}

// isTypeDescriptor reports an expression whose value is reflect's own descriptor of a type: a call of reflect.TypeOf,
// or of Elem on such a one. Elem then only reads the descriptor. Any other reflect.Type may be the module's: a struct
// that embeds the interface implements it, with an Elem of its own.
func (w *walker) isTypeDescriptor(e ast.Expr) bool {
	c, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	fn, ok := w.callee(c.Fun).(*types.Func)
	return ok && (fn.FullName() == "reflect.TypeOf" || w.isDescriptorElem(fn, c))
}

// isDescriptorElem reports the call c of fn as Elem on reflect's own descriptor of a type.
func (w *walker) isDescriptorElem(fn *types.Func, c *ast.CallExpr) bool {
	return fn.FullName() == "(reflect.Type).Elem" && w.isTypeDescriptor(w.receiver(c.Fun))
}

// zoneFault is why a call of time.Date or (time.Time).Format may load the process time zone, or "" (for any other rule
// too).
func (w *walker) zoneFault(rule argRule, c *ast.CallExpr) string {
	switch {
	case rule == utcDate && !w.isUTC(c.Args[len(c.Args)-1]):
		return "calls time.Date with a location other than time.UTC (it loads the process time zone)"
	case rule == utcFormat && !w.inUTC(w.receiver(c.Fun)):
		return "calls (time.Time).Format on a time not known to be in UTC (it loads the process time zone)"
	}
	return ""
}

// firstNot is the first of args ok rejects, or nil.
func firstNot(args []ast.Expr, ok func(ast.Expr) bool) ast.Expr {
	for _, a := range args {
		if !ok(a) {
			return a
		}
	}
	return nil
}

// flagRegistration reports a call of a flag pointer form on flag.CommandLine (flag.Bool, flag.CommandLine.Bool).
func (w *walker) flagRegistration(c *ast.CallExpr) bool {
	fn, ok := w.callee(c.Fun).(*types.Func)
	if !ok || allowed[fn.FullName()] != flagCommand {
		return false
	}
	recv := w.receiver(c.Fun)
	return recv == nil || w.isPackageVar(recv, "flag", "CommandLine")
}

// isPackageVar reports e naming the package-level variable path.name.
func (w *walker) isPackageVar(e ast.Expr, path, name string) bool {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	v, ok := w.k.info.Uses[sel.Sel].(*types.Var)
	return ok && isPackageLevel(v) && varKey(v) == path+"."+name
}

// isUTC reports e naming time.UTC.
func (w *walker) isUTC(e ast.Expr) bool { return w.isPackageVar(e, "time", "UTC") }

// inUTC reports e computing a time in UTC: a call of (time.Time).UTC, or of time.Date in time.UTC.
func (w *walker) inUTC(e ast.Expr) bool {
	c, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	fn, ok := w.callee(c.Fun).(*types.Func)
	if !ok {
		return false
	}
	switch fn.FullName() {
	case "(time.Time).UTC":
		return true
	case "time.Date":
		return w.isUTC(c.Args[len(c.Args)-1])
	}
	return false
}

// fmtSafe reports an argument fmt calls no method of: nil, a value (a constant included) of a basic type, or a
// package-level error built by errors.New or fmt.Errorf. A constant of a named type may have a String method.
func (w *walker) fmtSafe(a ast.Expr) bool {
	tv := w.k.info.Types[a]
	if tv.IsNil() {
		return true
	}
	if _, ok := types.Unalias(tv.Type).(*types.Basic); ok {
		return true
	}
	v, ok := w.callee(a).(*types.Var)
	if !ok || w.p.untyped[v.Name()] {
		return false
	}
	init, ok := ast.Unparen(w.p.varSource(v).value).(*ast.CallExpr)
	if !ok {
		return false
	}
	fn, ok := w.p.objectIn(v, init.Fun).(*types.Func)
	return ok && (fn.FullName() == "errors.New" || fn.FullName() == "fmt.Errorf")
}

// ComputesFromArguments reports a library function a start-up may call that computes its result from its arguments
// alone: an allowed function but a flag's registration, which others can observe, and a parser builder, which calls
// its definition's methods.
func ComputesFromArguments(fn *types.Func) bool {
	rule, ok := allowed[fn.Origin().FullName()]
	return ok && rule != flagCommand && rule != definitionArgs
}
