package cep_test

// The connector binding: the @source and @sink annotations reach the ConnectorFactory with their keys, and what the
// factory answers is checked at Deploy.

import (
	"context"
	"sync"

	"github.com/vorsar/cep"
	cepio "github.com/vorsar/cep/io"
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
