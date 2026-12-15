package p

var count int

func (T) M() int {
	count++
	return 2
}
