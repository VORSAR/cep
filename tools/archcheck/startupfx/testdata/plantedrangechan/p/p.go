package p

var ch = make(chan int, 1)

var first = func() int {
	for v := range ch {
		return v
	}
	return 0
}()
