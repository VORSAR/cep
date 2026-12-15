package q

import "example.com/m/p"

// Rebind replaces package p's function.
func Rebind() { p.Other = nil }
