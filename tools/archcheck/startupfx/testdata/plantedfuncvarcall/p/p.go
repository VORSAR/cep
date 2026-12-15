package p

var state int

var hook = func() int { return 0 }

var data = hook()

func setHook() {
	hook = func() int {
		state = 1
		return 1
	}
}

var addressed = func() int { return 0 }

var pointer = &addressed

var viaAddressed = addressed()

// Other is rebound by package q.
var Other = func() int { return 0 }

var viaOther = Other()

var ranged = func() int { return 0 }

var viaRanged = ranged()

func rangeOver(hooks []func() int) {
	for _, ranged = range hooks {
	}
}

var tested = func() int { return 0 }

var viaTested = tested()

var excluded = func() int { return 0 }

var viaExcluded = excluded()

var unset func() int

var viaUnset = unset()

var made = maker()

func maker() func() int { return func() int { return 1 } }

var viaMade = made()

var effect = func() int {
	state = 2
	return 0
}

var viaEffect = effect()

type handler func() int

func (h *handler) set(f handler) { *h = f }

var method handler = func() int { return 0 }

var viaMethod = method()

func rebindMethod() { method.set(nil) }

var valued handler = func() int { return 0 }

var viaValued = valued()

func setter() func(handler) { return valued.set }
