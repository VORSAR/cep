package cep_test

// TestHandleReachesNoModel: no value reachable from a Runtime or an AppHandle has a type from internal/model. Func
// values are the one exclusion (the plan keeps the model through closures); every other value is read, or reported as
// a blind spot, which fails the test. The TestModelWalk tests plant values where the walk must still find or report
// them: inside the runtime's list of apps, at an address already walked, past a slice's length, under a NaN map key,
// in a sync.Map, in a channel's buffer, and behind an unsafe pointer or a channel it cannot read.

import (
	"context"
	"errors"
	"math"
	"reflect"
	goruntime "runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"weak"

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

// fcWalker walks every value reachable from a root and records each one whose type is from internal/model, and the type
// of each value it visits. Func values are the one exclusion: the plan keeps the model through closures by design, and
// reflection cannot reach a closure's captured variables. Everything else is read, or reported as a blind spot where
// reflection could read it only by unsafe means: a non-nil unsafe pointer (an atomic pointer whose Load reflection may
// not call, in an unexported field, among them), a non-empty channel it may not receive from and send back to, and a
// closed one whose items it cannot put back. A sync.Map is read through Range; one whose Range reflection may not call
// ends at the unsafe pointer that holds its entries. A slice is read to its capacity, a map through MapRange. A value
// the test read through an accessor (readThrough) stands in once for the atomic pointer that holds it. The walk reads
// unexported fields without their locks and receives from channels, so no goroutine may be using them.
type fcWalker struct {
	seen  map[fcSeen]bool       // the pointers, slices, maps and channels already walked
	types map[reflect.Type]bool // the type of each value visited
	found []fcFound
	blind []string // each blind spot: where it is and why the walk cannot read it
	// through holds, by the target type of an atomic pointer reflection may not Load, the value the test read through an
	// accessor in its place
	through map[reflect.Type]reflect.Value
}

// fcSeen keys a walked pointer, slice, map or channel by its address and its type, since a struct and its first field
// share an address, as do an array and its first element: keyed by the address alone, the second one reached would go
// unwalked. A slice's capacity is part of the key, since the walk reads a slice to its capacity: two slices of one type
// at one address and of one capacity cover the same elements.
type fcSeen struct {
	addr uintptr
	ty   reflect.Type
	n    int
}

func newFcWalker() *fcWalker {
	return &fcWalker{seen: map[fcSeen]bool{}, types: map[reflect.Type]bool{}, through: map[reflect.Type]reflect.Value{}}
}

// readThrough lets target, which the test read through an accessor, stand in for the atomic pointer that holds it (an
// atomic.Pointer of target's type), once: a second such pointer is a blind spot.
func (w *fcWalker) readThrough(target any) {
	w.through[reflect.PointerTo(reflect.TypeOf(target))] = reflect.ValueOf(target)
}

// visit marks the pointer, slice, map or channel v as walked and reports whether it already was.
func (w *fcWalker) visit(v reflect.Value) bool {
	k := fcSeen{addr: v.Pointer(), ty: v.Type()}
	if v.Kind() == reflect.Slice {
		k.n = v.Cap()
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
	case reflect.Func:
		return
	case reflect.Chan:
		w.walkChan(v, path)
	case reflect.UnsafePointer:
		if !v.IsNil() {
			w.blind = append(w.blind, path+": an unsafe pointer, which reflection reads only by unsafe means")
		}
	case reflect.Ptr, reflect.Interface:
		if v.IsNil() || v.Kind() == reflect.Ptr && w.visit(v) {
			return
		}
		w.walk(v.Elem(), path+"→"+ty.String())
	case reflect.Struct:
		w.walkStruct(v, path)
	case reflect.Slice:
		if v.IsNil() || w.visit(v) {
			return
		}
		// to its capacity: the array past the slice's length still holds what was put there
		w.walkElems(v.Slice3(0, v.Cap(), v.Cap()), path)
	case reflect.Array:
		w.walkElems(v, path)
	case reflect.Map:
		if v.IsNil() || w.visit(v) {
			return
		}
		// MapRange, not a lookup by each key: a NaN key finds no entry
		for it := v.MapRange(); it.Next(); {
			w.walk(it.Key(), path+"{key}")
			w.walk(it.Value(), path+"{}")
		}
	}
}

// walkElems walks each element of the slice or array v.
func (w *fcWalker) walkElems(v reflect.Value, path string) {
	for i := range v.Len() {
		w.walk(v.Index(i), path+"[]")
	}
}

// walkStruct walks v's fields. A sync.Map keeps its entries in nodes it reaches through unsafe casts, so the walk reads
// it through Range, as the code that holds it does; a sync/atomic Pointer keeps its target as an unsafe pointer, so the
// walk reads it through Load, or reads the value the test read through an accessor in its place. One whose method
// reflection may not call (in an unexported field, or a copy with no address) it walks by its fields, where the unsafe
// pointer is a blind spot.
func (w *fcWalker) walkStruct(v reflect.Value, path string) {
	ty := v.Type()
	callable := v.CanAddr() && v.CanInterface()
	switch {
	case ty == reflect.TypeFor[sync.Map]() && callable:
		v.Addr().Interface().(*sync.Map).Range(func(key, value any) bool {
			w.walk(reflect.ValueOf(key), path+".Range(){key}")
			w.walk(reflect.ValueOf(value), path+".Range(){}")
			return true
		})
		return
	case ty.PkgPath() == "sync/atomic" && strings.HasPrefix(ty.Name(), "Pointer["):
		if callable {
			w.walk(v.Addr().MethodByName("Load").Call(nil)[0], path+".Load()")
			return
		}
		// the target type is the element of the pointer's first field, [0]*T
		if f := ty.Field(0).Type; f.Kind() == reflect.Array {
			if target, ok := w.through[f.Elem()]; ok {
				delete(w.through, f.Elem())
				w.walk(target, path+"(through its accessor)")
				return
			}
		}
	}
	for i := range v.NumField() {
		w.walk(v.Field(i), path+"."+ty.Field(i).Name)
	}
}

// walkChan reads a non-empty channel's buffer: it takes every item, puts each back in order, so the buffer is as it
// was, then walks them. A channel reflection may not receive from and send to (in an unexported field, or one-way) is
// a blind spot, as is a closed one, whose items cannot go back. An empty buffer holds nothing: a sender blocked on the
// channel holds its item itself, and the walk runs once no goroutine is left.
func (w *fcWalker) walkChan(v reflect.Value, path string) {
	if v.IsNil() || v.Len() == 0 || w.visit(v) {
		return
	}
	if !v.CanInterface() || v.Type().ChanDir() != reflect.BothDir {
		w.blind = append(w.blind, path+": a channel whose buffer reflection may not receive from and send back to")
		return
	}
	var items []reflect.Value
	closed := false
	for {
		x, ok := v.TryRecv()
		if !ok {
			closed = x.IsValid() // a closed channel gives its element's zero value; an open, empty one gives none
			break
		}
		items = append(items, x)
	}
	if closed {
		w.blind = append(w.blind, path+": a closed channel, whose items the walk took and cannot put back")
	}
	for _, x := range items {
		if closed || !v.TrySend(x) {
			if !closed {
				w.blind = append(w.blind, path+": a channel whose items do not all fit back in its buffer")
			}
			break
		}
	}
	for _, x := range items {
		w.walk(x, path+"<-")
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
	w.readThrough(cep.AppListOf(r))
	w.walk(reflect.ValueOf(r), "Runtime")
	w.walk(reflect.ValueOf(h), "AppHandle")
	for _, f := range w.found {
		t.Errorf("%s holds a %s (internal/model is reachable from the facade)", f.path, f.ty)
	}
	for _, b := range w.blind {
		t.Errorf("the walk cannot read %s, so a model value there would go unseen", b)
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
// behind an atomic pointer and is read through cep.AppListOf, is found, by a path through that list. The recording
// leaves one blind spot and no other: the app's recording queue, an unexported channel the walk may not receive from,
// still holds the header the deploy queued first.
func TestModelWalkSeesInsideTheAppList(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	planted := fcModelValue(t)
	r := fcNew(t, cep.Config{})
	_, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind, cep.WithRecording(&fcModelWriter{held: planted}))
	fcQuiesce(t, ctx, r)

	w := newFcWalker()
	w.readThrough(cep.AppListOf(r))
	w.walk(reflect.ValueOf(r), "Runtime")
	w.walk(reflect.ValueOf(h), "AppHandle")
	if len(w.found) != 1 {
		t.Fatalf("the walk found %d model values %v; want 1, the planted %T inside the app list", len(w.found), w.found, planted)
	}
	if f := w.found[0]; f.ty != reflect.TypeOf(planted) || !strings.Contains(f.path, ".apps") {
		t.Errorf("the walk found a %s at %s; want the planted %T, by a path through the runtime's apps", f.ty, f.path, planted)
	}
	recQueue := "Runtime→*cep.Runtime.rt→*runtime.Runtime.apps(through its accessor)[]→*runtime.appState.rec→" +
		"*runtime.recQ.q: a channel whose buffer reflection may not receive from and send back to"
	if !slices.Equal(w.blind, []string{recQueue}) {
		t.Errorf("the walk reported blind spots %v; want only the recording queue: %s", w.blind, recQueue)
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
// reported as a blind spot, never skipped in silence. A weak pointer holds one for as long as it exists, whatever the
// collector does: two collections between the plant and the walk leave it in place.
func TestModelWalkReportsAnUnsafePointerItCannotRead(t *testing.T) {
	t.Parallel()
	planted := fcModelValue(t)
	held := weak.Make(&planted) // a model value the walk cannot see behind the weak pointer
	goruntime.GC()
	goruntime.GC()
	w := newFcWalker()
	w.walk(reflect.ValueOf(&held), "weak")
	if len(w.blind) != 1 {
		t.Errorf("the walk reported blind spots %v (found %v); want the weak pointer's unsafe pointer", w.blind, w.found)
	}
	goruntime.KeepAlive(planted) // the weak pointer's target lives through the walk
}

// TestModelWalkSeesASyncMapsEntries: a model value stored in a sync.Map, as a value or as a key, is found. The map
// keeps its entries in nodes it reaches through unsafe casts, so its fields alone show none of them.
func TestModelWalkSeesASyncMapsEntries(t *testing.T) {
	t.Parallel()
	planted := fcModelValue(t)
	for _, tc := range []struct {
		name  string
		store func(m *sync.Map)
	}{
		{"as a value", func(m *sync.Map) { m.Store("key", planted) }},
		{"as a key", func(m *sync.Map) { m.Store(planted, "value") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var m sync.Map
			tc.store(&m)
			w := newFcWalker()
			w.walk(reflect.ValueOf(&m), "map")
			if len(w.found) != 1 || w.found[0].ty != reflect.TypeOf(planted) {
				t.Errorf("the walk found %v (blind spots %v); want the planted %T inside the sync.Map", w.found, w.blind, planted)
			}
		})
	}
}

// fcSyncMapHolder holds a sync.Map in an unexported field, whose Range reflection may not call.
type fcSyncMapHolder struct{ m sync.Map }

// TestModelWalkReportsASyncMapItCannotRange: a sync.Map in an unexported field, whose entries the walk can reach only
// through Range, which reflection may not call there, is reported as a blind spot, never skipped in silence.
func TestModelWalkReportsASyncMapItCannotRange(t *testing.T) {
	t.Parallel()
	var h fcSyncMapHolder
	h.m.Store("key", fcModelValue(t))
	w := newFcWalker()
	w.walk(reflect.ValueOf(&h), "holder")
	if len(w.blind) != 1 {
		t.Errorf("the walk reported blind spots %v (found %v); want the one sync.Map", w.blind, w.found)
	}
}

// fcAtomicHolder holds an atomic pointer in an unexported field, whose Load reflection may not call, and one in an
// exported field, whose Load it may.
type fcAtomicHolder struct {
	hidden atomic.Pointer[any]
	Shown  atomic.Pointer[any]
}

// TestModelWalkReadsAnAtomicPointerOnlyThroughLoad: a model value behind an exported atomic pointer is found through
// its Load; one behind an unexported atomic pointer, whose Load reflection may not call, is reported as a blind spot.
func TestModelWalkReadsAnAtomicPointerOnlyThroughLoad(t *testing.T) {
	t.Parallel()
	planted := fcModelValue(t)
	for _, tc := range []struct {
		name             string
		store            func(h *fcAtomicHolder)
		wantFound, blind int
	}{
		{"exported: read", func(h *fcAtomicHolder) { h.Shown.Store(&planted) }, 1, 0},
		{"unexported: a blind spot", func(h *fcAtomicHolder) { h.hidden.Store(&planted) }, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var h fcAtomicHolder
			tc.store(&h)
			w := newFcWalker()
			w.walk(reflect.ValueOf(&h), "holder")
			if len(w.found) != tc.wantFound || len(w.blind) != tc.blind {
				t.Errorf("the walk found %v with blind spots %v; want %d found and %d blind", w.found, w.blind, tc.wantFound,
					tc.blind)
			}
		})
	}
}

// TestModelWalkSeesASlicesTailBeyondItsLength: a model value in a slice's array between its length and its capacity,
// which the array still holds, is found.
func TestModelWalkSeesASlicesTailBeyondItsLength(t *testing.T) {
	t.Parallel()
	planted := fcModelValue(t)
	for _, tc := range []struct {
		name string
		cut  func(s []any) []any
	}{
		{"a slice cut to length 0", func(s []any) []any { return s[:0] }},
		{"a slice cut before the value", func(s []any) []any { return s[:1] }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cut := tc.cut([]any{nil, planted})
			w := newFcWalker()
			w.walk(reflect.ValueOf(&cut), "slice")
			if len(w.found) != 1 || w.found[0].ty != reflect.TypeOf(planted) {
				t.Errorf("the walk found %v; want the planted %T beyond the slice's length %d", w.found, planted, len(cut))
			}
		})
	}
}

// TestModelWalkSeesAMapEntryUnderANaNKey: a model value stored under a NaN key, which no lookup by that key finds, is
// found.
func TestModelWalkSeesAMapEntryUnderANaNKey(t *testing.T) {
	t.Parallel()
	planted := fcModelValue(t)
	m := map[float64]any{math.NaN(): planted}
	w := newFcWalker()
	w.walk(reflect.ValueOf(m), "map")
	if len(w.found) != 1 || w.found[0].ty != reflect.TypeOf(planted) {
		t.Errorf("the walk found %v; want the planted %T under the NaN key", w.found, planted)
	}
}

// TestModelWalkSeesAChannelsBufferedItems: a model value queued in the buffer of a channel the walk may receive from
// and send to is found, and the walk leaves the buffer as it found it: the same items in the same order.
func TestModelWalkSeesAChannelsBufferedItems(t *testing.T) {
	t.Parallel()
	planted := fcModelValue(t)
	for _, tc := range []struct {
		name string
		root func(c chan any) any
	}{
		{"a channel", func(c chan any) any { return c }},
		{"a channel in an exported field", func(c chan any) any { return &struct{ C chan any }{C: c} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := make(chan any, 3)
			c <- "first"
			c <- planted
			w := newFcWalker()
			w.walk(reflect.ValueOf(tc.root(c)), "root")
			if len(w.found) != 1 || w.found[0].ty != reflect.TypeOf(planted) || len(w.blind) != 0 {
				t.Errorf("the walk found %v with blind spots %v; want the planted %T in the channel's buffer and no blind spot",
					w.found, w.blind, planted)
			}
			if len(c) != 2 {
				t.Fatalf("the channel holds %d items after the walk; want the 2 it held before", len(c))
			}
			if first, second := <-c, <-c; first != "first" || second != planted {
				t.Errorf("the channel gives %v then %v after the walk; want %q then the planted value, as queued", first,
					second, "first")
			}
		})
	}
}

// fcChanHolder holds a channel in an unexported field, which reflection may not receive from.
type fcChanHolder struct{ c chan any }

// TestModelWalkReportsAChannelItCannotReadAndPutBack: a non-empty channel the walk may not receive from (in an
// unexported field) or may not send back to (receive-only), and a closed one, whose items it can take but not put
// back, are reported as blind spots, never skipped in silence.
func TestModelWalkReportsAChannelItCannotReadAndPutBack(t *testing.T) {
	t.Parallel()
	planted := fcModelValue(t)
	for _, tc := range []struct {
		name string
		root func(c chan any) any
	}{
		{"a channel in an unexported field", func(c chan any) any { return &fcChanHolder{c: c} }},
		{"a receive-only channel", func(c chan any) any { return (<-chan any)(c) }},
		{"a closed channel", func(c chan any) any { close(c); return c }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := make(chan any, 1)
			c <- planted
			w := newFcWalker()
			w.walk(reflect.ValueOf(tc.root(c)), "root")
			if len(w.blind) != 1 {
				t.Errorf("the walk reported blind spots %v (found %v); want the one channel", w.blind, w.found)
			}
		})
	}
}
