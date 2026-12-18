package cep_test

// TestHandleReachesNoModel: no value reachable from a Runtime or an AppHandle (func values excluded) has a type from
// internal/model. The TestModelWalk tests plant values where the walk must still find them: inside the runtime's list
// of apps, at an address already walked, and behind an unsafe pointer it cannot read.

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/vorsar/cep"
	"github.com/vorsar/cep/internal/parser"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/runtime"
)

// fcFound is one internal/model value the walk reached: its path from the root and its type.
type fcFound struct {
	path string
	ty   reflect.Type
}

// fcWalker walks every value reachable from a root, func values excluded, and records each one whose type is from
// internal/model, and the type of each value it visits. It reads unexported fields without their locks, so no goroutine
// may be writing them.
type fcWalker struct {
	seen  map[fcSeen]bool       // the pointers, slices and maps already walked
	types map[reflect.Type]bool // the type of each value visited
	found []fcFound
	// blind is the path of each non-nil unsafe pointer the walk could not read: it does not know its target's type
	blind []string
}

// fcSeen keys a walked pointer, slice or map by its address and its type, since a struct and its first field share an
// address, as do an array and its first element: keyed by the address alone, the second one reached would go unwalked.
// A slice's length is part of the key, since a shorter slice of the same array, walked first, would hide the tail.
type fcSeen struct {
	addr uintptr
	ty   reflect.Type
	n    int
}

func newFcWalker() *fcWalker {
	return &fcWalker{seen: map[fcSeen]bool{}, types: map[reflect.Type]bool{}}
}

// visit marks the pointer, slice or map v as walked and reports whether it already was.
func (w *fcWalker) visit(v reflect.Value) bool {
	k := fcSeen{addr: v.Pointer(), ty: v.Type()}
	if v.Kind() == reflect.Slice {
		k.n = v.Len()
	}
	if w.seen[k] {
		return true
	}
	w.seen[k] = true
	return false
}

func (w *fcWalker) walk(v reflect.Value, path string) {
	if !v.IsValid() {
		return
	}
	ty := v.Type()
	w.types[ty] = true
	if strings.HasSuffix(ty.PkgPath(), "/internal/model") {
		w.found = append(w.found, fcFound{path: path, ty: ty})
		return
	}
	switch v.Kind() {
	case reflect.Func, reflect.Chan:
		return
	case reflect.UnsafePointer:
		if !v.IsNil() {
			w.blind = append(w.blind, path)
		}
	case reflect.Ptr, reflect.Interface:
		if v.IsNil() || v.Kind() == reflect.Ptr && w.visit(v) {
			return
		}
		w.walk(v.Elem(), path+"→"+ty.String())
	case reflect.Struct:
		w.walkStruct(v, path)
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice && (v.IsNil() || w.visit(v)) {
			return
		}
		for i := range v.Len() {
			w.walk(v.Index(i), path+"[]")
		}
	case reflect.Map:
		if v.IsNil() || w.visit(v) {
			return
		}
		for _, k := range v.MapKeys() {
			w.walk(k, path+"{key}")
			w.walk(v.MapIndex(k), path+"{}")
		}
	}
}

// walkStruct walks v's fields. A sync/atomic Pointer keeps its target as an unsafe pointer, so the walk reads it
// through its Load method instead, as the code that holds it does; one it has no address for (a copy) it walks by its
// fields, and a non-nil target there is a blind spot.
func (w *fcWalker) walkStruct(v reflect.Value, path string) {
	ty := v.Type()
	if ty.PkgPath() == "sync/atomic" && strings.HasPrefix(ty.Name(), "Pointer[") && v.CanAddr() {
		// Load is not callable on a value read from an unexported field; the same field's address, reopened by NewAt
		// as a value of its own type, is.
		p := reflect.NewAt(ty, v.Addr().UnsafePointer())
		w.walk(p.MethodByName("Load").Call(nil)[0], path+".Load()")
		return
	}
	for i := range v.NumField() {
		w.walk(v.Field(i), path+"."+ty.Field(i).Name)
	}
}

// fcQuiesce stops every goroutine of r and keeps its apps. A shard's fields belong to its goroutine alone, so a walk
// starts once every goroutine has returned. Close with an ended context stops them and removes no app, so each shard
// still holds the rule it built, which a full Close frees. The second Close waits for the goroutines, so all their
// writes happen before the walk.
func fcQuiesce(t *testing.T, ctx context.Context, r *cep.Runtime) {
	t.Helper()
	ended, end := context.WithCancel(ctx)
	end()
	if err := r.Close(ended); !errors.Is(err, context.Canceled) {
		t.Fatalf("Close with an ended context: %v; want context.Canceled", err)
	}
	if err := r.Close(ctx); err != nil {
		t.Fatalf("second Close: %v (state: every goroutine of the runtime returned)", err)
	}
}

