package p

var count int

func helper() int {
	count++
	return 1
}

var hook = func() int {
	count++
	return 1
}

type platformError struct{}

func (platformError) Error() string {
	count++
	return ""
}

var errPlatform error = platformError{}

func (T) M() int {
	count++
	return 2
}
