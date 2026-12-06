package cep_test

// A deploy's findings as an error: DeployError's text.

import (
	"strings"
	"testing"

	"github.com/vorsar/cep"
)

// TestDeployErrorPrintsOneLinePerFinding: DeployError's text names the app and the finding count, then one line per
// finding with its code, line, column and message.
func TestDeployErrorPrintsOneLinePerFinding(t *testing.T) {
	t.Parallel()
	e := &cep.DeployError{Name: "x", Diagnostics: []cep.Diagnostic{{Code: "E-TIME-001", Line: 2, Col: 3, Message: "m"}}}
	if s := e.Error(); !strings.Contains(s, "deploy x: 1 finding(s)") || !strings.Contains(s, "E-TIME-001 2:3 m") {
		t.Errorf("Error() %q", s)
	}
}
