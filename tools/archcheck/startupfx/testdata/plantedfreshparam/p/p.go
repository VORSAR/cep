package p

func fill(m map[string]int) {
	m["a"] = 1
}

var data = func() map[string]int {
	m := map[string]int{}
	fill(m)
	return m
}()
