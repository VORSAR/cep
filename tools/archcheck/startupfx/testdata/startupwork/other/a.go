package other

var count int

// New builds a table.
func New() map[string]int { return map[string]int{"a": 1} }

// Count counts a call.
func Count() int {
	count++
	return count
}
