package p

// Base has the method T promotes.
type Base struct{}

// M is one.
func (Base) M() int { return 1 }

// T promotes Base's M, until a test file declares its own.
type T struct{ Base }

var v = T{}.M()
