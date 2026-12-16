//go:debug panicnil=1
package p

import "testing"

func TestNilPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatal(r)
		}
	}()
	panic(nil)
}
