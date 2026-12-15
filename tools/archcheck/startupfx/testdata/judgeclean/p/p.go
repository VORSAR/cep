package p

import (
	"flag"
	"time"
)

type box struct {
	n int
	a [2]int
}

type pair[K comparable, V any] struct {
	k K
	v V
}

var shared = []int{1, 2, 3}

var ptr = &box{}

var any1 any = 1

var c1 = statements(3)

var c2 = fresh()

var c3 = ev(4)

var c4 = identity[int](3)

var c5 = identity[int]

var c6 = pair[int, string]{k: 1, v: "a"}

var c7 = shared[1:2]

var c8 = *ptr

var c9 = any1.(int) + len(shared)*2

var c10 = float64(1) / 3

var c11 = named()

var c12 = flag.Duration("d", time.Second, "a duration")

var c13 = (func() int { return 1 })()

var c14, c15 = 1, 2

var c16 = ptr.a[0] + shared[0]

var c17 = -c16

var c18 = map[string]int{"a": c14}

var c19 = time.UnixMilli(0).UTC().UnixMilli()

var c20 = fieldValue{}.get

func statements(n int) int {
	total := 0
	var step = 1
	if n > 2 {
		total += step
	} else if n < 0 {
		total--
	}
	for i := 0; i < n; i++ {
		total += i
	}
outer:
	for i := range 3 {
		switch {
		case i == 1:
			continue outer
		case i > 1:
			break outer
		}
	}
	switch n {
	case 1, 2:
		total++
	default:
		total += 2
	}
	for _, r := range "ab" {
		total += int(r)
	}
	var local box
	local.n = total
	local.a[1] = total
	return local.n + local.a[1]
}

func fresh() []int {
	p := &box{}
	p.n = 1
	m := map[string]int{}
	m["a"] = p.n
	delete(m, "a")
	clear(m)
	s := make([]int, 2)
	s[0] = 1
	grown := append(s, 2)
	copy(s, []int{3})
	q := new(box)
	*q = box{n: 2}
	var z []int
	once := append(z, 1)
	_ = grown
	return append(s, once...)
}

func ev(n int) bool {
	if n == 0 {
		return true
	}
	return od(n - 1)
}

func od(n int) bool {
	if n == 0 {
		return false
	}
	return ev(n - 1)
}

func identity[T any](x T) T { return x }

func named() (out []int) {
	out = make([]int, 1)
	out[0] = 1
	return
}

type fieldValue struct{}

func (fieldValue) get() int { return 1 }

// twice is never rebound and its address never taken, so a call of it runs this literal.
var twice = func(n int) int { return n * 2 }

var c21 = twice(2)

var c22 = sum([]int{1, 2})

func sum[S ~[]E, E ~int](s S) E {
	var total E
	for _, e := range s {
		total += e
	}
	return total
}

var c23 = func() int {
	o := outer{inner: inner{n: 1}}
	o.n = 2
	return o.n
}()

type inner struct{ n int }

type outer struct{ inner }

type impl struct{}

func (impl) as[T any](x T) T { return x }

var c24 = impl{}.as[int](1)