func TestHandleReachesNoModel(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	_, bind := fcSink("RiskAlerts")
	h := fcDeploy(t, ctx, r, "09", fcExampleWithoutExpects(t, "09-params-and-quoting.cep"), bind, cep.WithParam("threshold", "0.5"))
	fcQuiesce(t, ctx, r)

	w := newFcWalker()
	w.walk(reflect.ValueOf(r), "Runtime")
	w.walk(reflect.ValueOf(h), "AppHandle")
	for _, f := range w.found {
		t.Errorf("%s holds a %s (internal/model is reachable from the facade)", f.path, f.ty)
	}
	for _, b := range w.blind {
		t.Errorf("the walk cannot read the unsafe pointer at %s, so a model value behind it would go unseen", b)
	}
	if !w.types[reflect.TypeFor[*partition.Rule]()] {
		t.Error("the walk reached no shard's rule: the app was removed before the walk, so the shards' state went unchecked")
	}
	if !w.types[reflect.TypeFor[runtime.App]()] {
		t.Error("the walk reached no app in the runtime's list of apps, so the apps' state went unchecked")
	}
}

// fcModelWriter is a recording writer that also holds a value: deployed with WithRecording, it sits inside the app's
// recorder, which the runtime reaches only through its list of apps.
type fcModelWriter struct{ held any }

func (*fcModelWriter) Write(p []byte) (int, error) { return len(p), nil }

// fcModelValue is a value of an internal/model type, built by the parser (the facade's tests may not import the model).
func fcModelValue(t *testing.T) any {
	t.Helper()
	lit, err := parser.ParseLiteral("1")
	if err != nil {
		t.Fatalf("ParseLiteral: %v", err)
	}
	return lit
}

// TestModelWalkSeesInsideTheAppList: a model value reachable only through the runtime's list of apps, which sits
// behind an atomic pointer, is found, by a path through that list.
func TestModelWalkSeesInsideTheAppList(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	planted := fcModelValue(t)
	r := fcNew(t, cep.Config{})
	_, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind, cep.WithRecording(&fcModelWriter{held: planted}))
	fcQuiesce(t, ctx, r)

	w := newFcWalker()
	w.walk(reflect.ValueOf(r), "Runtime")
	w.walk(reflect.ValueOf(h), "AppHandle")
	if len(w.found) != 1 {
		t.Fatalf("the walk found %d model values %v; want 1, the planted %T inside the app list", len(w.found), w.found, planted)
	}
	if f := w.found[0]; f.ty != reflect.TypeOf(planted) || !strings.Contains(f.path, ".apps") {
		t.Errorf("the walk found a %s at %s; want the planted %T, by a path through the runtime's apps", f.ty, f.path, planted)
	}
}

// fcPair's first field shares the pair's address.
type fcPair struct {
	first int
	held  any
}

// fcFieldThenStruct reaches a pair through a pointer to its first field before a pointer to the pair.
type fcFieldThenStruct struct {
	first *int
	whole *fcPair
}

// fcPrefixThenSlice reaches a slice's array through a shorter slice of it first.
type fcPrefixThenSlice struct{ prefix, whole []any }

// TestModelWalkSeesValuesSharingAnAddress: a value the walk reaches second, at an address it has already walked as
// another type or as a shorter slice, is still walked: its model value is found.
func TestModelWalkSeesValuesSharingAnAddress(t *testing.T) {
	t.Parallel()
	planted := fcModelValue(t)
	pair := &fcPair{held: planted}
	list := []any{nil, planted}
	for _, tc := range []struct {
		name string
		root any
	}{
		{"a pointer to a struct's first field, then one to the struct", fcFieldThenStruct{&pair.first, pair}},
		{"a slice's prefix, then the whole slice", fcPrefixThenSlice{list[:1], list}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := newFcWalker()
			w.walk(reflect.ValueOf(tc.root), "root")
			if len(w.found) != 1 || w.found[0].ty != reflect.TypeOf(planted) {
				t.Errorf("the walk found %v; want the planted %T, reached second at an address already walked", w.found, planted)
			}
		})
	}
}

// TestModelWalkReportsAnUnsafePointerItCannotRead: a non-nil unsafe pointer the walk has no typed way to read is
// reported as a blind spot, never skipped in silence.
func TestModelWalkReportsAnUnsafePointerItCannotRead(t *testing.T) {
	t.Parallel()
	var pool sync.Pool // keeps its per-processor caches behind an unsafe pointer, which Get allocates
	_ = pool.Get()
	pool.Put(fcModelValue(t)) // a model value the walk cannot see there (Put may drop it under -race; Get's caches stay)
	w := newFcWalker()
	w.walk(reflect.ValueOf(&pool), "pool")
	if len(w.blind) == 0 {
		t.Errorf("the walk reported no blind spot in a sync.Pool after Get (found %v); want its unsafe pointer", w.found)
	}
}
