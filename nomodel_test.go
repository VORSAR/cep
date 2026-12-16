package cep_test

// TestHandleReachesNoModel: no value reachable from a Runtime or an AppHandle (func values excluded) has a type from
// internal/model.

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/vorsar/cep"
	"github.com/vorsar/cep/internal/partition"
)

// fcWalk reports every value reachable from v whose type is from internal/model, by its path, and adds the type of each
// value it visits to types. It reads unexported fields without their locks, so no goroutine may be writing them.
func fcWalk(t *testing.T, v reflect.Value, path string, seen map[uintptr]bool, types map[reflect.Type]bool) {
	if !v.IsValid() {
		return
	}
	ty := v.Type()
	types[ty] = true
	if strings.HasSuffix(ty.PkgPath(), "/internal/model") {
		t.Errorf("%s holds a %s (internal/model is reachable from the facade)", path, ty)
		return
	}
	switch v.Kind() {
	case reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return
	case reflect.Ptr, reflect.Interface:
		if v.IsNil() {
			return
		}
		if v.Kind() == reflect.Ptr {
			if seen[v.Pointer()] {
				return
			}
			seen[v.Pointer()] = true
		}
		fcWalk(t, v.Elem(), path+"→"+ty.String(), seen, types)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			fcWalk(t, v.Field(i), path+"."+ty.Field(i).Name, seen, types)
		}
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice && v.Len() > 0 {
			if seen[v.Pointer()] {
				return
			}
			seen[v.Pointer()] = true
		}
		for i := 0; i < v.Len(); i++ {
			fcWalk(t, v.Index(i), path+"[]", seen, types)
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			fcWalk(t, k, path+"{key}", seen, types)
			fcWalk(t, v.MapIndex(k), path+"{}", seen, types)
		}
	}
}

func TestHandleReachesNoModel(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	_, bind := fcSink("RiskAlerts")
	h := fcDeploy(t, ctx, r, "09", fcExampleWithoutExpects(t, "09-params-and-quoting.cep"), bind, cep.WithParam("threshold", "0.5"))

	// A shard's fields belong to its goroutine alone, so the walk starts once every goroutine has returned. Close with an
	// ended context stops them and removes no app, so each shard still holds the rule it built, which a full Close frees.
	// The second Close waits for the goroutines, so all their writes happen before the walk.
	ended, end := context.WithCancel(ctx)
	end()
	if err := r.Close(ended); !errors.Is(err, context.Canceled) {
		t.Fatalf("Close with an ended context: %v; want context.Canceled", err)
	}
	if err := r.Close(ctx); err != nil {
		t.Fatalf("second Close: %v (state: every goroutine of the runtime returned)", err)
	}

	seen, types := map[uintptr]bool{}, map[reflect.Type]bool{}
	fcWalk(t, reflect.ValueOf(r), "Runtime", seen, types)
	fcWalk(t, reflect.ValueOf(h), "AppHandle", seen, types)
	if !types[reflect.TypeFor[*partition.Rule]()] {
		t.Error("the walk reached no shard's rule: the app was removed before the walk, so the shards' state went unchecked")
	}
}
