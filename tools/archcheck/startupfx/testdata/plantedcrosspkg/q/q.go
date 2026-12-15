package q

var counter int

// Set counts a call.
func Set() int {
	counter++
	return counter
}

// Exported and Table are written by package p.
var (
	Exported int
	Table    = map[string]int{}
)
