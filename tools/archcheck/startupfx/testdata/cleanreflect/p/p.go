package p

import "reflect"

var errorType = reflect.TypeOf((*error)(nil)).Elem()

var deep = (reflect.TypeOf([][]int{}).Elem()).Elem()

var pointType = reflect.TypeOf(struct{ x int }{})
