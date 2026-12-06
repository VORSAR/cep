package cep_test

// The deploy options: each refuses a nil value.

import (
	"errors"
	"strings"
	"testing"

	"github.com/vorsar/cep"
)

// TestDeployOptionsRefuseNil: each option refuses a nil value as a plain error.
func TestDeployOptionsRefuseNil(t *testing.T) {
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
