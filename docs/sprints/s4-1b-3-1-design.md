# S4.1b-3-1 design note: one turn for start, stop and removal, and a count of the calls inside

*The design note of job N of [the plan](s4-1b-3-1-plan-check.md), 2027-01-02, for the design review (G1). Line numbers
are of `main` at `1220fc764`. "The trial" is the throw-away branch `s4-1b-3/prep-n` (last commit `6c879fa0b`), "the
spike" the branch `s4-1b-3/prep-spike` (`380fe3c94`), "the red tests" the branch `s4-1b-3/prep-r`; none of them is ever
merged. A bare § is a section of this file; "plan §" is one of the plan's. Where this note and the plan disagree about
how a thing is built, this note is built; §16 lists each place. Names in `internal/runtime` are used; the facade's
differ: `Activate` is `Start`, `Drain` is `Stop`, `ErrDrained` is `cep.ErrStopped`, `ErrRemoved` is
`cep.ErrUndeployed`, `ErrInactive` is `cep.ErrNotStarted`.*

## 0. Status: what was run, and what was only read

| Claim | How it is known |
|---|---|
| the mechanism of §2 to §4 holds the plan's properties | the trial's code and tests, green under the race detector at 1 and 4 CPUs, 30 times; its model test ran more than 500 000 rounds |
| L0 turns its red tests green on `main` alone | run for this note, on `main` with L0's draft laid over it: both tests of §9.1 green, 3 times at 1 and 4 CPUs under the race detector; the root package, `conformance/scenario` and `internal/runtime` green, but for one row of one existing test that L0 changes (§9.1) |
| the clock fault (§9.1) is on `main` | run for this note: red at its assertion, green with L0's draft |
| F8 (§9.4) is on `main` and L0 does not end it | run for this note: red with L0's draft |
| a `Close` made from a `Close`'s own context waits for itself | run for this note, on `main` and with L0's draft: both wait to their deadline (§15) |
| **the trial does not hold the owner's second answer (§1.3) in every order of deployment** | run for this note: a start that is pending when `Close` comes stays pending if an app that was deployed later holds the router. Red on `6c879fa0b`; green with the sweep of §4.5, and with it the trial's tests of `Close`, of the start and the model test, 3 times at 1 and 4 CPUs under the race detector |
| L2's word as §4.6 lays it out (two states, `idle` closed once, the item by pointer), on today's `phase`, `holds` and run turn | run for this note, laid over `main` with the trial's L1, L2 and L3a (`3c3deab7e`): the root package, `internal/runtime` and `conformance/scenario` green, but for R's test that only L34 turns green. Of the fourteen forced tests that the trial wrote on L34's form twelve are green on this one too, 5 times at 1 and 4 CPUs under the race detector; §9.3 says what becomes of the other two |
| a test seam with a step's name in place of two seams (§8.2) | **read, not run** |
| the numbers of §8.1 and §12 | the spike's runs and a comparison of 2027-01-02 on an Apple M4 Pro; not repeated here |
| every planted defect | the trial planted 36 faults in its own code by a script, this note eleven more, and L0's five on its draft. None is in `gate/nets.json` yet: each job proves its own red |

## 1. What is settled, and why

### 1.1 The mechanism is the trial's, not the plan's starting point

Each app has one **turn**. A start, a stop and a removal change the app's state only while they have it. A start that
the router has not taken can be withdrawn through one word of its own, the **attempt**. Each app has one **word** that
says whether input is admitted and how many input calls are inside; a stop closes it and waits until the calls inside
are out before it queues the barrier.

The coordinator settled this after the trial: it holds every property of plan §4 (P1 to P9), it was run against a model,
and it is smaller. What the plan had and this note drops:

| Dropped | Why it is not needed |
|---|---|
| a subscription to the next change of state | the turn, when it is given back, wakes every waiter, and each looks again. The attempt is stored in the same step that takes the turn, so a waiter never sees a taken turn without its start |
| the stored state `starting` | it is "a start has the turn" (`turn.start`), beside the phase `deployed`. A second copy of it could only disagree |
| T1 and T2 | with no stored `starting` there is nothing to write when a start begins, and nothing to undo when its own bound ends it |
| `publishHold` and `withdrawHold` | they held the gap between taking the turn and storing the attempt, and between loading an attempt and withdrawing it. Both gaps are gone: each pair is one step under `turn.mu` |
| T6 (`stopping` to `stopped` once the barrier is through) | nobody reads it in this part. The router keeps the barrier's answer for a repeated stop (`drainRes`), and a removal asks the router. L8 (part 2) may take "the frozen report is there" as its state |
| T7's way through the router | the router asks for a drain only of an app that it activated (`router_lifecycle.go:77`), and a later start is refused by the phase. So a stop of an app that never went live is a swap under the turn and returns at once, also behind a held router |
| one turn over `Undeploy`'s stop and removal | each of its steps meets a state that the table answers. Today's three calls stay, each with a turn of its own |
| the token in `idle` | the count falls once to 0 after a stop and never rises, so `idle` can be closed, once; a closed channel cannot be stale |

### 1.2 The pull requests, in this order

| # | What | Points | The plan had |
|---|---|---|---|
| **L0** | the caller's context as a step under the turn sees it (`bound`); `Add` reads the clock before its gate. Ends F2, a fault of `main` today | 0.5 | in L34 |
| **L1** | a refused input is counted, and never queued or recorded | 2 | 2 |
| **L2** | the count of the calls past the gate, the wake, the settle step, the abort bit | 3.5 | 3.5 |
| **L3a** | the abort ends the wait for the runs; a run that is back is reported | 0.5 | 0.5 |
| **L34** | the turn, the attempt, the table; a start outside the in-flight gate; `Undeploy` in the runtime | 6 | 7 |
| | **Sum** | **12.5** | 13 |

