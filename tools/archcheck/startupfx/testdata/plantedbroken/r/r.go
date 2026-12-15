package r

var counter int

var z = func() int {
	counter = 1
	return len("a")
}()

var fine = min(1, 2)
