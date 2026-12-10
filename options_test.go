package cep_test

// The deploy options: each refuses a nil value, and an option that may be given once is ErrRepeatedOption when given
// twice (WithSink may repeat).

import (
	"errors"
	"strings"
	"testing"

	"github.com/vorsar/cep"
	"github.com/vorsar/cep/io/inmemory"
)

// TestDeployOptionsRefuseNilAndARepeatedWithConnectors: each option refuses a nil value as a plain error, and
// WithConnectors given twice is ErrRepeatedOption.
func TestDeployOptionsRefuseNilAndARepeatedWithConnectors(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	for name, opt := range map[string]cep.DeployOption{
		"source": cep.WithSource("S", nil), "sink": cep.WithSink("O", nil), "recording": cep.WithRecording(nil), "connectors": cep.WithConnectors(nil),
	} {
		if _, err := r.Deploy(ctx, "nil", fcTypesSrc, opt); err == nil || !strings.Contains(err.Error(), "nil") {
			t.Errorf("With%s(nil): %v; want an error naming nil", name, err)
		}
	}
	if _, err := r.Deploy(ctx, "twice", fcTypesSrc, cep.WithConnectors(inmemoryFactory{}), cep.WithConnectors(inmemoryFactory{})); !errors.Is(err, cep.ErrRepeatedOption) {
		t.Errorf("WithConnectors twice: %v; want ErrRepeatedOption", err)
	}
}

// TestRepeatedOptionIsAnError: WithSource twice on one stream, WithParam twice on one name,
// WithRecording twice → ErrRepeatedOption, a plain error naming the option.
func TestRepeatedOptionIsAnError(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	src09 := fcExample(t, "09-params-and-quoting.cep")
	_, bind := fcSink("RiskAlerts")
	var de *cep.DeployError
	for name, opts := range map[string][]cep.DeployOption{
		"WithSource":    {cep.WithSource("agent-events", inmemory.NewSource(0)), cep.WithSource("agent-events", inmemory.NewSource(0))},
		"WithParam":     {cep.WithParam("threshold", "0.5"), cep.WithParam("threshold", "0.6")},
		"WithRecording": {cep.WithRecording(&strings.Builder{}), cep.WithRecording(&strings.Builder{})},
	} {
		_, err := r.Deploy(ctx, "09", src09, append(opts, bind)...)
		if !errors.Is(err, cep.ErrRepeatedOption) || !strings.Contains(err.Error(), name) || errors.As(err, &de) {
			t.Errorf("%s twice: %v; want ErrRepeatedOption naming %s, not a DeployError", name, err, name)
		}
	}
	if _, err := r.Deploy(ctx, "09", src09, bind, cep.WithSink("RiskAlerts", &inmemory.Sink{})); err != nil {
		t.Errorf("WithSink twice: %v; want allowed", err)
	}
}
