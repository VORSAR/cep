package q

var counter int

// Set counts a call.
func Set() int {
	counter++
	return counter
}
