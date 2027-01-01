package runtime

import "sync"

// inflightGate is the lifecycle's in-flight gate: Add and Activate enter it; the first Close closes it and waits,
// bounded by its ctx, for the calls inside to leave, so it lists the apps only once no Add or Activate is half done.
// Named so beside Runtime.gate, the per-app caller-side check.
type inflightGate struct {
	mu      sync.Mutex
	closing bool
	n       int
	idle    chan struct{} // made by close, and closed once n is 0
}

// enter admits a call unless Close has begun.
func (g *inflightGate) enter() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closing {
		return false
	}
	g.n++
	return true
}

// leave ends an admitted call.
func (g *inflightGate) leave() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.n--
	if g.closing && g.n == 0 { // once: nobody enters a closing gate, so n only falls from here
		close(g.idle)
	}
}

// close refuses every later call and says whether it is the gate's first close: one step under mu, so there is one
// first, and once anybody has been told who it is nobody enters. idle is closed once the calls inside have left.
func (g *inflightGate) close() (idle <-chan struct{}, first bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closing {
		return g.idle, false
	}
	g.closing = true
	g.idle = make(chan struct{})
	if g.n == 0 {
		close(g.idle)
	}
	return g.idle, true
}

// closed reports whether Close has begun (the facade's Deploy refuses at once from here).
func (g *inflightGate) closed() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.closing
}
