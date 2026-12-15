package p

import "fmt"

// Base has the method T promotes.
type Base struct{}

// M is one.
func (Base) M() int { return 1 }

// T promotes Base's M, but on Windows declares its own.
type T struct{ Base }

var promoted = T{}.M()

var direct = Base{}.M()

var helped = helper()

var hooked = hook()

var wrapped = fmt.Errorf("wrapped: %w", errPlatform)

var fine = same()

func same() int { return 1 }
