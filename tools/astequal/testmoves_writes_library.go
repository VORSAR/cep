package main

import (
	"go/types"
	"slices"
	"strings"
)

// What a function outside the module does with the memory it is given. It may write any of it, unless it is listed here
// as one that only reads, or writes behind one argument. One that only reads may still run the code it is given: a
// function, or a method of a value it prints, encodes or compares.

// What a function outside the module writes of the memory it is given, beside the index of the one argument whose.
const (
	onlyReceiver = -1
	nothing      = -2
	everything   = -3
)

// readingPackages are the packages whose functions write nothing of the memory they are given, but for those
// libraryWrites lists and the methods of a pointer, which may change what it points to: an expression's do not.
var readingPackages = map[string]bool{"context": true, "errors": true, "regexp": true, "strings": true, "testing": true,
	"time": true, "unicode": true, "unicode/utf8": true}

// libraryWrites are the functions outside the module that write nothing of the memory they are given, or only the
// receiver's or the named argument's.
var libraryWrites = map[string]int{
	"(*bytes.Buffer).Len": nothing, "(*bytes.Buffer).String": nothing, "(*bytes.Buffer).Write": onlyReceiver,
	"(*encoding/json.Encoder).Encode": onlyReceiver, "(*go/types.Config).Check": 3,
	"(*os/exec.Cmd).Environ":  nothing,
	"(*regexp.Regexp).Expand": 0, "(*regexp.Regexp).ExpandString": 0, "(*regexp.Regexp).FindReaderIndex": 0,
	"(*regexp.Regexp).FindReaderSubmatchIndex": 0, "(*regexp.Regexp).Longest": onlyReceiver,
	"(*regexp.Regexp).MatchReader": 0, "(*regexp.Regexp).UnmarshalText": onlyReceiver, "regexp.MatchReader": 1,
	"(*strings.Builder).Cap": nothing, "(*strings.Builder).Len": nothing, "(*strings.Builder).String": nothing,
	"(*strings.Reader).Len": nothing, "(*strings.Reader).Size": nothing, "(*strings.Replacer).Replace": nothing,
	"(*sync.Pool).Get": nothing, "(*sync.Pool).Put": nothing, // a pool gives what any code may reuse
	"(*sync/atomic.Int32).Load": nothing, "(*sync/atomic.Int64).Load": nothing, "(*time.Location).String": nothing,
	"(encoding/binary.bigEndian).Uint16": nothing, "(encoding/binary.bigEndian).Uint32": nothing,
	"(encoding/binary.bigEndian).Uint64": nothing, "(encoding/binary.littleEndian).Uint16": nothing,
	"(encoding/binary.littleEndian).Uint32": nothing, "(encoding/binary.littleEndian).Uint64": nothing,
	"(time.Time).AppendBinary": 0, "(time.Time).AppendFormat": 0, "(time.Time).AppendText": 0,
	"bytes.Clone": nothing, "bytes.Contains": nothing, "bytes.Equal": nothing, "bytes.Fields": nothing,
	"bytes.HasPrefix": nothing, "bytes.NewReader": nothing, "bytes.ReplaceAll": nothing, "bytes.Split": nothing,
	"bytes.TrimSpace": nothing, "crypto/sha256.Sum256": nothing, "encoding/hex.EncodeToString": nothing,
	"encoding/json.Marshal": nothing, "encoding/json.Unmarshal": 1, "encoding/json/v2.Marshal": nothing,
	"encoding/json/v2.Unmarshal": 1, "errors.As": 1, "fmt.Errorf": nothing, "fmt.Fprint": 0, "fmt.Fprintf": 0,
	"fmt.Fprintln": 0,
	"fmt.Print":    nothing, "fmt.Printf": nothing, "fmt.Println": nothing,
	"fmt.Sprint": nothing, "fmt.Sprintf": nothing, "fmt.Sprintln": nothing, "maps.Clone": nothing, "maps.Copy": 0,
	"maps.Equal": nothing, "maps.Keys": nothing, "maps.Values": nothing, "os.WriteFile": nothing,
	"reflect.DeepEqual": nothing, "reflect.TypeOf": nothing, "reflect.ValueOf": nothing,
	"slices.BinarySearch": nothing, "slices.Clone": nothing, "slices.Collect": nothing, "slices.Concat": nothing,
	"slices.Contains": nothing, "slices.ContainsFunc": nothing, "slices.Equal": nothing, "slices.EqualFunc": nothing,
	"slices.Index": nothing, "slices.IndexFunc": nothing, "slices.IsSorted": nothing, "slices.Max": nothing,
	"slices.Min": nothing, "slices.Sorted": nothing, "slices.SortedFunc": nothing, "slices.Values": nothing,
	"unicode/utf8.AppendRune": 0, "unicode/utf8.EncodeRune": 0,
}