The sprint holds 13. L0 comes first because it stands on `main` alone, ends a fault that is there today, and L34 is
written on it. The turn and the attempt are never cut apart: a `Stop` that waits for a turn which a start keeps behind a
held router would be worse than today (the plan's I7).

### 1.3 Two answers of the owner (2027-01-02)

They go into [the decisions](decisions.md) with the next docs commit.

1. **`ErrClosed` promises nothing about the input, and the documentation says so plainly.** Every other refusal still
   means "not taken". *Example:* a program sends a row; at the same instant another part of it calls `Close` with five
   seconds, they run out, and `Close` shuts the engine down. The send returns `ErrClosed`. The row may have been
   refused, lie unread, or have been processed. **Rejected:** a proof for each send (a word per input that the router
   and the sender both swap), which costs every send an allocation and a step for the instant in which a `Close` gives
   up. The contract is §7.
2. **A `Close` with time left ends a start that the router has not taken, in this part, in L34.** The start returns
   `ErrClosed` at once. **Rejected:** let the start finish and then stop the app that it has just started. So D4's
   sentence "in this part a `Close` with time left lets a queued start finish" (plan §3) no longer holds, and the row
   "`Close` withdraws a queued activation" (the plan's Q19, listed for L6 in plan §10) is built here (§4.5); L6 loses
   it.

F4 is no question for the owner: it lasts from L34 to L5 only (§8.3).

## 2. The data

### 2.1 On `appState` (`internal/runtime/app.go:12-49`)

| Field | Job | |
|---|---|---|
| `after []int64` (`:24`) | L1 | becomes `[]atomic.Int64`: written by the callers |
| `inside admission` | L2 | new; L34's last step makes it `phase admission` (§8.1) |
| `turn lifecycleTurn` | L34 | new |
| `phase atomic.Int32` (`:30`) | L34 | goes: the phase lives in the admission word |
| `draining`, `started`, `opened`, `holds`, `runTurn` (`:19`, `:31`, `:34`, `:47`, `:48`) | L34 | go |
| `quiet`, `activated`, `removing`, `drained`, `drainRes` | — | stay: the router's own |
| `runMu`, `runs`, `waited`, `srcCtx`, `cancelSrc` (`:35-40`) | — | stay through this part: they guard the gap between `Activate` and `Run` until L4b |

### 2.2 The types

```go
// bound.go (L0)
// bound is a caller's context as a lifecycle step sees it while it holds the turn: the channel that its Done gave
// before the turn was taken. It calls nothing of the caller's. It is a context.Context itself, so enqueue, request,
// await and requestCommitted take it unchanged.
type bound struct {
	caller context.Context
	done   <-chan struct{}
}

// inside.go (L2)
// admission is an app's gate in one word.
type admission struct {
	idle  chan struct{} // closed once: a stop has begun and no call is inside
	ended chan struct{} // closed once, when a stop settles: it wakes the calls that wait for room in the intake
	_     [cacheLine]byte
	word  atomic.Uint64 // bit 63: the runtime has stopped; bits 60 to 62: the state; bits 0 to 59: the calls inside
	_     [cacheLine]byte
}

const cacheLine = 128 // a line of an arm64 Mac, and the two lines that an amd64 processor fetches together

// turn.go (L34)
type lifecycleTurn struct {
	mu    sync.Mutex    // never held over a wait
	taken bool
	start *attempt      // the start that has the turn; nil: another call has it, or nobody
	freed chan struct{} // made by a call that has to wait; closed and dropped when the turn is given back
}

type attempt struct {
	state  atomic.Int32  // attemptPending, attemptCommitted, attemptWithdrawn
	cancel chan struct{} // closed by the one that withdrew it
}

// StartError is a start's failure before the app was live.
type StartError struct {
	Step string // "commit" or "cancelled"
	Err  error  // the cause; Unwrap returns it
}
```

`StartError` stays inside `internal/runtime` until S4.1b-4 (plan §9, answer 8).
`item` (`messages.go`) gets `attempt *attempt` (an `iActivate` only), in L34. `Runtime` (`runtime.go:195-210`) gets the
test seams of §8.2. `cacheLine` has the value that `io/inmemory/source.go:39-48` uses; the two packages do not share it,
since `internal/runtime` may not import `io/inmemory`.

The word is padded and is changed by compare-and-swap, as the spike recommends: the router reads the app's other fields
for every item, and every sender writes this word. The padded swap costs 1 ns of 105 (the spike).

### 2.3 The phases, after L34

| Value | Name | Means | Facade |
|---|---|---|---|
| 0 | `phaseInactive` | deployed, and never live; also while a start has the turn | `ErrNotStarted` |
| 1 | `phaseActive` | live | takes input |
| 2 | `phaseStopping` (today `phaseDraining`) | a stop of a live app has begun; also after it has ended | `ErrStopped`, counted |
| 3 | `phaseStopped` (new) | it never went live and never will | `ErrStopped`, counted |
| 4 | `phaseRemoved` (today 3) | removed | `ErrUndeployed` |

## 3. The transition table

A transition that is not in this table does not exist. §4 says how each is made.

| # | From → to | By whom | How | Who is told what |
|---|---|---|---|---|
| S | deployed, the turn free → deployed with a start | `Activate`, in `tryStart` | `turn.taken` and `turn.start` in one step under `turn.mu` | a second `Start`: `ErrStarting`, at once |
| A1 | attempt: pending → committed | the router, when it takes the item | swap | — |
| A2 | attempt: pending → withdrawn | the start at its bound or at the abort; a stop, a removal or `Close` that finds the turn taken by it | swap; all but the start itself under `turn.mu`; the winner closes `cancel` | §3.1 |
| — | the start's own bound won A2 | the start | **no write:** the app is deployed as before, and the turn is given back | the context's error |
| T3 | deployed → live | the start's last act, in `startAppGoroutines`, under `inflight.mu` and the turn, once the flushers and the recorder run | store | `Activate`: nil |
| T4 | deployed → stopped | the start, at every other end of it | store, under the turn | §3.1 |
| T5 | live → stopping | the stop, right after its quiet item is queued: this is the stop's commit | store, under the turn; the same step ends the admissions, and closes `idle` if no call is inside | inputs: `ErrDrained`, counted |
| T7 | deployed → stopped | a stop, or `Close`'s work, of an app that never went live | a swap under the turn; nothing goes to the router | an empty result and nil, at once; with an ended context its error, and nothing changes |
| T8 | deployed, stopped, stopping → removed | the router (`completeRemove`, `router_lifecycle.go:179`), before its answer, while the remover has the turn | store | the remover: nil; every later call: `ErrRemoved`, without waiting |

There is no T1, T2 or T6 (§1.1). T7 is a swap and not a store because a removal that the abort has ended for its caller
can still be in the router's hands: a store could then write `stopped` over `removed`. By then every call is answered
`ErrClosed`, so no test can show the difference; the swap costs nothing and has no plant.

### 3.1 Which answer a start gets when several ends are ready at once (I26)

The attempt's word decides, not the signal that a `select` happened to pick.

| The word | Also ready | `Activate` returns | The app |
|---|---|---|---|
| withdrawn by a stop or a removal | the abort, the bound, or both | `&StartError{"cancelled", ErrDrained}`; `ErrClosed` once `Close` has begun | stopped |
| withdrawn by `Close` | the same | `ErrClosed` | stopped |
| pending | the abort, with or without the bound | `ErrClosed` | stopped |
| pending | the bound alone | the context's error | deployed |
| committed | the bound | nil | live |
| committed | the abort, before or after the router's answer | `ErrClosed`; nothing is started | stopped |

## 4. The functions, step by step

### 4.1 The caller's context (L0, `bound.go`)

```go
var errBoundMet = errors.New("runtime: the caller's context has ended")

func boundOf(ctx context.Context) bound
func (b bound) Done() <-chan struct{}        // the kept channel
func (bound) Deadline() (time.Time, bool)    // none
func (bound) Value(any) any                  // nil
func (b bound) Err() error                   // errBoundMet once the kept channel is closed, else nil
func (b bound) answer(err error) error
func closedChan() <-chan struct{}            // a closed channel: a wait that is over
```

- **`boundOf`** calls `ctx.Done()` once, then `ctx.Err()` once. If `Err` is set, the kept channel is `closedChan()`, so
  an ended context is seen also when its `Done` is late. It is called **before** the turn and before the in-flight gate.
- **`answer`** is called **after** both are given back. An error that is not `errBoundMet` (`errors.Is`) is returned
  unchanged. Otherwise the answer is the context's own error, `cmp.Or(b.caller.Err(), context.Canceled)`. An error that
  carries `stuckRuns` keeps its text in front: `fmt.Errorf("%w: %w", stuck, own)`, which is today's text
  (`drain.go:210-211`).
- **`stuckRuns`** (`type stuckRuns struct { app AppID; n int }`, its `Error` today's text up to "before the deadline",
  its `Unwrap` `errBoundMet`) stays in `drain.go`.

### 4.2 The turn and a start (L34, `turn.go`, `lifecycle.go`)

```go
func (t *lifecycleTurn) wait() <-chan struct{}                                 // the caller has t.mu
func (t *lifecycleTurn) take(withdraws bool) (freed <-chan struct{}, won bool)
func (r *Runtime) takeTurn(b bound, a *appState, stops bool) (ended bool, err error)
func (a *appState) leaveTurn()
func (at *attempt) commit() bool                                               // the router's
func (at *attempt) withdraw() bool                                             // the winner closes cancel
func (r *Runtime) tryStart(b bound, a *appState) (*attempt, <-chan struct{}, error)
func (r *Runtime) beginStart(b bound, a *appState) (*attempt, error)
func (r *Runtime) commitStart(b bound, a *appState, at *attempt) error
func (r *Runtime) cancelled() error
func startFailed(step string, err error) error                                 // nil for nil
func (r *Runtime) endStart(a *appState, err error) error
```

- **`take`,** under `turn.mu`: if the turn is free, take it and return `nil, false`, whatever the caller's bound says.
  Otherwise, if `start` is set and `withdraws` is true, withdraw it; `won` says whether this call did. Return `freed`,
  made if there is none.
- **`takeTurn`** is a loop: `take(b.Err() == nil)`; with the turn, return. Else wait for `freed`, the bound
  (`errBoundMet`) or the runtime's stop (`ErrClosed`) in `awaitSignal`. **If this call won the withdrawal and `stops` is
  true, return `ended`:** the start is over, so the app is stopped, and the stop needs no turn (F1, §5, P3). Else look
  again. It is parked between two looks, so it cannot spin, and it withdraws every start that gets ahead of it.
- **`leaveTurn`,** under `turn.mu`: clear `taken` and `start`; close and drop `freed`. The state was written before.
- **`tryStart`,** under `turn.mu`, in this order: `inflight.closed()` → `ErrClosed`; the phase's refusal
  (`activationRefusal`: `ErrStarted`, `ErrDrained`, `ErrRemoved`); `start` is set → `ErrStarting`; the bound → its
  error; `taken` → return `wait()`; else set `taken` and `start`. Here `inflight.mu` is taken inside `turn.mu` (§5.2).
- **`beginStart`** loops over `tryStart` and `awaitSignal(b, freed)`.
- **`commitStart`** makes the item `{kind: iActivate, app, attempt, reply}` and runs **one loop with one `select`** of
  five cases: the intake (set to nil once the item is queued); the reply (`startFailed("commit", rep.err)`);
  `at.cancel` (`cancelled()`); the bound (`at.withdraw()` won → `ErrClosed` if the runtime has stopped, else
  `errBoundMet`; lost → the case is switched off, since the answer or the cancel is on its way); `r.stopped`
  (`at.withdraw()` lost and the word says withdrawn → `cancelled()`; else `ErrClosed`). So a withdrawal reaches a
  start that waits for room as well as one that waits for the answer.
- **`cancelled`** is `ErrClosed` once `inflight.closed()`, else `StartError{"cancelled", ErrDrained}`.
- **`endStart`:** for nil, `activateHold`, then `startAppGoroutines` (today's, `lifecycle.go:127-149`, with
  `launchHold` in place of `openHold`, without `opened`, and T3 as its last act). Any error but `errBoundMet`: T4.
  `errBoundMet`: nothing.
- **`Activate(ctx, app)`:** `Closed()` → `ErrClosed`; `appOf`; `boundOf(ctx)`; `beginStart`; `endStart(a,
  commitStart(…))`; `leaveTurn`; `b.answer`. It does not enter the in-flight gate (the owner's second answer): `Close`
  finds a start through the turn.
- **The router's `activate`** (`router_lifecycle.go:93-111`): first `if !it.attempt.commit() { return }`. A withdrawn
  start gets **no answer**: nobody waits for one, and none can be mistaken for a commit. Then today's refusals, which
  now guard a broken invariant; `applyLoads`; `a.activated`; `commitHold`; the answer. `a.started` goes here and in
  `build.go`.
- **The facade's `Start`** (`apphandle.go:46-62`): `mapErr(a.rt.Activate(…))`, then a new `func (a *AppHandle)
  openSources(ctx context.Context) error`, which is today's second half with `Run`. The cut exists so that a test can
  stop the app between the two (I22).

### 4.3 A stop (`drain.go`)

```go
type stopStep struct { rep reply; runs []error }
func (r *Runtime) Drain(ctx context.Context, app AppID) (DrainResult, error)
func (r *Runtime) stopTurn(b bound, a *appState) (stopStep, error)
func (r *Runtime) stopLive(b bound, a *appState) (stopStep, error)
func (r *Runtime) stopAgain(b bound, a *appState) (stopStep, error)
func (r *Runtime) runBarrier(b bound, a *appState, runs []error) (stopStep, error)
func (r *Runtime) finishStop(ctx context.Context, a *appState, st stopStep) (DrainResult, error)
func (r *Runtime) collectRuns(until <-chan struct{}, list []*runState) (runs []error, stuck int, err error)
```

- **`Drain`:** `appOf`; `boundOf`; `takeTurn(b, a, true)`: `ended` → an empty result and nil, an error → `b.answer`;
  `stopTurn`; `leaveTurn`; on an error the runs so far with `b.answer(err)`; else `finishStop(ctx, …)`.
- **`stopTurn`** by the phase. *Live:* `stopLive`. *Stopping:* `stopAgain`. *Removed:* `ErrRemoved`. *Otherwise* the app
  never went live: the bound's error; then T7, and `ErrRemoved` if the swap lost to a removal.
- **`stopLive`:** queue the quiet item with `enqueue(b, …)` (its error: nothing has changed); T5; `endRuns`;
  `collectRuns` until the bound; runs still out → `stuckRuns`; `runBarrier`.
- **`stopAgain`:** `endRuns`; `collectRuns(closedChan(), …)`, which waits for nothing; `runBarrier`.
- **`runBarrier`** is **the one way to the barrier:** `settle` (§4.6), then the drain item and its answer with
  `request(b, …)`.
- **`finishStop`** has no turn and takes the real context: `awaitMarkers`, then `awaitRecordingStop`, as today
  (`drain.go:22-53`, `:120-136`).
- **`collectRuns`** waits for each run's return, for `until`, or for the runtime's stop (`ErrClosed`), and then
  **looks at the run's return once more** (F8). `endRuns` stays as it is (`:168-175`).

### 4.4 A removal (`shutdown.go`)

```go
type askFunc func(context.Context, item) (reply, error)
func (r *Runtime) Remove(ctx context.Context, app AppID) error
func (r *Runtime) Undeploy(ctx context.Context, app AppID) error
func (r *Runtime) remove(ctx context.Context, a *appState, ask askFunc) error
func (r *Runtime) removeTurn(b bound, a *appState, ask askFunc) (reply, error)
func (r *Runtime) awaitRemoved(ctx context.Context, rep reply) error
```

- **`remove`:** the test seam `removeFault`, **before** the turn is taken
  (`TestCloseReportsNothingOfARemovalThatCameFirst` removes the app from inside it); `boundOf`; `takeTurn(b, a,
  false)`, which withdraws a pending start and goes on; `removeTurn`; `leaveTurn`; `awaitRemoved(ctx, rep)`.
- **`removeTurn`:** live → `ErrActive`; removed → `ErrRemoved`; `ask(b, item{kind: iRemove})`; then `cancelSrc` and
  `notifyRemoved`, both under the turn, so that whoever gets it next sees the sinks' contexts ended.
- **`awaitRemoved`** waits for the last markers and the recorder **without the turn** (F5, I25).
- **`Remove`** passes `requestCommitted` as its `askFunc`: once the removal is queued, the caller's bound no longer ends
  the wait, as today. **`Close`'s work** passes `request`, as today.
- **`Undeploy`** is today's body of the facade (`apphandle.go:86-95`): `Remove`; on `ErrActive` or `ErrDrainIncomplete`,
  `Drain` and then `Remove`. Three calls, each with its own turn. The facade keeps
  `return mapErr(a.rt.Undeploy(ctx, a.id))`.

### 4.5 `Close` and the abort (`shutdown.go`)

- **`Close`** closes the in-flight gate first, as today (`:70-86`). From then on no start begins: `tryStart` looks at
  the gate under `turn.mu`.
- **`shutDown`** (`:91-105`), new second step:

  ```go
  // withdrawStarts ends every start that the router has not committed. None begins after the in-flight gate is closed.
  func (r *Runtime) withdrawStarts() // for each app of appList(): under turn.mu, if start is set, withdraw it
  ```

  Then, as today: wait for the calls inside the gate (now only `Add`), `closeApps`, `stopRuntime`.

  **Why this step.** The trial ends a pending start only when `closeApps` gets to its app, and `closeApps` goes through
  the apps one after the other, the last one first. *The schedule, seen in a run:* (a) App A is deployed, then app B,
  which is live. (b) B's sink holds the router. (c) `Start` of A is queued. (d) `Close` with 30 seconds left begins with
  B and waits for its barrier behind the router. (e) A's start waits on, until the sink lets go or `Close` runs out of
  time. The owner's answer is "now".

  The sweep is complete: a start that passed `tryStart` before the gate closed has its attempt stored under the same
  `turn.mu`, its app is in the list, and no start passes it afterwards. It does not look at `Close`'s bound: if that is
  met, the abort follows and the start's answer is `ErrClosed` all the same.
- **`closeApps`, `closeApp`** (`:109-147`): today's bodies without `started`: `Drain`, then `remove(ctx, a, r.request)`.
- **`stopRuntime`** (`:151-161`), under `inflight.mu`: for every listed app `abort()`, **then** `close(r.stopped)`. An
  app that `add` lists later is refused there already (`router_lifecycle.go:30-47`,
  `TestAnAddReleasedAfterCloseGaveUpIsNotLeftInstalled`).

### 4.6 An input, the count and the settle step (L2, `inside.go`, `requests.go`, `boundary.go`, `lifecycle.go`)

```go
func (g *admission) enter() error        // counts the call, or refuses it
func (g *admission) leave() error        // ErrClosed when the runtime stopped while the call was inside
func (g *admission) seal()               // L2; L34 replaces it by T5's move
func (g *admission) abort()              // sets bit 63
func (r *Runtime) settle(ctx context.Context, a *appState) error
func (r *Runtime) enqueueInput(ctx context.Context, a *appState, it item) error
func (r *Runtime) offer(a *appState, it *item, done <-chan struct{}) offerResult // queued, sealed, stopped, ended
func (r *Runtime) refused(a *appState, stream int, err error) error              // L1
```

`Send` (`boundary.go:166-175`), `SendPayload` (`:109-137`), `BatchEnd` (`lifecycle.go:188-204`) and `TableWrite`
(`requests.go:139-154`) keep their `gate` and their value checks, in today's order, and then call `enqueueInput` where
they call `enqueue` or `request` today. The first three return `r.refused(a, stream, err)` at the gate and at
`enqueueInput` alike. A table write is not counted in `AfterDrain`, leaves the count once its item is queued, and then
waits for the router in `await`.

**`enqueueInput`:**

1. `ctx.Err()`: an ended context queues nothing.
2. The stamp `it.now = r.cfg.Now()`, for every kind but `iBatchEnd` and `iWrite`, which the router stamps (today
   `requests.go:64-71`).
3. `done := ctx.Done()`.
4. `enter()`; a refusal is returned. **From here to step 6 nothing of the caller's is called.**
5. `offer(a, &it, done)`.
6. `leave()`: if it says `ErrClosed`, that is the answer, whatever became of the item.
7. Only now, if the bound ended the wait, `ctx.Err()`; else nil, `ErrDrained` or `ErrClosed` by the `offerResult`.

**`offer`** takes the item by pointer: by value each call copies some 300 bytes, about 5 ns. It looks at the abort bit
(stopped); tries the send without waiting (queued); then one `select` over the intake, `ended` (sealed), `r.stopped`
(stopped) and `done` (ended). The first look is needed because a router that has ended leaves room in its intake.

**`enter`** loops: load the word; refuse by it; else swap in the word plus one. A refused call never changes the word,
so refused senders cannot hold a stop (the plan's I5). **`leave`** takes one off in one atomic add and reads the word
it left: if the state says "a stop has begun" and the count is 0, it closes `idle`; if bit 63 is set, it returns
`ErrClosed`.

**The layout, so that L34 need not do it again.** Bit 63 is the abort, bits 60 to 62 are the state, bits 0 to 59 the
count, from L2 on. In L2 the state has two values: 0, open, and 2, sealed. 2 is today's `phaseDraining` and L34's
`phaseStopping`, so `leave`, `abort`, `offer`, `idle`, `ended`, `settle`'s wait and the padding stay as they are in
L34. What L34 changes: `enter` refuses by the phase in place of "sealed"; `seal` goes, since T5 writes 2 in the same
place, and `settle` closes `ended` itself.

**`seal`** (L2) sets the state with one atomic `Or` and reads the word as it was: if it was sealed already, nothing;
else close `ended`, and if the count was 0, close `idle`. Together with `leave`, which reads the word after its own
subtraction, exactly one of the two sees "sealed and nobody inside" first, so `idle` is closed once.

**`settle`,** under the run turn in L2 and under the turn in L34: in L2 `seal`, in L34 close `ended` if it is open; if
`idle` is closed, nil, whatever the context says; else wait for `idle`, the bound or the runtime's stop. In L2 it is
the last step of `awaitRuns` in both of its branches, so a repeated stop settles too (I20); it is reached only after
the quiet item is queued, so a stop that committed nothing seals nothing.

**The late wake is on purpose.** The admissions end at T5, and the calls that wait for room are woken only in `settle`,
after the runs are back. So the last row of a source that waits for room when the stop commits is still delivered
(`TestASourcesRowThatWaitsForRoomAtTheStop`), and a second stop frees a source that the first one gave up on.

**The second look names the state of that moment.** In L2 a call that is held past the gate while its app is stopped and
removed is told `ErrDrained`, and counted; from L34 on, with the phase in the word, it is told `ErrRemoved`
(`TestASendHeldOverARemovalIsToldOfIt`).

## 5. The invariants, each with its reason

| # | What holds | Why |
|---|---|---|
| P1 | until its commit a stop, a start or a removal changes nothing, and a call that gives up before the commit leaves the app as it was | the turn is not a state. T5 comes after the quiet item is queued; T7 after the look at the bound; a pending start writes no phase; `take` withdraws only if the bound is not met |
| P2 | nobody waits with the turn for a sink or for the recording | `finishStop` and `awaitRemoved` run after `leaveTurn`. So an `Undeploy` beside a call that waits at a sink gets the turn |
| P3 | a stop that withdrew a start is answered without the turn (F1) | the start writes T4 and gives the turn back; from `stopped` only a removal leads on. So the app is stopped for good, whoever has the turn next |
| P4, P5 | a waiter withdraws every start that gets ahead of it, and never spins | each turn given back closes `freed`, which wakes every waiter; each looks again under `turn.mu`, where a taken turn and its attempt are one step. On a committed start the waiter is parked on `freed` |
| P6 | a start with an ended context shows nothing and queues nothing | `boundOf` has looked before the turn; `tryStart` refuses before it sets `start` |
| P7 | the abort ends a start at each of its waits, and nothing of the app runs after it | `commitStart` has `r.stopped` in its one `select`; `startAppGoroutines` looks at the stop under `inflight.mu`, which `stopRuntime` takes to close it |
| P8 | no source is opened after a stop has listed the runs | unchanged: `Run` looks at `waited` under `runMu` (`lifecycle.go:155-181`), and `endRuns` sets it there |
| P9 | no method of the caller's context runs while the turn or the in-flight gate is held, or while the call is counted | `boundOf` before, `answer` after; steps 1 to 3 and 7 of `enqueueInput` stand outside steps 4 to 6 |
| C1 | nil from an input means: it was queued ahead of the barrier and before the runtime stopped | a counted call's item is queued before it leaves; `settle` waits for the count before the barrier is queued; `leave` returns `ErrClosed` if the abort bit was set before it |
| C2 | `settle` ends | no call joins after T5 (or `seal`): the count only falls; each call inside is woken by `ended`, the abort or its own bound |
| C3 | `idle` and `ended` are closed once each | `idle`: by the one atomic step that first sees "stopping and 0"; `ended`: in L2 by the one `seal` that set the state, in L34 only in `settle`, under the turn, behind a look |
| C4 | the phase has one authority | all writes but T8 are made with the turn; T8 is the router's while the remover has the turn |
| C5 | every refusal with `ErrDrained` of an input of a source stream is in `AfterDrain` once | each goes through `refused`, at the gate or at the second look, and never through both: a call refused at the gate does not go on |

No fairness is promised for the turn: whoever looks first takes it. A waiter keeps its bound, so an endless stream of
other calls can cost it its bound and nothing else.

### 5.1 Every wait under the turn, and what ends it

| Who | Waits for | Ended by |
|---|---|---|
| a start | room in the intake, or the router's answer (one `select`) | room; the answer; `cancel`; the bound while pending; the abort |
| a committed start | the router's answer | the answer; the abort. Not the bound: the commit's answer is on its way, and the router waits for nothing in between but the app's starting rows |
| a start | `inflight.mu` in `startAppGoroutines` | short: nobody waits with it |
| a stop | room for the quiet item | the bound; the abort |
| a stop | the runs (a source that does not return) | the bound; the abort (L3a) |
| a stop | `settle`: the calls inside | the last one out; the bound; the abort |
| a stop | room for the drain item, and the barrier's answer | the bound; the abort |
| a removal | room for the removal | the bound; the abort |
| a removal | the router's answer | the answer; the abort; for `Close`'s work its bound too. Not the caller's bound, as today: no app is removed behind a caller that gave up |
| any waiter for the turn | `freed` (it does not have the turn) | the turn given back; its bound; the abort |

### 5.2 The locks

`turn.mu` is taken before `inflight.mu` (in `tryStart`), and `runMu` before `inflight.mu` (in `Run`, as today).
`turn.mu` and `runMu` are never held together. None of the three is held over a wait or over a call of foreign code.
The turn is not a lock: it is held over waits, and §5.1 lists them.

### 5.3 Foreign code that could run under them (F3)

"Under" is: while the turn, `turn.mu` or `inflight.mu` is held, or while a call is counted.

| Code | Can it run under them | Answer |
|---|---|---|
| a caller's context: `Done`, `Err` | no, from L0 (run turn, in-flight gate), L2 (counted) and L34 (turn) on | `bound`; `enqueueInput`'s order |
| a caller's context: `Value`, `Deadline` | no | `bound` answers both itself |
| a **custom** context behind a derived one (`context.WithCancel`, `WithTimeout`) | its `Err` runs on a goroutine of the standard library before the derived `Done` closes | **cannot be repaired here;** §9.1 |
| `Config.Now` for an event or a rejected payload | no | step 2 of `enqueueInput`, before the count |
| `Config.Now` for `Add` | today inside the in-flight gate | L0 reads it before the gate |
| `Config.Now` in `tick` | on the ticker's goroutine, which has neither | — |
| `Config.Now` in `enqueue`'s default branch (`requests.go:64-71`) | only for a kind that the switch does not name | a **new lifecycle kind must be named there**, or the clock runs under the turn. `TestEnqueueStampsEachItemThatArrives` has a row per kind |
| a sink's `Write` | on the flusher's goroutine. It is waited for only without the turn | `finishStop`, `awaitRemoved`. A lifecycle call made from inside a `Write` waits for that `Write`, to its bound, as today |
| a source's `Open` | on its run's goroutine. A stop waits for it **with** the turn, to its bound or the abort | as today with the run turn. A stop made from inside an `Open` waits for itself to its bound, as today |
| a recording's writer | on the recorder's goroutine; waited for without the turn | `finishStop`, `awaitRemoved` |
| `OnRemoved` and `cancelSrc` | yes, under the turn | both only cancel contexts of the standard library (`deploy.go:103-104`), which runs callbacks on goroutines of their own |
| S4.1b-4's `Prepare` | it would run while a start has the turn | not here: that part's design must say it. `bound` does not help a source that calls the lifecycle from `Prepare` |

## 6. What ends the known issues and the faults on `main`

| Fault | Ended by | Shown by |
|---|---|---|
| S3.3-1-3: a refused batch end is recorded and counted | L1 | `TestARefusedInputIsNotRecorded` |
| S4.1b-2-2, first form: a send held past the gate while a stop runs to its end gets nil and is dropped | L2: the count and `settle` | `TestASendPastTheGateIsDecidedBeforeTheBarrier` |
| S4.1b-2-2, second form: a send let go after the engine has stopped gets nil | L2: the look at the abort, and `leave`'s answer | `TestASendLetGoAfterTheEngineHasStoppedIsRefused`; for a send held between the look and the send, `TestAnInputThatTheAbortOvertakesBeforeItsSendIsRefused` |
| S4.1b-2-4: a `Stop` without a deadline stays blocked after `Close` has given up | L3a | `TestTheAbortEndsALeadingStop` |
| F2: a lifecycle call from another call's own context waits for that call | L0; L34 keeps it on the turn | §9.1 |
| F8: a stop at its deadline loses the errors of sources that are back, and counts them as out | L3a | §9.4. Until then a second `Stop` reports them |
| a start behind a held-up router waits past its deadline | L34 | `TestAStartsBoundWithdrawsItsActivation` |

## 7. What an answer says of an input

For the documentation of `cep.StreamInput` (`input.go`), `cepio.Emitter` (`io/cepio.go`) and `cep.Table` (`table.go`),
in these words or plainer.

**A row, a batch end** (and a payload, which has no method in the facade yet).

- **nil:** the engine took it in while it ran, ahead of the app's stop. If the app stops and the engine is not closed
  in a hurry, it was decided: processed, late or rejected, each in its counter. A `Close` that runs out of time drops
  what is still queued, so after one nil does not prove an effect.
- **`ErrStopped`, `ErrUndeployed`, `ErrNotStarted`, or your context's error:** it was not taken and left no trace. On a
  source stream `ErrStopped` is counted in `AfterDrain`.
- **`ErrClosed`:** the engine was closed or was closing. **It says nothing about the input:** it may have been
  refused, lie unread, or have been processed, with its output delivered and its record in the recording. It is in no
  counter. A program that sends again after `ErrClosed` can send twice.

**A table write** is answered by the router.

- **nil:** the rows are applied. **`ErrStopped`:** they are not.
- **`ErrClosed`:** nothing is known, as above.
- **Your context's error: nothing is known either,** once the write was queued. The call stops waiting, and the rows are
  applied when the router gets there. This is so on `main`; only the sentence is new.
  *Example:* you insert a row with a limit of one second while a slow sink holds the engine up. After a second you get
  "deadline exceeded". The row goes in a moment later.

L2 writes these comments. Its tests are in §9.3: `TestErrClosedAtTheAbortSaysNothingOfTheInput`,
`TestAnInputThatTheAbortOvertakesAfterItsEffectIsToldErrClosed`, `TestATableWritesContextErrorSaysNothingOfTheRow`.

## 8. Three recommendations for the reviewers

### 8.1 One word or two (F14)

**One word:** the phase, the abort bit and the count are one `atomic.Uint64` from the end of L34 on (`921be5177`).
**Two words:** the phase stays an `atomic.Int32`, and L2's word keeps its two states (`3874129f4`).

**They cost the same.** Measured on neighbouring commits of the trial, 1 and 4 CPUs, 15 workloads. Run 1 (11 rounds) had
one row that stood out, `SendPathParallel/shards=1` at 4 CPUs, one word 21 % slower; the separate confirmation (16
rounds) had −1.3 % there, 8 rounds of 16. The largest difference that was confirmed is the caller's side alone with four
senders (§12): one word +3.2 %, about 6 ns, in 12 rounds of 16. Against `main` every path with a router behind it is
faster or inside the noise with either form. So clarity decides.

| | For | Against |
|---|---|---|
| **one word, recommended** | one authority for "does this app take input": the admission and the count are one step, so no order of two writes has to be argued; a call refused at the second look is told the state of that moment (`ErrRemoved` after a removal) without a third look | `Load`, `Store` and the swap of the phase are methods with a loop; the gate's first look reads the line that every sender writes |
| two words | the phase stays a plain atomic; L34's diff is smaller by about 100 lines | "sealed" is a second, later copy of "stopping": T5 writes the phase, `settle` seals as in L2, and a call that passed the gate before T5 can still join the count until then. That is right too, but it is one more order to know; and a refusal at the second look has to look at the phase again (`nowRefused`) to tell `ErrRemoved` from `ErrDrained` |

L34 makes the change in a commit of its own (§9.5, commit 7). If a reviewer wants two words, that commit is left out:
T5 stays the store of the phase, `settle` keeps L2's `seal`, and `enqueueInput` gets the trial's `nowRefused`. Nothing
else in this note changes.

### 8.2 The test seams

Each is a nil function of `Runtime`, set by the package's tests only.

| Seam | Where | Path | Needed | Without it |
|---|---|---|---|---|
| `activateHold` (today) | `endStart`, before the launch | a start | yes | as today |
| `launchHold` (today's `openHold`, renamed) | `startAppGoroutines`, after the goroutines and before T3 | a start | yes | "the gate opens only once the app's goroutines run" has no instant to look at |
| `commitHold func()` | the router, between a start's commit and its answer | a start | yes | a committed start that has no answer yet cannot be held. Its rows (bound, `Drain`, abort against a committed start) would be races |
| `inputHold func(step string)` | `enqueueInput` and `offer` | **every input** | yes, one seam | the tests would call `enter`, `offer` and `leave` by hand. That shows the parts right, and not that `enqueueInput` leaves the count before it asks the context, or returns what `leave` says |

**One seam on the sender's path, not two.** The trial has `admitHold(admitted bool)` and `offerHold(step string)`, each
with a nil check at its places. This note proposes one, `inputHold`, called with `"admitted"` (right after `enter`),
`"looked"` (after the look at the abort bit) and `"queued"` (after the item is in the intake, before `leave`). The tests
need these three places and no other: `"admitted"` for a call inside, `"looked"` and `"queued"` for the two orders of an
abort and an admitted input. The spike measured two seams at 0.9 ns of about 65. L2 measures its final form, seam
included (§12). `countHold` (plan, L2) is not needed: a refused call that joins the count is caught without it (§9.3).

### 8.3 F4: behind a full intake a `Stop` refuses no input until its first item is queued

*What a user sees.* The intake is full because a sink holds the engine up. The program calls `Stop`. **Today** the
next `SendRow` gets `ErrStopped` at once. **From L34 on** the app is live until the stop's first item has a place: a
`SendRow` in that time waits for room like any other, and can be taken, which is then true: it is processed ahead of
the barrier. If the `Stop` runs out of time first, the app is live and nothing was refused or counted; today the
refused rows are lost in that case although the app goes on.

**It lasts from L34 to L5.** L5 (plan §10, D1 and "L5 in short") gives the stop a cutoff that needs no room, so the stop
commits at its call and the admissions end at once again. L5 also replaces the one test that shows the difference,
`TestADrainThatCannotQueueLeavesItsTurnToTheNext`. So it is a line in L34's pull request and in the release notes if a
release falls between the two, and no question for the owner.

**Could the admissions end earlier inside L34?** Two ways, neither recommended. A state "closing" that reopens when
the stop gives up: it breaks P1 and brings `holds` and `restorePhase` back. A pause that holds new senders until the
stop has committed or given up: P1 holds, at the price of one more bit, one channel per pause and one more wait on the
sender's path, for a difference that L5 removes.

## 9. The jobs

Each job's rules are the plan's D7: every new test is seen red first, at an assertion; every new test has a planted
defect that turns it red at an assertion; a refactor's tests are seen green on both sides. **A plant that no test can
force is not written,** and no entry has `"expect": "passes"`. Before each merge of L2, L3a and L34 a job on a scratch
branch runs the lifecycle tests 30 times under the race detector at 1 and 4 CPUs (plan §11).

### 9.1 L0. The caller's context, as a step under the turn sees it (F2, F3) — 0.5 points

**The fault.** `Stop(ctx)` takes the app's run turn and then asks `ctx` for its `Done` and its `Err`
(`drain.go:180-211`). A context is the caller's code. If such a method calls `Stop`, `Undeploy` or `Close` for the
same app, that call waits for the run turn of its own caller: to its deadline, or for ever. `Add` and `Activate` ask
their context inside the in-flight gate (`lifecycle.go:47-60`, `:86-109`), so a `Close` made from there waits for its
own caller too. So does a `Close` made from `Config.Now`, which `enqueue` calls for an `iAdd` inside the gate
(`requests.go:64-71`).

**What changes.**

| File | What |
|---|---|
| `internal/runtime/bound.go` (new, about 60 lines) | §4.1, without `stuckRuns` |
| `internal/runtime/drain.go` | `awaitRuns(ctx, a)` becomes: `b := boundOf(ctx)`; `takeRunTurn(b, a)`; `stopRuns(b, a)`; `leaveRunTurn`; `b.answer(err)`. `func (r *Runtime) stopRuns(b bound, a *appState) ([]error, error)` is today's body under the turn, with `b` and `b.done`, and `stuckRuns{a.id, stuck}` for its last error. `stuckRuns` is new here; the import block does not change, so `g2-117` and `g2-127` keep their anchors |
| `internal/runtime/lifecycle.go` | `Add(ctx, app)`: `b, now := boundOf(ctx), r.cfg.Now()`; `id, err := r.add(b, app, now)`; `b.answer(err)`. `func (r *Runtime) add(b bound, app App, now int64) (AppID, error)` is today's body, gate included, and sends `item{kind: iAdd, add: &app, now: now}`. `Activate(ctx, app)`: `b := boundOf(ctx)`; `return b.answer(r.activate(b, app))`; `func (r *Runtime) activate(b bound, app AppID) error` is today's body, gate included |
| `internal/runtime/requests.go` | `enqueue`'s switch: `case iTick, iAdd: // bring their own time`, and the comment above it |
| `cep.go`, `apphandle.go`, `deploy.go` | comments only, on `Deploy`, `Start`, `Stop`, `Undeploy` and `Close`, see the limit below |

**The red tests** exist (`d6175556c`, `lifecycle_own_context_test.go`, root): the job brings that file, and **not** the
trial's `lifecycle_turn_test.go` version, whose helper type has the same name `callingContext`.

- `TestALifecycleCallFromACallsOwnContextReturns`: 58 rows, a call (`Start`, `Stop`, `Undeploy`, `Close`, `Deploy`,
  `SendRow` with `EndBatch`) whose own context's `Err` or `Done` makes another one (`Start`, `Stop`, `Undeploy`,
  `Close`, or a `Stop` of a second app whose context stops this one), at each place where the outer call asks. Under
  virtual time the inner call has a limit of a second and must be back before it; both return; an app that the inner
  call stopped takes no row. **26 rows are red on `main`,** each with `Err` and with `Done`:

  | Inner call | Inside the context of | Rows |
  |---|---|---|
  | `Close` | `Deploy`, `Start`, `Stop`, `Undeploy` | 8 |
  | `Stop` | `Stop`, `Undeploy`, `Close` | 6 |
  | `Undeploy` | `Stop`, `Undeploy`, `Close` | 6 |
  | `Stop` of another app whose context stops this one | `Stop`, `Undeploy`, `Close` | 6 |

  The first three lines are the trial's 20. `Close` inside `Close` is no row: a later `Close` waits for the first one,
  as documented (§15).
- `TestALifecycleCallFromTheContextOfACallAtItsDeadlineReturns`: 6 rows, all red on `main`: a `Stop`, an `Undeploy` or a
  `Close` meets its deadline at a source that does not return, and its context's `Err`, asked for the answer, makes a
  `Stop` or an `Undeploy`. On `main` the place is `drain.go:211`. It is needed beside the first: if `answer` is called
  before the turn is given back, it alone is red.
- `TestACloseCalledFromAnAddsClockReturns` (new, `internal/runtime`, with `testing/synctest`): `Config.Now`, once
  armed, calls `Close` with a limit of a minute from inside `Add`. Asserted: that `Close` returns nil and `Add`
  `ErrClosed`. Red on `main` at that assertion: "Close inside: context deadline exceeded".

**An existing test that changes:** `TestEnqueueStampsEachItemThatArrives` (`requests_arrival_internal_test.go:383`), its
row for `iAdd` alone: the item keeps the stamp that it brings, after no read of the clock. Plan §6 does not name it.

**What `Add`'s stamp means now.** It is read before the gate and not at the queuing, earlier by what an `Add` needs to
pass the gate and to validate the app. The router raises a stamp that is behind the last one (`raiseStamp`), as it does
for any caller that was held up between its clock and the intake.

**The limit that no form repairs, to write into the comments.** A context made with `context.WithCancel` or
`WithTimeout` from a custom one: when the custom context ends, the standard library calls its `Err` on a goroutine of
its own, and closes the derived `Done` only afterwards. If that `Err` calls `Stop`, the first `Stop` does not see its
context end, and the two wait for each other until the bound of either: a limit of one second became eight in a probe,
on `main` and on the trial. The engine cannot see it. The comments of the five calls say: *"The methods of ctx must
not call the engine's lifecycle: Deploy, Start, Stop, Undeploy, Close."*

**Planted defects,** each tried on L0's draft for this note and red at an assertion.

| The fault | Caught by |
|---|---|
| `awaitRuns` takes its bound once it has the run turn | `TestALifecycleCallFromACallsOwnContextReturns`, the rows of `Stop`, `Undeploy` and `Close` |
| `awaitRuns` asks for the answer before it gives the run turn back | `TestALifecycleCallFromTheContextOfACallAtItsDeadlineReturns` |
| `Activate` takes its bound inside the in-flight gate | the first test, `Close` inside `Start` |
| `Add` takes its bound inside the in-flight gate | the first test, `Close` inside `Deploy` |
| `add` reads the clock, inside the gate, and `Add` does not | `TestACloseCalledFromAnAddsClockReturns`. A second reading beside the first is caught by `TestEnqueueStampsEachItemThatArrives` |

Re-anchored: `g2-112` (`Add`'s text in `lifecycle.go`). L34 re-anchors the first three on the turn.

**Not a hot path:** nothing is measured.

### 9.2 L1. A refused input is counted, and never queued or recorded — 2 points

As plan §4, L1, and D6, a; the trial built it so. Four additions.

- **`gate` returns the app with `ErrDrained`,** so that its callers can count (`requests.go:35-52`).
- **`TestBatchEndQueuesNoRefusedIDWhileTheAppDrains`** (`boundary_batchid_internal_test.go:110`) turns red: it asserts
  that a refused end is queued. Its successor is the same test: nothing is queued, and `AfterDrain` is 4.
- **`TestAFailedSecondDrainKeepsADrainedAppRefusingSend`** (`drain_test.go:365`): the successor's number is **2**, not
  the plan's 1: the test sends twice after the drain.
- **Until L34** a `Drain` with an ended context closes the gate for a moment (`drain.go:22-53`, `:66-72`), and an input
  refused in that moment is now also counted. The pull request says so, as the plan has it.

The red test is R's `TestARefusedInputIsNotRecorded` (`input_refused_test.go`). New tests and plants: plan §4 and §6,
unchanged. L1 is the first job with a plant in a `_test.go` file and runs that one through the tool first.

### 9.3 L2. The count, the wake, the settle step, the abort bit — 3.5 points

**What changes:** §2.2's `admission`, §4.6. Files: new `internal/runtime/inside.go`; `requests.go` (`TableWrite`),
`boundary.go` (`Send`, `SendPayload`), `lifecycle.go` (`BatchEnd`), `drain.go` (`settle` in `stopRuns`), `app.go` (the
field and its `init`), and, **not in the plan's list,** `shutdown.go` (`stopRuntime`: the abort bits before the stop)
and `runtime.go` (the seam); the comments of §7 in the root package; `docs/product/known-issues.md`.

The router's `inputApp` (`router_intake.go:37-47`) keeps its check for an input behind the barrier. Nothing reaches it
any more; its comment says that it guards a broken invariant.

**Commits:** 1. the benchmark of §12. 2. `inside.go` with its callers, `settle` and the abort, and the tests. 3. the
plants. 4. the comments and the known issue.

**Tests.** The first three are R's. Without a package: `internal/runtime`.

| Test | What it forces | What it asserts |
|---|---|---|
| `TestASendPastTheGateIsDecidedBeforeTheBarrier` (root, and once inside) | a row, a batch end and a payload, good and bad, held in their context's first `Err` past the gate while a stop runs to its end | each is refused with `ErrDrained`, or its row, record or reject is there; the table write's rows guard its rule |
| `TestAStopCalledFromASendsContextReturns` (root) | the `Err` of a send's context calls `Stop` | the `Stop` is back before its deadline; the send says what became of its row |
| `TestASendLetGoAfterTheEngineHasStoppedIsRefused` (root) | 32 sends held past the gate; a `Close` that gives up, one that returns nil; then the sends go on | each is `ErrClosed` |
| `TestAStopCalledFromACancelledSendsContextReturns` | a send waits for room when its context ends; the `Err` that it asks for its answer calls `Drain` | the `Drain` does not wait for that send; no row was queued |
| `TestARepeatedStopWaitsForTheCallInside` (I20) | a call held at `"admitted"`; a source that does not return; a first `Drain` gives up at the source; a second one | the second is parked in `settle`, no drain item is queued; once the call is let go its row is delivered ahead of the barrier, the source still out |
| `TestAStopCutOffInTheSettleStepSettlesAgain` (I27) | a stop cut off in `settle`; then two stops beside one held call | no barrier before the call is out; both stops return. **Replaces** the plan's `TestTwoStopsBesideOneHeldSenderBothReturn`; its rows for the token go with the token |
| `TestTheSettleStepDoesNotWaitForRefusedCalls` (I5) | a call held inside; then refused calls that overlap | the stop waits for the one alone; every refused one is in `AfterDrain` |
| `TestASenderWaitingForRoomIsWokenByTheSeal` | a full intake, a held router, a stop that has committed; one row per entry point | the call is refused while the router is still held and before the barrier is queued; one of another app goes on waiting; each sender is joined before its result is read |
| `TestTheAbortReachesACallInside` (I23, I24) | a call held at `"admitted"`; a stop in `settle`, or none; a `Close` that gives up; the router is gone; room in the intake; the call goes on | the stop and the call: `ErrClosed`; the intake as empty as before. **Replaces** the plan's `TestCloseEndsAStopInTheSettleStep` |
| `TestAnInputThatTheAbortOvertakesBeforeItsSendIsRefused` (F7) | held at `"looked"`, for all four calls | `ErrClosed`; nothing recorded, no output |
| `TestAnInputThatTheAbortOvertakesAfterItsEffectIsToldErrClosed` | held at `"queued"`, at once or after a wait for room, until the output, the record or the row is seen | `ErrClosed`, with the effect there |
| `TestErrClosedAtTheAbortSaysNothingOfTheInput` | a call that is not out when the runtime stops, its item taken by the router | `ErrClosed`, and the input is in the recording, which has no stop |
| `TestATableWritesContextErrorSaysNothingOfTheRow` | a table write waits for its answer behind a held router when its context ends | the context's error, and the row is applied later |
| `TestARefusalAtTheGateIsCountedOnASourceStream` | L1's table, and each row once more as a refusal at the second look | each counted once |
| `TestARemovalWaitsForTheCallInside` | the removal of a live app beside a held call; in L2 by `Remove`, `Drain`, `Remove`, as the facade does, in L34 by `Undeploy` | the row is delivered before the app is gone |

The trial's texts of these tests are written on L34's form. For L2 the word is `a.inside.word`, and the helpers `call`,
`begin` and `turnWorld` of the trial's `turn_internal_test.go` come with them, without what looks at the turn.
`TestASendHeldOverARemovalIsToldOfIt` is L34's: L2 answers `ErrDrained` there.

One test of the trial is **not** built: `TestNoSendReturnsNilOnceTheRuntimeHasStopped`, many senders that meet the
abort. Tried for this note: with both looks at the abort bit taken out it stays green, 3 of 3. So it shows nothing that
the forced tests do not.

**An existing test that changes and that the plan does not name:** `TestAWaitingEventKeepsTheTimeItWasHandedInAt`
(`requests_arrival_internal_test.go:299`): its witness `isParkedInSelect(sender, "enqueue")` (`:316`) becomes `"offer"`.
Without the change it runs 60 seconds to its ceiling.

**Planted defects.** Each was tried on the trial's code but for those marked.

| The fault | Caught by |
|---|---|
| a repeated stop skips `settle` | `TestARepeatedStopWaitsForTheCallInside` |
| `settle` returns with a call inside | `TestAStopCutOffInTheSettleStepSettlesAgain` |
| the last call out does not close `idle` | the same test, under virtual time, so that it is red at an assertion and not at a ceiling |
| `settle` does not close `ended` | `TestASenderWaitingForRoomIsWokenByTheSeal` |
| `enter` counts a call of a sealed app | `TestTheSettleStepDoesNotWaitForRefusedCalls` |
| `enqueueInput` asks the context before it has left the count | `TestAStopCalledFromACancelledSendsContextReturns` |
| `enqueueInput` enters the count before the first `ctx.Err()` (not tried) | `TestAStopCalledFromASendsContextReturns` |
| `stopRuntime` sets no abort bit | `TestTheAbortReachesACallInside` |
| `offer` does not look at the abort bit | the same test |
| `leave` does not say that the runtime has stopped | `TestAnInputThatTheAbortOvertakesBeforeItsSendIsRefused`, `TestAnInputThatTheAbortOvertakesAfterItsEffectIsToldErrClosed`, `TestErrClosedAtTheAbortSaysNothingOfTheInput` |
| a table write waits for the router past its context's end | `TestATableWritesContextErrorSaysNothingOfTheRow` |
| `Send` queues through `enqueue` (the revert; red on `main`) | `TestASendPastTheGateIsDecidedBeforeTheBarrier`, `TestASendLetGoAfterTheEngineHasStoppedIsRefused` |
| a refusal at the second look is not counted | `TestASenderWaitingForRoomIsWokenByTheSeal` |
| `TableWrite` queues through `enqueue` | the same test, the table write's row. Tried for this note: the trial's row goes red as a deadlock of its bubble and not at an assertion. L2 gives that write a context with a deadline and asserts that it was back before it |
| `seal` before the quiet item is queued (not tried) | `TestDrainOfAnActiveAppWithAnExpiredContextLeavesItActive` (`lifecycle_deadlines_internal_test.go:57`): its `Send` after the failed `Drain` is refused |

"`enter` adds first and takes it back on a refusal" (plan §6) is not planted: taken back through `leave` it is the same
fault as "counts a call of a sealed app", and taken back by a plain subtraction no test can force the instant.

**Two sums, not one.** Every test of L2 and L34 in which senders race a stop compares (a) the sends that got nil with
the outputs, late and rejected ones, and (b) the sends that got `ErrDrained` with `AfterDrain`, and fails on any other
answer that it did not provoke. The old single sum, outputs plus `AfterDrain` equals nils, lets a lost row and an
uncounted refusal cancel out. `TestASendRacingDrainIsNeverLostSilently` (`internal/runtime/drain_test.go:323`) is
changed so.

### 9.4 L3a. The abort ends the wait for the runs, and a run that is back is reported — 0.5 points

**What changes** (`drain.go` only): `collectRuns` of §4.3, cut out of `stopRuns`, which with one more case would have
a complexity of 11 where the linter allows 10. The first stop passes `b.done`, a repeated one `closedChan()`. Its wait
has a third case, `r.stopped` (`ErrClosed`), and after the wait it looks at the run's return once more.

**Tests, all three red on `main`.**

- `TestTheAbortEndsALeadingStop` (R, `lifecycle_abort_test.go`, root): a `Stop` without a deadline waits for its source;
  a `Close` gives up. The `Stop` returns `ErrClosed`.
- `TestADrainAtItsBoundStillReportsTheRunsThatAreBack` (`7625b2ffc`, `internal/runtime/drain_collect_internal_test.go`):
  one run stays, 64 have returned an error. At the bound the `Drain` names one run as out and reports 64 errors.
- `TestAStopAtItsDeadlineStillReportsTheSourcesThatAreBack` (`7625b2ffc`, `lifecycle_source_errors_test.go`, root): the
  same as a user sees it. On `main` `StopReport.SourceErrors` loses about half, and the text counts sources that
  returned as out.

**An existing test that changes and that the plan does not name:** `TestEveryStopKeepsItsOwnDeadline`
(`drain_runs_internal_test.go:56`), its two rows of a `Close` behind a `Drain`: "the first goes on waiting" is what this
job ends. And the frame list of `lifecycle_deadlines_internal_test.go:25` gets `collectRuns`.

**Planted defects:** "the wait for the runs does not see the runtime's stop", caught by the first test; "`collectRuns`
does not look at the return again", caught by the other two. **Of `drain.go`'s twenty entries none has its text in the
wait for the runs** (`:202-207`), by a listing of their find texts; of `g2-117` only the import block and the sleep
before `queueDrain` were read. L3a confirms it with the tool.

### 9.5 L34. The turn, the attempt, the table — 6 points

**What changes:** §2, §3, §4.2 to §4.5. Files: new `internal/runtime/turn.go`; `lifecycle.go`, `drain.go`,
`shutdown.go`, `app.go`, `requests.go` (`gate`), `router_lifecycle.go` (`activate`), `runtime.go` (`ErrStarting`, the
seams); and, **not in the plan's list,** `messages.go` (`item.attempt`) and `build.go` (sets `a.started`, which goes).
The facade: `cep.go` (`ErrStarting` and its case in `mapErr`), `apphandle.go` (`openSources`, `Undeploy`, comments),
`api/exports.golden`. Deleted: `drain_holds_internal_test.go`.

**Commits, each green by itself:**

1. The facade's `Start` is cut into the activation and `openSources`; `TestNoSourceOpensBehindAStop`, with a helper of
   the package `cep`'s own tests that makes the two calls with a stop between them. It guards what holds today.
2. `Undeploy` moves into the runtime, and the facade calls it.
3. Renames: `phaseDraining` → `phaseStopping`, `openHold` → `launchHold`.
4. **The mechanism, in one commit:** the turn, the attempt, the table, `phaseStopped`, `ErrStarting`, `StartError`;
   `holds`, `opened`, `started`, `draining`, `runTurn` and their functions go; the existing tests change as §10 says;
   the nineteen plants are retired with their successors; `TestAStartsBoundWithdrawsItsActivation` turns green. Never
   cut between the turn and the attempt. In this commit a start still runs inside the in-flight gate.
5. A start runs outside the in-flight gate (the owner's second answer), with its test.
6. `withdrawStarts` in `Close`, with its row; that row is seen red before (§4.5).
7. The phase moves into the word of L2 (§8.1); `seal` goes; `TestASendHeldOverARemovalIsToldOfIt`.
8. The other forced tests of the table below.
9. The model test.
10. The new plants.
11. Comments, `api/exports.golden` if it is not there already, the lines for the release notes: `ErrStarting`; a
    `Start` behind a held-up engine returns at its deadline; `Close` ends it at once; F4; a second `Undeploy` ends the
    first one's wait at a sink also if it came earlier (the plan's answer 13).

**Tests.** "→" names the plan's test that this one replaces; the plan's names are not built. All but the last five are
in `internal/runtime`, under virtual time unless said otherwise.

| Test | What it forces | What it asserts |
|---|---|---|
| `TestAStartsBoundWithdrawsItsActivation` (R) | a start behind a router that a sink holds; its bound ends | it is back at its bound with the context's error, the app is deployed and can be started |
| `TestAStopBeatsAStartThatTheRouterHasNotTaken` → `TestAStopBeatsAnActivationThatIsQueued`, `TestAWithdrawalReachesAStartThatWaitsForRoom`, `TestAContenderThatWaitsSeesTheStartPublished` row 3 | a start waits for room, or for the answer; a second start; a `Drain` | the second start: `ErrStarting`, at once. Start and `Drain` are back while the router is still held; the start's error is a `StartError` that wraps `ErrDrained`; no drain item is queued |
| `TestAWaitingStopWithdrawsEveryStartThatGetsAheadOfIt` → `TestACallWithdrawsOnlyTheAttemptItLoaded`, `TestAContenderThatWaitsSeesTheStartPublished` rows 1 and 2 | a `Drain` waits behind a start that its own bound ended, and a second start takes the turn first; the same with an ended context | the second start is withdrawn too; with an ended context neither. **To add to the trial's test, so that P4's spin is red at an assertion:** on a committed start `take` is called twice; both times the same open channel, and the attempt's word unchanged |
| `TestAStopThatWithdrewAStartNeedsNoTurn` (F1) | a `Drain` withdrew a start; a removal gets the turn before the `Drain` is awake and keeps it at a held router | the `Drain` returns nil at once |
| `TestOnlyALiveCallWithdrawsAStart` | two calls withdraw one start at once; one with an ended context | one wins, `cancel` is closed once; the ended one withdraws nothing |
| `TestACommittedStartGoesLiveAndAStopWaitsForIt` → `TestAStartsBoundAfterTheCommitStillGoesLive`, `TestTheGateOpensOnlyOnceTheAppsGoroutinesRun` | held at `commitHold`, `activateHold` and `launchHold` | the start goes live whatever its bound does; a `Drain` is parked, is answered by its own bound, or stops the live app; at `launchHold` the phase is not live yet |
| `TestAStartsAnswerIsDecidedByItsWord` → `TestAStopAndAStartMeetAtTheCommit` (I26) | each pair of signals of §3.1 ready before the start looks, 64 times | the same answer each time |
| `TestAStartWithAnEndedContextQueuesNothing` (I16) | a free intake | nothing queued, nothing shown |
| `TestClosesAbortEndsAStartAtEachWait` → `TestClosesAbortEndsAStartThatIsPending` (I17) | a `Close` gives up while a start waits for room, for the answer, or is committed and held | `ErrClosed` while the router is still held; no goroutine of the app runs |
| `TestACloseWithTimeLeftEndsAStartThatTheRouterHasNotTaken` (the plan's Q19) | a `Close` with time left; a start behind a held router, or committed | pending: the start is back with `ErrClosed` while the router is held. Committed: it goes live, and `Close` stops the app. **New row (§4.5):** the app whose sink holds the router was deployed after the one that starts: the start is back while the router is held, the app is stopped and has no starting row |
| `TestACallBehindTheTurnKeepsItsDeadlineAndChangesNothing` → `TestOneLifecycleCallOfAnAppRunsAtATime`, `TestAStopThatQueuedNothingLeavesTheAppAsItWas` | each pair of `Activate`, `Drain`, `Remove`, `Undeploy` and `Close`'s work, the first held with the turn | the second is parked, is answered at its own deadline, and changed nothing |
| `TestARemovalMeetsAStartAtEachStep` | `Undeploy`, `Remove` or `Close`'s work against a start at each of its steps | before the commit it withdraws the start and removes; after it, it waits, stops and removes, and a bare `Remove` is refused |
| `TestACallFindsTheAppRemovedBeforeItsSinkLetsGo`, `TestACallBehindARemovalDoesNotWaitForItsSink` (I25, F5) | a removal waits for a sink that ignores its context; a new call, and a `Drain` that waited for the turn before | both are told `ErrRemoved` before the sink lets go. The second test is needed: the first alone does not catch "the markers under the turn" |
| `TestASourcesRowThatWaitsForRoomAtTheStop` | a source's last row, with a context of its own, waits for room while a stop commits | delivered once there is room; behind a stop that gave up, a second stop refuses it and frees the source |
| `TestAnUndeployBeforeTheBarrierCutsNoOutput` (F18) | a shard holds the barrier's answer back; a `Drain` has given up; an `Undeploy` | the sinks keep their context until the output is out |
| `TestASendHeldOverARemovalIsToldOfIt` | a call held past the gate over a stop and a removal | `ErrRemoved` |
| `TestLifecycleCallsAtOnceAnswerAsTheModelDoes` | three to six goroutines of lifecycle calls, some with bounds that end, some from inside their own contexts; three senders; a held router in half the rounds, a `Close` that may give up in half; 400 rounds, seeded | some order of the calls explains every answer; the two sums of §9.3, row by row. It is not under virtual time |
| `TestNoSourceOpensBehindAStop` (root, I22) | a stop runs to its end between `Activate` and `openSources` | `Start` returns an error that wraps `cep.ErrStopped`; `Open` was never entered; no run is listed |
| `TestAnUndeployFreesACallThatWaitsAtAHungSink` (root) → `TestAnUndeployBesideAStopThatWaitsAtASink`, `TestASecondUndeployFreesOneThatWaitsAtAHungSink` | a `Stop`, an `Undeploy` or a `Close` waits at a sink without a deadline; an `Undeploy` | it removes the app and frees the first one |
| `TestASecondUndeployBehindOneThatWaitsForASource` (root, I28) | the second `Undeploy` comes while the first waits for a source; then the source returns and a `Write` hangs; or the second runs out of time before it has the turn | the second removes the app, the first returns `cep.ErrUndeployed`; or nothing is given up. The first case is red on `main` |
| `TestCloseWaitsForTheFlushThatAStopGaveUpOn` (root) | a `Stop` ran out of time at a sink; a `Close` with time | the output is delivered |
| `TestAStopWithdrawsAStartBehindAHeldRouter` (root, **not in the trial**) | as `TestAStopBeatsAStartThatTheRouterHasNotTaken`, through the facade | a second `Start`: `errors.Is` `cep.ErrStarting`; the withdrawn one: `errors.Is` `cep.ErrStopped` |

One test of the trial is **not** built: `TestWithdrawnStartsKeepTheirPlacesInTheIntake`. It pins a cost (F16, §15) and
no promise, and L5 may end that cost.

L0's two tests stay as they are and now guard the turn. Kept and named: `TestRunAfterTheRunsAreListedIsRefused`,
`TestRunRacingDrainIsListedOrRefused` (the gap until L4b), `TestADrainWithAnEndedContextStillReportsTheRuns`
(`drain_runs_internal_test.go:296`), `TestUndeployAfterACancelledStopWaitsForTheHeldOutput` (root
`lifecycle_test.go:776`), `TestRetriedDrainWaitsForTheSameFlush` (`drain_test.go:174`, tightened as the plan says),
`TestStopClosesSourcesBeforeTheDrain` (root `lifecycle_test.go:233`), which gets one change: it stores the refused
`Emit`'s error in an `atomic.Value`, which panics on nil; with a pointer to the error the plant for `recheck-P5` is
red at the assertion.

**Planted defects.** The nineteen retired entries and their successors are those of plan §6, with the tests renamed as
above. The successor of `recheck-P1` to `-P3` is caught by `TestACommittedStartGoesLiveAndAStopWaitsForIt`. New, each
tried on the trial's code but for those marked:

| The fault | Caught by |
|---|---|
| a stop does not withdraw a start | `TestAStopBeatsAStartThatTheRouterHasNotTaken` |
| a call with an ended context withdraws | `TestOnlyALiveCallWithdrawsAStart` |
| the router commits without the swap | `TestAStopBeatsAStartThatTheRouterHasNotTaken` |
| the start does not withdraw at its bound | `TestAStartsBoundWithdrawsItsActivation` |
| a start that its bound ended stops the app | the same test |
| the start takes its bound's end without winning the swap | `TestACommittedStartGoesLiveAndAStopWaitsForIt` |
| the start does not see the runtime's stop | `TestClosesAbortEndsAStartAtEachWait` |
| `startAppGoroutines` does not look at the runtime's stop | `TestActivateAfterCloseGaveUpIsErrClosed` (`close_gate_internal_test.go:358`) |
| a cancelled start leaves the app deployed | `TestAStartsAnswerIsDecidedByItsWord` |
| a second start waits for the turn | `TestAStopBeatsAStartThatTheRouterHasNotTaken` |
| a start with an ended context goes on | `TestAStartWithAnEndedContextQueuesNothing` |
| a stop that won the withdrawal waits for the turn | `TestAStopThatWithdrewAStartNeedsNoTurn` |
| the turn is given back without a wake | `TestASecondUndeployBehindOneThatWaitsForASource` |
| a start asks its context for `Done` under the turn | `TestALifecycleCallFromACallsOwnContextReturns` |
| T5 before the quiet item is queued | `TestDrainOfAnActiveAppWithAnExpiredContextLeavesItActive` |
| a stop of a deployed app with an ended context makes T7 | `TestDrainOfAnInactiveAppWithAnExpiredContextLeavesItInactive` |
| a stop keeps the turn while it waits at the sinks | `TestAnUndeployFreesACallThatWaitsAtAHungSink` |
| a removal keeps the turn while it waits for the last markers | `TestACallBehindARemovalDoesNotWaitForItsSink` |
| the router removes an app whose barrier is not through | `TestAnUndeployBeforeTheBarrierCutsNoOutput` |
| the gate opens before the app's goroutines run | `TestACommittedStartGoesLiveAndAStopWaitsForIt` |
| `Run` does not look at `waited` | `TestRunAfterTheRunsAreListedIsRefused` |
| `openSources` opens a source without asking `Run` (not tried) | `TestNoSourceOpensBehindAStop` |
| a removal does not withdraw a start | `TestARemovalMeetsAStartAtEachStep` |
| `takeTurn` goes on without the turn | `TestACallBehindTheTurnKeepsItsDeadlineAndChangesNothing` |
| T5 wakes the calls that wait for room | `TestASourcesRowThatWaitsForRoomAtTheStop` |
| the second look says `ErrDrained` of a removed app | `TestASendHeldOverARemovalIsToldOfIt` |
| a stop that gave up at a sink ends the sinks' context | `TestUndeployAfterACancelledStopWaitsForTheHeldOutput` |
| a repeated stop does not wait for the first one's flush | `TestCloseWaitsForTheFlushThatAStopGaveUpOn`; and, once tightened, `TestRetriedDrainWaitsForTheSameFlush` |
| a waiter that lost the withdrawal looks again without waiting (not tried) | `TestAWaitingStopWithdrawsEveryStartThatGetsAheadOfIt`, its new row |
| a start runs inside the in-flight gate (not tried) | `TestACloseWithTimeLeftEndsAStartThatTheRouterHasNotTaken`, row 1 |
| `Close` does not withdraw the pending starts before it waits | the same test, the new row (red for this note: it is the trial as it stands) |
| `StartError` does not unwrap (not tried) | `TestAStopWithdrawsAStartBehindAHeldRouter` |

Not planted, since no test can force them: T7 as a store (§3); the plan's "publishes `starting` before it stores the
attempt" (there is one step now); "`bound.Err` asks the caller's context", which turns L0's tests red only at a ceiling
and is replaced by "a start asks its context for `Done` under the turn".

## 10. Corrections to plan §6: existing tests that turn red

Checked against the tests' text on `main`. What §6 says and this table does not name stands.

| Test | Job | Plan §6 | What is right |
|---|---|---|---|
| `TestEnqueueStampsEachItemThatArrives` (`requests_arrival_internal_test.go:383`) | L0 | not named | its `iAdd` row: the item brings its time |
| `TestBatchEndQueuesNoRefusedIDWhileTheAppDrains` (`boundary_batchid_internal_test.go:110`) | L1 | named for a field only | its assertion turns: nothing queued, each counted |
| `TestAFailedSecondDrainKeepsADrainedAppRefusingSend` (`internal/runtime/drain_test.go:365`) | L1 | successor 1 | **2** |
| `TestAWaitingEventKeepsTheTimeItWasHandedInAt` (`requests_arrival_internal_test.go:299`) | L2 | not named | the witness frame is `offer` |
| `TestEveryStopKeepsItsOwnDeadline` (`drain_runs_internal_test.go:56`) | L3a | not named | the two rows `Close` behind `Drain`: the first ends with `ErrClosed` |
| the same | L34 | not named | the four rows `Drain` and `Remove`: a bare `Remove` waits for the turn (F17) where the router refused it at once. Only the package's tests call it so |
| `TestADrainThatCannotQueueLeavesItsTurnToTheNext` (`:176`) | L34 | "passes unchanged" | **wrong:** its `Send` would wait in the full intake to its ceiling. It asserts that the phase is active instead (§8.3) |
| `TestCloseBesideARemovalOfTheSameApp` (`shutdown_internal_test.go:76`) | L34 | not named | `Close` waits for the turn where it queued a second removal: the witness frame is `takeTurn` |
| `TestActivateRacingRemoveOfAnInactiveAppEitherWinsOrIsErrRemoved` (`internal/runtime/lifecycle_races_test.go:50`) | L34 | not named | the start may also say `ErrDrained`, when the removal withdrew it |
| `TestStopUndeployAndCloseKeepTheirDeadlineBehindAnotherStop` (root `lifecycle_test.go:989`) | L34 | witness `Undeploy` | the witness of its `Undeploy` row is `takeTurn`; the other two stay |
| the frame list of `lifecycle_deadlines_internal_test.go:25` | L2, L3a, L34 | "moves with the renames" | at the end: `await`, `collectRuns`, `enqueue`, `requestCommitted`, `takeTurn`, `settle` |

Only names or fields change in `TestRunAfterTheRunsAreListedIsRefused`, in the two router tests that set `a.started`
(their item needs an `attempt` now) and wherever a phase constant is stored.

## 11. The plan's open points, each with its answer

### 11.1 I20 to I28 (plan §14)

| # | Answer | Built in | Test |
|---|---|---|---|
| I20 | `settle` is the last step before the barrier on both ways: in L2 both branches of `stopRuns`, in L34 `runBarrier`, the one way there is | L2, L34 | `TestARepeatedStopWaitsForTheCallInside` |
| I21 | P9 holds, and wider than it was asked: for every lifecycle call and for the in-flight gate. `bound` is taken before, `answer` is asked after | L0, L34 | §9.1's two |
| I22 | `Start` is cut after the activation so that a stop can be put there; `Run` refuses, no source opens. D4 and T3 read "nil once `Run` has taken the runs". The other order is only raced: `TestRunRacingDrainIsListedOrRefused` | L34 | `TestNoSourceOpensBehindAStop` |
| I23 | nil is never returned after the runtime has stopped, whatever the order. **"Queues nothing" holds for a call at its look;** in the instant between the look and the send an item can be queued that nobody reads, and its caller is told `ErrClosed` | L2 | `TestTheAbortReachesACallInside`, the two tests of an abort that overtakes |
| I24 | both forms end with L2 | L2 | R's sixth test; `TestTheAbortReachesACallInside` |
| I25 | the publication and the cancellation are under the turn, the last markers are not. A call that **waited** must be tested too, not only a new one | L34 | `TestACallBehindARemovalDoesNotWaitForItsSink` and its neighbour |
| I26 | §3.1's table; `take` returns the same channel for a committed start, so a waiter is parked; T7 goes to no router, so its order against the router is no question; each start that waits has its own item in the intake | L34 | `TestAStartsAnswerIsDecidedByItsWord`, `TestAWaitingStopWithdrawsEveryStartThatGetsAheadOfIt` |
| I27 | the token is gone; the sender stays held until both stops are seen in `settle`; each sender is joined before its result is read | L2 | `TestAStopCutOffInTheSettleStepSettlesAgain`, `TestASenderWaitingForRoomIsWokenByTheSeal` |
| I28 | follows from who has the turn in `Undeploy`'s three calls | L34 | `TestASecondUndeployBehindOneThatWaitsForASource` |

### 11.2 Plan §13, without part 2's points

| Point | Answer |
|---|---|
| the padding's size | 128 bytes on each side; 1 ns of 105 for the padded swap (the spike) |
| the router's three refusals | none is reachable while every start has the turn: an activated app is live or stopping, a removed one `removed`, and `tryStart` refuses both. They stay as guards, and T4 is right for each: `StartError{"commit", …}` |
| the phase after a last step that the abort refused | `stopped` (T4) |
| a plant in a test file | L1 tries the first one, as planned |
| a plant that no test forces | gone with its two statements (§9.5) |
| a plant that is red at a ceiling only | P4's spin: two calls of `take` on a committed start (§9.5) |
| L34's seams and frames | `commitHold` and `launchHold`; the frames are §4's functions, and §10's last row |
| `ErrStarting` at once in the gap before T1 | there is no gap: the turn and the start are one step |
| `admitHold` and `countHold` | one seam, `inputHold` (§8.2); no `countHold` |
| `TestAStopCalledFromASendsContextReturns`, `TestAStopCalledFromACancelledSendsContextReturns` | the first is R's, red on `main`; the second ran in the trial, in `internal/runtime` |
| the sizes | §1.2 |
| the stop record as the witness | the trial changed `fcAwaitDrainRan` so and ran `conformance/scenario` 15 times at 1 and 4 CPUs; with the old signal the package also stayed green in three runs, so L1 must show the witness's own test red |
| the two tests of owner decision 5 | both are green on the trial, and their plants were tried for this note. "A stop that gave up at a sink ends the sinks' context": red in `TestUndeployAfterACancelledStopWaitsForTheHeldOutput` ("delivered 0 outputs; want 1"). "A repeated stop does not wait for the first one's flush": red in `TestCloseWaitsForTheFlushThatAStopGaveUpOn`; `TestRetriedDrainWaitsForTheSameFlush` passes with it by a race until it is tightened, as the plan says |
| a second `Undeploy` at a hung sink | `TestAnUndeployFreesACallThatWaitsAtAHungSink`, green on the trial |
| the calls of `Run` in tests | they stay through this part |
| `testing/synctest` with the runtime's goroutines | works: the trial's forced tests and five files of the red tests use it |
| `G2-92`, `G2-108`, `G10-1-revert`, `PR3Q-5` | not read further. L34 re-anchors what moves, as the plan says |
| the plants in the wait for the runs | none (§9.4) |
| the code graph | §13 |
| `TestStopClosesSourcesBeforeTheDrain` for `recheck-P5`'s successor | it catches it, tried for this note, but by a panic in the test's own source (`atomic.Value` takes no nil); §9.5 says the change |
| the stale token | gone |

One thing for D4's text: a start that was withdrawn and is not back yet is still a start. A second `Start` in that
moment is told `ErrStarting` although the app will be stopped (F15).

## 12. What is measured for rule 13a, declared before the run

**Workloads,** each at 1 and at 4 CPUs: `BenchmarkSendPathParallel`, `BenchmarkSendPayloadPathParallel`,
`BenchmarkBatchEndPath`, `BenchmarkSendPathWaitingForRoom`, `BenchmarkSendPath` with its `ticking` row,
`BenchmarkSendPayloadPath`, `BenchmarkTableWritePath`, all on `main` today, and **`BenchmarkSendCallerSide`**, which
L2's first commit brings: `Send` from the gate to the intake with no router behind it, by one sender (`alone`) and by
as many as there are processors (`parallel`). It is the spike's `SpikeCallerSide`, under a name of its own. It is the
only workload that shows what the count costs.

**What is compared.** L2 against `main` with that benchmark file laid in; L2 against `3ad6742c9` of the spike, which
tries the send before it waits and counts nothing; that branch stands on `9560121e6`, so `main`'s benchmark files are
laid in. The second is needed: trying first saves about 44 of 105 ns, which hides what the count costs. L34 against
L2. At the end `main` before L1 against `main` after L34.

**How.** Alternating pairs, the order of the two binaries changed at every round, on a machine with nothing else
running; at least 10 rounds; every sample is kept and goes into the record. Two controls in the same run: a copy of
the first binary, and a binary with a known slowdown of about 5 % in `Send`. **A workload whose controls cannot tell
these two apart is inconclusive,** and is run again on a quieter machine; "no difference seen" in the noise clears
nothing. A row at 5 % or more beyond the controls is run once more, separately, before it counts.

**The noise seen so far** (a binary against itself, 95 % of the differences within):

| | `SendPathParallel` /1 | /4 | `SendPayloadPathParallel` /1 | /4 | `BatchEndPath` | `…WaitingForRoom` | `SendPath/shards=1/ticking` |
|---|---|---|---|---|---|---|---|
| 1 CPU | 2.4 % | 7.8 % | 3.2 % | 2.0 % | 2.3 % | 6.7 % | 4.5 % |
| 4 CPUs, load 5 to 9 | 11.7 % | 13.6 % | 16.1 % | 21.2 % | 5.1 % | 12.0 % | 15.8 % |

So at 4 CPUs 5 % cannot be told on that machine as it was; L2 needs a quiet one.

**What is expected.** The caller's side alone, in ns:

| `SpikeCallerSide` | CPUs | `main` | the spike | the trial | the trial, the item by pointer |
|---|---|---|---|---|---|
| `alone` | 1 | 104.8 | 65.9 | 79.0 | 74.1 |
| `alone` | 4 | 104.2 | 65.9 | 78.8 | 73.9 |
| `parallel` | 1 | 104.6 | 65.8 | 78.6 | 74.0 |
| `parallel` | 4 | 172.2 | 181.4 | 195.1 | 186.4 |
| `BatchEndPath`, with the router | 1 | 138.4 | 105.8 | 115.0 | 109.6 |
| `BatchEndPath`, with the router | 4 | 247.9 | 204.8 | 201.1 | 196.8 |

With a router behind it every path was faster than `main` or inside the noise. **One row is expected to be slower:**
four senders side by side with no router, `parallel` at 4 CPUs: 5 % (the spike), 8 % (the trial, the item by pointer),
13 % (the trial as it stands). They write one word, and no router's work lies between their writes.

**How rule 13a judges.**

- A path **with a router behind it** that is 5 % slower, confirmed: L2 stops, the function stays as it is on `main`, and
  the owner decides from the options (the plan's D2: a few slots per app, or a lock) with their numbers.
- **`SendCallerSide/parallel` at 4 CPUs is a part of a path.** No program can send without a router, and behind one
  (about 1,100 ns an event) the difference is not to be seen. So this row does not stop L2 by itself: its number, with
  the sentence above, goes into the pull request and to the owner before the merge. Above 13 %, the most seen so far, L2
  looks for the cause before it goes on. **The reviewers should say whether they agree with this reading:** the rule's
  words are "a function or path", and `Send` by itself is a function.
- `SendCallerSide/alone` must not be slower than `main` at all; it is expected 25 to 35 % faster.

## 13. The risk of each change

From the code graph (repository `cep`), without tests. **Its index is of `080412b3c` (2026-12-27), older than
`main`:** 49 files of these packages have changed since. So the callers were confirmed by a text search on `main` at
`1220fc764`. **No function is HIGH or CRITICAL.** "UNKNOWN" means that the graph resolved no caller, which is no
all-clear; the callers given are those of the text search.

| Function | Job | Risk | Callers |
|---|---|---|---|
| `Add` (`lifecycle.go:47`) | L0 | UNKNOWN | `deploy.go:108` |
| `Activate` (`lifecycle.go:86`) | L0, L34 | UNKNOWN | `apphandle.go` `Start` |
| `awaitRuns` (`drain.go:179`) | L0, L2, L3a, L34 | LOW | `Drain` |
| `enqueue` (`requests.go:60`) | L0 | **MEDIUM**, 10 direct | every request to the router |
| `gate` (`requests.go:35`) | L1, L34 | **MEDIUM**, 5 direct | `Send`, `SendPayload`, `BatchEnd`, `TableWrite`, `Run` |
| `Send` (`boundary.go:166`) | L1, L2 | UNKNOWN | `input.go:46`, behind it every program and every source's `Emit` |
| `SendPayload` (`boundary.go:109`) | L1, L2 | UNKNOWN | none in production; the tests of `internal/runtime` and `internal/playback` |
| `BatchEnd` (`lifecycle.go:188`) | L1, L2 | UNKNOWN | `input.go:53` |
| `TableWrite` (`requests.go:139`) | L2 | UNKNOWN | `table.go:71`, `:80` |
| `inputApp` (`router_intake.go:37`) | L1 | LOW | three of the router's |
| `stopRuntime` (`shutdown.go:151`) | L2 | LOW | `shutDown` |
| `Drain` (`drain.go:22`) | L34 | LOW | `closeApp`; the facade's `Stop` and `Undeploy` |
| `closeApp` (`shutdown.go:128`) | L34 | LOW | `closeApps` |
| `shutDown` (`shutdown.go:91`) | L34 | LOW | `Close` |
| `remove` (`shutdown.go:22`) | L34 | not in the index | `Remove`, `closeApp` |
| `startAppGoroutines` (`lifecycle.go:127`) | L34 | LOW | `Activate` |
| the router's `activate` (`router_lifecycle.go:93`) | L34 | LOW | the router's loop |
| the facade's `Start`, `Undeploy` (`apphandle.go:46`, `:86`) | L34 | UNKNOWN | public: programs, and every test through the facade |

The graph's low numbers say who calls, not how many interleavings meet there. Each job repeats the analysis on a fresh
index before it edits, as the repository's rules ask.

## 14. What this part promises and does not

One lifecycle call of an app changes its state at a time; the calls themselves overlap, as plan D5 says: waits at a sink
run without the turn. A caller that ran out of time may have changed something: a `Stop` that gave up after its commit
leaves the app stopping, and the next one goes on from there.

## 15. What is not shown, and what stays as it is

- **The model test has no ticker, recorder, table write or hung sink.** Next: a recording and a ticker in each round,
  and a replay with the same outputs and without the refused rows.
- **A `Close` from a `Close`'s own context** waits for itself to its deadline, as on `main`: a later `Close` waits for
  the first, whoever calls it. *For a repair:* it is the one pair left. *Against:* `Close` would have to take its
  bound before its gate and be answered after the runtime's stop, while it compares and joins errors on the way
  (`shutdown.go:70-86`); the comment of §9.1 covers it. Not recommended for this part.
- **A derived context over a custom one** whose `Err` calls the lifecycle (§9.1).
- **No fairness of the turn** (§5).
- **Withdrawn starts keep their places** in the intake until the router passes them, so other apps' senders wait behind
  them (F16); L5's place outside the intake can end it.
- **The register of planted defects** was not touched by the trial: 47 entries stand in files that this part changes.
  It is the least certain part of L34's size.
- **Connector code under the turn** is S4.1b-4's to rule on (§5.3).
- **Speed at 4 CPUs on a quiet machine,** and on any machine but an arm64 Mac.
- **A goroutine of a caller's context that never returns** holds its own call, as today, and no other.

## 16. Where this note departs from the plan

| The plan | This note |
|---|---|
| four jobs, L34 with `bound` in it | five, L0 first (§1.2) |
| D5: T1, T2, T6; T7 queues a drain item; a lock with a subscription; `starting` stored | §1.1, §3 |
| D4: a `Close` with time left lets a queued start finish | the owner's second answer (§1.3) |
| D2, a: a word with a sealed bit, and a token in `idle` | the abort bit beside it, the phase in the same word from L34 on, `idle` closed once (§4.6, §8.1) |
| L2, step 4: the item is tried, then the runtime's stop is looked at | the look first, and `leave` has the last word (§4.6, I23) |
| `Undeploy` with one bound, and the turn up to twice | three calls, each with its own turn (§4.4) |
| `settle` under `awaitRuns` only | on every way to the barrier (I20) |
| the seams `admitHold`, `countHold`, `publishHold`, `withdrawHold` | `inputHold`, `commitHold`, `launchHold` (§8.2) |
| `TestADrainThatCannotQueueLeavesItsTurnToTheNext` passes unchanged | it changes (§8.3, §10) |
| the files of L2 and L34 | §9.3 and §9.5 name four more |
