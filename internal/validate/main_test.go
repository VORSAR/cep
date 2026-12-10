package validate_test

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain fails the package's tests when a goroutine outlives them: the package starts no goroutine, so one still
// running when its tests end was started by a change that broke that rule.
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
