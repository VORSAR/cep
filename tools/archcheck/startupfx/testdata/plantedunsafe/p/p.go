package p

import "unsafe"

var shared = []int{1, 2, 3}

var data = func() int {
	s := shared
	u := uintptr(unsafe.Pointer(&s[0]))
	return int(u)
}()