// calledMethods are the methods a listed function may call of a value it is given: those that give a value's text or
// its encoding, read one, or compare an error.
var calledMethods = []string{"AppendBinary", "AppendText", "As", "Error", "Format", "GoString", "Is", "IsZero",
	"MarshalBinary", "MarshalJSON", "MarshalJSONTo", "MarshalText", "String", "UnmarshalBinary", "UnmarshalJSON",
	"UnmarshalJSONFrom", "UnmarshalText", "Unwrap"}

// copyingFuncs give a copy of their argument's elements, and encodingFuncs new memory that tells of their argument.
var (
	copyingFuncs  = []string{"bytes.Clone", "maps.Clone", "slices.Clone", "slices.Concat"}
	encodingFuncs = []string{"encoding/json.Marshal", "encoding/json/v2.Marshal"}
)

// libraryWritesTo reports that the function fn, declared outside the module, may write its argument i, or for -1 its
// receiver.
func libraryWritesTo(fn *types.Func, i int) bool {
	writes := libraryWrite(fn)
	return writes == everything || writes == i
}

// libraryWrite is what the function fn, declared outside the module, writes of the memory it is given.
func libraryWrite(fn *types.Func) int {
	if writes, listed := libraryWrites[fn.FullName()]; listed {
		return writes
	}
	recv := fn.Signature().Recv()
	if recv != nil && types.TypeString(recv.Type(), nil) == "reflect.Value" && !writesValue(fn.Name()) {
		return nothing
	}
	path := fn.Pkg().Path()
	if readingPackages[path] && (recv == nil || !isPointer(recv.Type()) || isHandle(recv.Type()) || path == "regexp") {
		return nothing
	}
	return everything
}

// writesValue reports a method of reflect's Value that changes what it describes, or runs it.
func writesValue(name string) bool {
	return strings.HasPrefix(name, "Set") || slices.Contains([]string{"Call", "CallSlice", "Clear", "Close", "Grow",
		"Recv", "Send", "Seq", "Seq2", "TryRecv", "TrySend"}, name)
}

// typeNames are named types, each as <package path>.<Name>, the same for the copies of a package its test variants
// make.
type typeNames map[string]bool

// anyType stands in typeNames for an interface, whose value may be of any type.
const anyType = "any"

// heldTypes are the named types a value of type t may be, hold or refer to.
func heldTypes(t types.Type) typeNames {
	held, seen := typeNames{}, map[types.Type]bool{}
	for queue := []types.Type{t}; len(queue) > 0; queue = queue[1:] {
		at := types.Unalias(queue[0])
		if seen[at] {
			continue
		}
		seen[at] = true
		if named, ok := at.(*types.Named); ok && named.Obj().Pkg() != nil {
			held[varName(named.Obj())] = true
		}
		switch u := at.Underlying().(type) {
		case *types.Interface:
			held[anyType] = true
		case *types.Struct:
			for f := range u.Fields() {
				queue = append(queue, f.Type())
			}
		case *types.Tuple:
			for v := range u.Variables() {
				queue = append(queue, v.Type())
			}
		default:
			queue = append(queue, elementTypes(at)...)
		}
	}
	return held
}
