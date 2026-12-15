//go:build !windows

package p

import "errors"

func helper() int { return 1 }

var hook = func() int { return 1 }

var errPlatform = errors.New("platform")
