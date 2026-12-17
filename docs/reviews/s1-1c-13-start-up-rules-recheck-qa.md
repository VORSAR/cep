# S1.1c-13's start-up rules — blind QA re-review

*The blind re-review of the Go move proof's start-up rules 1 to 3 after the fixes for their [first review](s1-1c-13-start-up-rules-qa.md), at 4877321944f99c0b2197fa40db34d49904bef0e4 on `s1-1c-13/tools-2`, 2026-12-13, by a fresh reviewer. The [second re-review](s1-1c-13-start-up-rules-recheck-2-qa.md) followed. Each finding's end is in the [record](../sprints/s1-1c-13-record.md#findings).*

I found 7 new blocker classes (false passes) and 1 should-fix (over-refusal). Each blocker was confirmed with `go test` on both layouts.

Of the earlier review's classes, RULES-1 to RULES-5 are closed. RULES-6 is closed for its own repro, but a variant is still open (RR-7). RULES-7 still passes; the code now documents it as accepted.

## Setup
- **Tool:** built from a `git archive` copy of origin/s1-1c-13/tools-2 with the pinned go1.27.4.
- **Fixtures:** each case is a throwaway git repo with a before commit and an after commit.
  - Module: `module example.com/m` / `go 1.27`.
  - Production files: `p/p.go` = `package p` and `q/q.go` = `package q`, unless a case says otherwise.
  - Map: at `docs/sprints/s1-1c-13-renames/TG-1.json`.
  - Command: `astequal -renames <map> <before> <after>`.
- **Real runs:** `go test -count=1 -v ./...` on both layouts, with TZ=UTC.
- **Map form:** unless a case gives its own, the map is
  `{"schema": 2, "commit": "test(q): TestA moves to q", "moves": [{"from": "p", "to": "q", "decls": ["p/p.TestA"], "qualifiers": {}, "copies": [...]}]}`
- **Clean-up:** all scratch directories are deleted.

## Findings

### RR-1: blocker (rule 1). A range over a channel receives from it, but the tool does not count that as an effect
- **Where:**
  - startup.go:325-326: `node` sends a RangeStmt only to `rangeOverFunc`.
  - startup.go:338-344: `rangeOverFunc` handles only function operands.
  - startup.go:346-357: `concurrencyEffect` handles go, send and select, but not a range over a channel.
  - startup_stores.go:82-83: a channel range is modelled for aliasing only.
- **The gap:** `<-ch` is an effect (unary ARROW), but `for v := range ch` is not. A builder left behind can drain a channel the moved test reads.
- **Repro, before:**
  - p/a_test.go:
    ```go
    package p
    import "testing"
    var ch = func() chan int { c := make(chan int, 1); c <- 1; return c }()
    func TestA(t *testing.T) { select { case v := <-ch: t.Fatalf("got %d", v); default: } }
    ```
  - p/b_test.go:
    ```go
    package p
    import "testing"
    var first = func() int { for v := range ch { return v }; return 0 }()
    func TestB(t *testing.T) { _ = first }
    ```
- **Repro, after:**
  - p/a_test.go: only the `var ch` line.
  - p/b_test.go: unchanged.
  - q/a_test.go: `package q` with `var ch` and TestA.
  - Map copies: `[{"from": "p/p.ch", "to": "q/q.ch"}]`.
- **Tool:** exit 0, `astequal: 1 declarations moved, 1 copied, 1 tests; harness, rows and paths equal`.
- **go test:** before, TestA and TestB pass. After, q's TestA fails with `a_test.go:10: got 1`.
- **Control:** with `v := <-ch` in place of the range, the tool exits 1: `... its start-up receives from a channel`.
- **Fix:** make a range over a channel-typed operand the effect "receives from a channel".

### RR-2: blocker (rule 1). A call through a test-file function variable is judged by its first literal, even when start-up reassigns the variable
- **Where:**
  - startup_calls.go:63-67: `named`, the `*types.Var` case.
  - startup_calls.go:219-236: `testFileLiteral` always returns the declaration's initial FuncLit.
- **The gap:** an earlier initialiser can store a new closure in the variable. The builder then runs that closure, which the judge never reads.
- **Repro, before:**
  - p/hook_test.go and q/hook_test.go are identical, except for the package clause, and the commit leaves both unchanged:
    ```go
    package p
    import "os"
    var hook = func() int { return 0 }
    var installed = setHook()
    func setHook() int { hook = func() int { os.Setenv("CEP_X", "1"); return 1 }; return 0 }
    ```
  - p/z_test.go stays:
    ```go
    package p
    import "testing"
    var data = hook()
    func TestB(t *testing.T) { _ = data }
    ```
  - q/q_test.go: `func TestQ(t *testing.T) {}`.
  - p/a_test.go:
    ```go
    package p
    import ("os"; "testing")
    func TestA(t *testing.T) { if os.Getenv("CEP_X") != "1" { t.Fatal("CEP_X unset") } }
    ```
- **Repro, after:** TestA is in q/a_test.go, with no copies.
- **Tool:** exit 0, `astequal: 1 declarations moved, 0 copied, 1 tests; harness, rows and paths equal`.
- **go test:** before, all tests pass. After, q's TestA fails with `CEP_X unset`.
- **Likelihood:** rare. The destination must hold the same setter, because check 1 compares the effectful setter.
- **Fix:** follow the literal only when nothing in the package's test files ever assigns the variable or takes its address. Otherwise treat the call as unfollowed.

### RR-3: blocker (rule 3). An arriving variable's own value depends on where it lands relative to the staying initialisers that write what it reads
- **Where:**
  - testmoves_order.go:108-112: the doc comment says "a moved variable with no effect may initialise anywhere".
  - testmoves_order.go:149-152: `firstStayingAfter` returns early for an effect-free start-up.
  - Pinned by testmoves_order_test.go:276, `TestEffectFreeArrivalBeforeAStayingVarIsEqual`.
- **Shared repro shape:**
  - p and q each hold, unchanged by the commit:
    ```go
    var s = 1
    var w = setS()
    func setS() int { s = 2; return 0 }
    ```
    In p this is in s_test.go. In q it is in zz_test.go (c3) or 0_test.go (c3b).
  - q also has `TestQ`.
  - Map: `"decls": ["p/p.TestA", "p/p.m"], "copies": [{"from": "p/p.s", "to": "q/q.s"}]`. q already holds s, so the copy is not an arrival.
- **(a) The coordinator's exemption (c3):**
  - Before, p/z_test.go: `var m = s * 10` and TestA wants `m == 20`. The order is s, w, m.
  - After, q/z_test.go holds the same. The order is s, m, w.
  - **Tool:** exit 0, `2 declarations moved, 1 copied, 1 tests; harness, rows and paths equal`.
  - **go test:** before passes. After fails with `m = 10`.
- **(b) The owner's rule (3) as written is not enough either (c3b):**
  - Before, p/a_test.go: `var m = s * 10` and TestA wants `m == 10`. The order is s, m, w.
  - After, q/a_test.go: m is placed after every staying variable, so rule 3 is met. The order is s, w, m.
  - **Tool:** exit 0.
  - **go test:** before passes. After fails with `m = 20`.
- **Why:** rule 3 keeps the staying variables' values. Nothing keeps the arriving variable's own value, which depends on which writers run before it.
- **Recommendation (an owner question, decisions.md 2026-12-10 "later answers" (3)):**
  - Exempt only order-free arrivals (`startup.orderFree`: no effect and no read).
  - Refuse an arrival that reads a package-level variable which any initialiser of either binary writes at start-up.
  - Or require the same set of such writers before the arrival on both sides, as `relaxedOrder` does for dispatched entries.

### RR-4: blocker (rule 1; unlikely in practice). A pointer passed through `uintptr` loses its sharing
- **Where:**
  - startup_reach.go:58-60: `valueReach` treats a type with no references as unshared.
  - startup_reach.go:228-229: `uintptr` is such a type.
  - startup_reach.go:186-191: a conversion takes its operand's reach.
- **Repro:** the rule-1 template.
  - p/a_test.go before: `var shared = []int{1, 2, 3}` and TestA wants `shared[0] == 99`.
  - After: `shared` is copied to q.
  - p/z_test.go stays:
    ```go
    var data = func() int { s := shared; u := uintptr(unsafe.Pointer(&s[0])); p := (*int)(unsafe.Pointer(u)); *p = 99; return 0 }()
    func TestB(t *testing.T) { _, _ = data, shared }
    ```
- **Tool:** exit 0.
- **go test:** before passes. After fails with `a_test.go:9: [1 2 3]`. The vet checks that `go test` runs do not flag it.
- **Fix:** treat a conversion to `unsafe.Pointer` from a non-pointer as shared from 1. Or simpler: make any use of package unsafe in a start-up an effect.

### RR-5: blocker (new class: imported packages' start-up). A moved test's imports bring a package's init effects into the destination binary, and take them out of the source
- **Where:** nothing checks this. testmoves_harness.go:68-98 compares only TestMain, init, blank variables, helpers and flags. The moved file's import set and the init effects of the packages it imports are not judged.
- **Repro, both commits:**
  - a/a.go:
    ```go
    package a
    import "os"
    func init() { os.Setenv("CEP_MODE", "x") }
    func F() int { return 1 }
    ```
  - q/q.go:
    ```go
    package q
    import "os"
    var Mode = os.Getenv("CEP_MODE")
    ```
  - q/q_test.go (package q_test): `TestQ` wants `q.Mode == ""`.
- **Before:** p/a_test.go (package p_test) imports example.com/m/a, and TestA calls `a.F()`.
- **After:** that test is in q/a_test.go (package q_test). Map decls: `["p/p_test.TestA"]`.
- **Tool:** exit 0.
- **go test:** before, every test passes. After, TestQ fails with `q_test.go:11: x`. Package a is now initialised before q (import-path order).
- **Fix options (owner):**
  - Refuse a move whose moved files add an import to the destination binary (or remove one from the source binary) when that package, or anything it imports, has an init function or an effectful package-level initialiser.
  - Or compare the set of packages each binary imports, before and after.

### RR-6: blocker (rule 3 scope). Moving a variable with a start-up effect changes the source's and the destination's staying tests
- **Where:**
  - testmoves_order.go:108-138: rule 3 protects staying variables' values only.
  - testmoves_harness.go:169-172: check 3 leaves every moved or copied key out of `helpers`.
  - harness_users.go:63-76: an effectful variable that calls no test-file function is not a harness root at all.
  - Check 1 compares only from-before with to-after.
- **Destination case (c5):**
  - Before: p/a_test.go has `var setErr = os.Setenv("CEP_Y", "1")`, and TestA wants `setErr == nil`. q/q_test.go has TestQ, which wants `os.Getenv("CEP_Y") == ""`.
  - After: setErr and TestA move to q/a_test.go. Map decls: `["p/p.TestA", "p/p.setErr"]`.
  - **Tool:** exit 0, `2 declarations moved, 0 copied, 1 tests`.
  - **go test:** before passes. After, TestQ fails with `q_test.go:10: 1`.
- **Source case (c5d):**
  - The same move, with p keeping TestB in p/b_test.go. TestB wants CEP_Y == "1".
  - **Tool:** exit 0.
  - **go test:** before passes. After, p's TestB fails with `CEP_Y unset`.
- **Recommendation (owner):** a variable with a start-up effect moves only when no test stays in the source binary and no test is already in the destination binary. Otherwise refuse, naming the effect, as check 1 does.

### RR-7: blocker (rule 1; RULES-6 variant). A flag call's own arguments are never judged
- **Where:**
  - testmoves_startup.go:107 and :113: `builderParts` drops a flag call whole.
  - harness.go:98-101: records the flag's text.
  - Check 2 compares only moved flags (testmoves_harness.go:90-96).
- **Repro:**
  - p/z_test.go stays in both commits:
    ```go
    var n = flag.Bool("cepz", os.Setenv("CEP_Z", "1") == nil, "usage")
    func TestB(t *testing.T) { _ = n }
    ```
  - TestA wants `os.Getenv("CEP_Z") == "1"`. It moves to q with no copies.
- **Tool:** exit 0.
- **go test:** before passes. After, TestA fails with `CEP_Z unset`.
- **Fix:** judge a flag call's arguments as start-up values with `j.exprs(info, call.Args...)`.

### RR-8: should-fix (rule 1 and rule 2). Fresh memory handed to a test-file helper or a pointer-receiver method counts as a shared write
- **Where:**
  - startup.go:152: `ownStartupOf` reads every function alone with its receiver and parameters shared.
  - startup.go:186-192: `shareFields`.
- **Repros:** each is refused, exit 1, although the builder touches only memory it made.
  - o1: `func fill(m map[string]int) { m["a"] = 1 }` with `var data = func() map[string]int { m := map[string]int{}; fill(m); return m }()` gives `its start-up writes through m`.
  - o2: `func (b *tb) add(n int) *tb { b.rows = append(b.rows, n); return b }` with `var data = (&tb{}).add(1).add(2).rows` gives `its start-up calls append on b`.
  - o4: `func (p *pt) scale(k int) { p.x *= k; p.y *= k }` with `var data = func() pt { p := pt{1, 2}; p.scale(2); return p }()` gives `its start-up writes through p`. The name is the method's receiver, not the builder's local, which is misleading.
- **Control:** a helper that makes its own slice is accepted (o3, exit 0).
- **Impact:** builder-with-helper is an ordinary data-building style. A builder written this way cannot stay behind, and under rule 2 it is never order-free.
- **Fix:** judge a call's effect per call site. A write through a parameter is an effect only when the argument is not fresh at the caller. That means function summaries keyed by which parameters are written.

## RULES-1 to RULES-8

| Class | Status | Evidence |
|---|---|---|
| RULES-1 (alias writes) | closed | All six earlier repros exit 1, each naming the write: `s := get(); s[0]=99`; struct field; array; range over rows(); `clear(get())`; a helper write. 20 more alias variants also exit 1: type switch, `p := &l; *p = shared`, embedding, closures, map, copy, append, generics, methods, array slices, channel round trip, range-assign, struct copy, if-init, an identity function returning its pointer parameter, method values, defer, swaps, loop-carried stores. The one exception is uintptr (RR-4). |
| RULES-2 (mutual-recursion cache) | closed | Rule-2 reshape (c moved after d): exit 2, "variable initialisation order differs"; go test after gives `3 2`. Rule-1 variant `var data = g(1)` left behind: exit 1, "writes example.com/m/p.count". The judge now takes the union over everything reached, with no placeholder (startup.go:111-136). |
| RULES-3 (interface dispatch) | closed | Reshape moving `x` after `y = g.get()`: exit 2, "variable initialisation order differs"; go test after gives `y = ""`. `relaxedOrder` keeps the dispatched free entries before each dynamic entry (kinds.go:397-413). |
| RULES-4 (time zone) | closed | `time.UnixMilli(0).Format("15")`, `time.Date(..., time.Local)`, `time.Time{}.Format`, `time.Time.Format(...)` (method expression) and `loc := time.Local` each exit 1, "loads the process time zone". `time.UnixMilli(0).UTC().Format` is correctly accepted. |
| RULES-5 (range over func) | closed | Function, function-variable and method-value (`range (obj{}).All`) forms exit 1, "writes example.com/m/p.shared". |
| RULES-6 (flag spec mixing an effect) | closed for its repro; variant open | `var data, setErr = flag.Int(...), os.Setenv(...)` exits 1, "calls os.Setenv". An effect inside the flag call's arguments still passes (RR-7). |
| RULES-7 (panicking order-free swap) | open, documented as accepted (later) | The reshape swap exits 0. Both layouts panic with "negative Repeat count". startup.go:61-64 records it as accepted. |
| RULES-8 (pure list) | addressed by documentation (later) | startup.go:11-24 now documents the Sprintf pointer case and the time.UTC strictness. Format and time.Date are judged by zone. Read only, apart from the UTC Format run. |

## What I ran and what I only read
- **Tool runs:** about 50 fixtures through the CLI: every RULES repro, about 30 new alias, time-zone and range variants, and 4 over-refusal probes.
- **go test runs on both layouts:** c1 (RR-1), c2 (RR-2), c3 and c3b (RR-3), n_unsafe2 (RR-4), c4 (RR-5), c5 and c5d (RR-6), c6 (RR-7), and r2, r3, r7 (RULES-2, 3, 7).
- **Read only:**
  - `methodReached` / the reference graph's coverage of method-to-variable paths, beyond the RULES-3 repro.
  - How mixed blank specs are handled (harness.go:93-97: they are compared as blank variables).
  - `arrivalOrderRefusals` across the two test packages.
  - Rule 2's soundness otherwise: I found no rule-2 false pass beyond judge misses that need a read, and a read already makes an entry not order-free.
- **GitNexus:** not used. Its index is of the main checkout, not this branch, so I read the branch's code from the archive copy.
- **The memory bank:** not available in this session.
