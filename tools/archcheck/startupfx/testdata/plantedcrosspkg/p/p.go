package p

import "example.com/m/q"

var x = q.Set()

var y = func() int {
	q.Exported = 1
	return 0
}()

var z = func() int {
	q.Table["a"] = 1
	return 0
}()
