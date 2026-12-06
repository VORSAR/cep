package cep_test

// The connector binding: the @source and @sink annotations reach the ConnectorFactory with their keys, and what the
// factory answers is checked at Deploy.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/vorsar/cep"
	cepio "github.com/vorsar/cep/io"
	"github.com/vorsar/cep/io/inmemory"
)

// stubFactory is a ConnectorFactory whose answers the test sets; keys records what each call was given.
type stubFactory struct {
	mu     sync.Mutex
	src    cepio.Source
	sink   cepio.Sink
	keys   []map[string]string
	panics bool
}

func (f *stubFactory) Source(typ string, keys map[string]string) (cepio.Source, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keys = append(f.keys, keys)
	return f.src, nil
}

func (f *stubFactory) Sink(typ string, keys map[string]string) (cepio.Sink, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keys = append(f.keys, keys)
	return f.sink, nil
}

const annotatedSrc = "language cep/0.1;\n" +
	"param u string = 'http://x';\n" +
	"@source(type = 'stdin')\n" +
	"stream S (k string, ts timestamp) time ts watermark bounded 1 min;\n" +
	"@sink(type = 'http', url = ${u}, @map(type = 'json'))\n" +
	"stream O (k string, ts timestamp);\n" +
	"rule F intent 'Forward.' from S select k insert into O;\n"

// deployRecoveringPanic runs Deploy and turns a panic into an error the test can report.
func deployRecoveringPanic(ctx context.Context, r *cep.Runtime, name, src string, opts ...cep.DeployOption) (h *cep.AppHandle, err error, panicked any) {
	defer func() { panicked = recover() }()
	h, err = r.Deploy(ctx, name, src, opts...)
	return h, err, nil
}

// TestDeployRefusesANilSinkFromTheFactory: a ConnectorFactory that returns (nil, nil) for a sink is the factory's fault,
// and Deploy reports it as an error; it does not panic on the caller's goroutine calling Accepts on a nil interface.
func TestDeployRefusesANilSinkFromTheFactory(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	f := &stubFactory{src: fcFuncSource(func(ctx context.Context, _ cepio.Emitter) error { <-ctx.Done(); return nil })}
	h, err, p := deployRecoveringPanic(ctx, r, "nilsink", annotatedSrc, cep.WithConnectors(f))
	if p != nil {
		t.Fatalf("Deploy with a factory whose Sink returns (nil, nil) panicked: %v; want an error naming stream O", p)
	}
	if err == nil || !strings.Contains(err.Error(), `"O"`) {
		t.Errorf("Deploy with a nil sink from the factory: handle %v, err %v; want an error naming stream O", h != nil, err)
	}
}

// TestDeployRefusesANilSourceFromTheFactory: a factory that returns (nil, nil) for a source is refused at Deploy; else
// Start runs Open on a nil interface on an engine goroutine, which no caller can recover, and the process dies.
func TestDeployRefusesANilSourceFromTheFactory(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	f := &stubFactory{sink: &inmemory.Sink{}}
	h, err, p := deployRecoveringPanic(ctx, r, "nilsrc", annotatedSrc, cep.WithConnectors(f))
	if p != nil {
		t.Fatalf("Deploy panicked: %v", p)
	}
	if err == nil {
		// Never Start it: the run goroutine would call Open on a nil cepio.Source and crash the test binary.
		_ = h.Undeploy(ctx)
		t.Fatalf("Deploy with a factory whose Source returns (nil, nil) succeeded; want an error naming stream S (Start would panic on an engine goroutine)")
	}
	if !strings.Contains(err.Error(), `"S"`) {
		t.Errorf("Deploy with a nil source: %v; want an error naming stream S", err)
	}
}

// TestAnnotationParamReachesTheFactoryOverridden: an annotation item written ${u} reaches the factory as the override's
// value (the checked model resolves the param; plan.connector projects it).
func TestAnnotationParamReachesTheFactoryOverridden(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	for _, c := range []struct{ override, want string }{{"", "http://x"}, {"'http://y'", "http://y"}} {
		f := &stubFactory{src: fcFuncSource(func(ctx context.Context, _ cepio.Emitter) error { <-ctx.Done(); return nil }), sink: &inmemory.Sink{}}
		opts := []cep.DeployOption{cep.WithConnectors(f)}
		if c.override != "" {
			opts = append(opts, cep.WithParam("u", c.override))
		}
		h := fcDeploy(t, ctx, r, "param", annotatedSrc, opts...)
		var got string
		for _, k := range f.keys {
			if v, ok := k["url"]; ok {
				got = v
			}
		}
		if got != c.want {
			t.Errorf("override %q: the sink factory got url %q (keys %v); want %q", c.override, got, f.keys, c.want)
		}
		if err := h.Undeploy(ctx); err != nil {
			t.Fatalf("Undeploy: %v", err)
		}
	}
}

// TestAnnotationsBindThroughTheConnectorFactory: the program's @source and @sink go through WithConnectors' factory (the keys as the rule
// language writes them); without it the default factory refuses @source(type = 'stdin') as not available in this
// release, pointing at WithSource; inmemory's annotation form is refused, and an unknown type is E-NAME-001.
func TestAnnotationsBindThroughTheConnectorFactory(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	src := "language cep/0.1;\n" +
		"@source(type = 'stdin')\n" +
		"stream S (k string, ts timestamp) time ts watermark bounded 1 min;\n" +
		"@sink(type = 'http', url = 'http://x', @map(type = 'json'))\n" +
		"stream O (k string, ts timestamp);\n" +
		"rule F intent 'Forward.' from S select k insert into O;\n"
	_, err := r.Deploy(ctx, "ann", src)
	if want := `@source(type = "stdin") is not available in this release; bind a Go source with WithSource`; !errors.Is(err, cep.ErrConnectorNotBuilt) || !strings.Contains(err.Error(), want) {
		t.Errorf("default factory: %v; want ErrConnectorNotBuilt with %q", err, want)
	}
	h, err := r.Deploy(ctx, "ann", src, cep.WithConnectors(inmemoryFactory{}))
	if err != nil {
		t.Fatalf("WithConnectors: %v", err)
	}
	if err := h.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if _, err := h.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	later := strings.ReplaceAll(src, "'stdin'", "'inmemory'")
	if _, err := r.Deploy(ctx, "mem", later); !errors.Is(err, cep.ErrConnectorNotBuilt) || !strings.Contains(err.Error(), "WithSource") {
		t.Errorf("an inmemory annotation: %v; want ErrConnectorNotBuilt pointing at WithSource", err)
	}
	unknown := strings.ReplaceAll(src, "'stdin'", "'kafka'")
	var de *cep.DeployError
	if _, err := r.Deploy(ctx, "unk", unknown); !errors.As(err, &de) || de.Diagnostics[0].Code != "E-NAME-001" {
		t.Errorf("an unknown connector type: %v; want E-NAME-001 from the validator's closed table (ADR-0008 §1)", err)
	}
}
