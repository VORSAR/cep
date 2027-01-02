package cep

import (
	"context"

	"github.com/vorsar/cep/internal/runtime"
)

// Runtime is a running engine. New starts it; Deploy adds apps; Close stops every app in reverse deploy order.
type Runtime struct{ rt *runtime.Runtime }

// New starts a runtime with no apps.
func New(cfg Config) (*Runtime, error) {
	rt, err := runtime.New(cfg.engine())
	if err != nil {
		return nil, mapErr(err)
	}
	return &Runtime{rt: rt}, nil
}

// Close stops every app in reverse deploy order, then the engine. Past ctx's deadline it returns ctx's error, joined
// with the error of each removal that had failed (errors.Is finds each of them), with any goroutine that did not
// return still running. Only the first Close does this. A later one waits, until its own ctx's deadline, for the first
// to stop the engine and for every goroutine to return: nil once they have, ctx's error otherwise, also while the
// first is still at work.
func (r *Runtime) Close(ctx context.Context) error { return mapErr(r.rt.Close(ctx)) }
