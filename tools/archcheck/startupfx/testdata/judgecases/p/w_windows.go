package p

import "os"

var e36 = os.Getpid()

var wch chan int

var e37 = <-wch

var ok37 = func() int { return os.Getpid() }
