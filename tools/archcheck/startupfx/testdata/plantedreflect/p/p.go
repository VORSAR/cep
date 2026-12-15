package p

import "reflect"

var count int

func bump() int {
	count++
	return count
}

var argument = reflect.TypeOf(bump())

var beside = []any{reflect.TypeOf(0), bump()}

// fake is a reflect.Type of the module's own: embedding the interface gives it the unexported methods too.
type fake struct{ reflect.Type }

func (fake) Elem() reflect.Type {
	count++
	return nil
}

var held reflect.Type = fake{reflect.TypeOf(0)}

var throughInterface = held.Elem()

var throughConversion = reflect.Type(fake{reflect.TypeOf(0)}).Elem()

var throughMethod = fake{reflect.TypeOf(0)}.Elem()

var throughElem = fake{reflect.TypeOf(0)}.Elem().Elem()

var otherMethod = reflect.TypeOf(0).Kind()

var expression = reflect.Type.Elem(held)
