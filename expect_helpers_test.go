package cep_test

// The helpers the expect-stage and lifecycle tests share: a connector factory that counts and refuses every call, and
// example 07 with connector annotations. Prefix: ef.

import (
	"errors"
	"sync/atomic"
	"testing"

	cepio "github.com/vorsar/cep/io"
)

// efCounting counts every call and refuses each one: a deploy that reaches bind fails here, after counting.
type efCounting struct{ sources, sinks atomic.Int64 }

func (f *efCounting) Source(typ string, _ map[string]string) (cepio.Source, error) {
	f.sources.Add(1)
	return nil, errors.New("ef: the test factory builds nothing")
}

func (f *efCounting) Sink(typ string, _ map[string]string) (cepio.Sink, error) {
	f.sinks.Add(1)
	return nil, errors.New("ef: the test factory builds nothing")
}

// efAnnotated is example 07 with an @source on ConsentGrants and an @sink on ConsentAlerts.
func efAnnotated(t testing.TB) string {
	t.Helper()
	src := exPlant(t, fcExample(t, ex07), "stream ConsentGrants (", "@source(type = 'http')\nstream ConsentGrants (")
	return exPlant(t, src, "stream ConsentAlerts (", "@sink(type = 'http')\nstream ConsentAlerts (")
}
