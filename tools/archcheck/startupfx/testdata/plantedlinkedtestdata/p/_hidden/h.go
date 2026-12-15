package hidden

var n int

var m = func() int { n = 1; return n }()
