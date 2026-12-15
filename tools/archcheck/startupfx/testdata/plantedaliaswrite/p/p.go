package p

var s = 1

var alias = &s

var w = func() int {
	*alias = 2
	return 0
}()
