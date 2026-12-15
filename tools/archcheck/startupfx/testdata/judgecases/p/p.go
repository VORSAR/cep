package p

import (
	"flag"
	"fmt"
	"regexp"
)

type box struct {
	n int
	a [2]int
}

type name string

func (n name) String() string { return string(n) }

type impl struct{}

func (impl) M() int { return 1 }

var shared = []int{1, 2, 3}

var table = map[string]int{"a": 1}

var ptr = &box{}

var arr [2]int

var counter int

var pattern = "a"

var stringer fmt.Stringer = name("x")

var holder = struct{ f func() int }{f: func() int { return 1 }}

var fs = flag.NewFlagSet("x", flag.ContinueOnError)

func ranger(yield func(int) bool) {}

func two() (int, int) {
	counter = 1
	return 1, 2
}

func nobody() int

func even(n int) bool {
	if n == 0 {
		return true
	}
	return odd(n - 1)
}

func odd(n int) bool {
	if n == 0 {
		counter = 1
		return false
	}
	return even(n - 1)
}

func ff() int {
	_ = gg()
	counter = 3
	return 0
}

func gg() int {
	if counter > 0 {
		return ff()
	}
	return 0
}

func callM[T interface{ M() int }](x T) int { return x.M() }

func maker() func() int { return func() int { return 1 } }

var e1 = func() int { go func() {}(); return 0 }()

var e2 = func() int { defer func() {}(); return 0 }()

var e3 = func() int { select {} }()

var e4 = func() int { c := make(chan int, 1); c <- 1; return 0 }()

var e5 = func() int { c := make(chan int, 1); return <-c }()

var e6 = func() int { close(make(chan int)); return 0 }()

var e7 = func() int { println(1); return 0 }()

var e8 = append(shared, 4)

var e9 = copy(shared, []int{9})

var e10 = func() int { clear(table); return 0 }()

var e11 = func() int { delete(table, "a"); return 0 }()

var e12 = func() int {
	for i := range ranger {
		_ = i
	}
	return 0
}()

var e13 = uintptr(1)

var e14 = func() int { ptr.n = 2; return 0 }()

var e15 = func() int { arr[0] = 1; return 0 }()

var e16 = func() int { var b box; b.a[0] = 1; bp := &b; bp.n = 2; return b.n }()

var e17 = func() int { counter++; return counter }()

var e18 = stringer.String()

var e19 = fmt.Sprintf("%v", name("x"))

var e20 = regexp.MustCompile(pattern)

var e21 = *flag.Int("n", 1, "n")

var e22, e23 = two()

var e24 = fs.Bool("b", false, "b")

var e25 = nobody()

var e26 = even(4)

var e28 = ff()

var e29 = gg()

var e30 = callM(impl{})

var e32 = holder.f()

var e33 = maker()()

var e34 = func() int {
	for k := range table {
		counter = len(k)
	}
	return 0
}()

var e35 = func() int {
	for counter = range shared {
	}
	return 0
}()

type outer struct{ *box }

func drain[C ~chan int](c C) int {
	for range c {
	}
	return 0
}

func captured() int {
	m := table
	func() {
		if len(m) > 5 {
			m = map[string]int{}
		}
		m["a"] = 2
	}()
	return 0
}

func bump() int {
	counter++
	return 0
}

var e40 = drain(make(chan int))

var e41 = captured()

var e42 = func() int {
	o := outer{ptr}
	o.n = 2
	return 0
}()

var e43 = func() int {
	o := &outer{ptr}
	o.n = 2
	return 0
}()

var e44 = func() int {
	var xs [2]int
	for xs[bump()] = range 2 {
	}
	return 0
}()

func (impl) as[T any](x T) T { return x }

func made() impl {
	counter = 5
	return impl{}
}

var e45 = made().as[int](1)

var e46 = flag.Lookup("n") == nil

var e47 = lookup()

func lookup() int { return flag.CommandLine.NFlag() }

var e48 = flag.CommandLine

var e49 = fs.Lookup("n") == nil

var e50 = parenthesised()

func parenthesised() int {
	m := map[string]int{}
	(m) = table
	m["a"] = 3
	return 0
}

var e51 = func() int {
	m := map[string]int{}
	for _, (m) = range []map[string]int{table} {
	}
	m["a"] = 4
	return 0
}()

func (impl) counted[T any](x T) T {
	counter++
	return x
}

var e52 = impl{}.counted[int](1)
