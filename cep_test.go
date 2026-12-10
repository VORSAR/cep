package cep_test

// The facade's package-level functions: ReadBuildInfo.

import (
	"testing"

	"github.com/vorsar/cep"
)

// TestReadBuildInfoNamesTheModuleAndGoVersion: ReadBuildInfo names the module and the Go version.
func TestReadBuildInfoNamesTheModuleAndGoVersion(t *testing.T) {
	t.Parallel()
	if bi := cep.ReadBuildInfo(); bi.GoVersion == "" || bi.Module == "" {
		t.Errorf("BuildInfo %+v; want the module and the Go version", bi)
	}
}
