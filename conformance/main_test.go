package conformance_test

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain fails the package's tests when a goroutine outlives them: every runtime a scenario starts is closed, and
// Close stops every goroutine the engine started.
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
