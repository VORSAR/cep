# S1.1c-13's start-up rules — blind QA review

*The blind QA review of the Go move proof's start-up rules 1 and 2 (45acec58 and 5e619465, on `s1-1c-13/tools-2`), 2026-12-10, by a fresh reviewer; stopped early. Two re-reviews followed, the [first](s1-1c-13-start-up-rules-recheck-qa.md) and the [second](s1-1c-13-start-up-rules-recheck-2-qa.md). The rules merged, rewritten, in [#90](https://github.com/VORSAR/cep/pull/90). Each finding's end is in the [record](../sprints/s1-1c-13-record.md#findings).*

Both changes let through test-refactor commits that change a test's behaviour (false passes). I found six blocker classes; four were also shown on real `go test` runs. The coordinator stopped the work early, so this review is partial. The work copy is deleted.

"Tool" means the full `compareKindSides` / `renamePathVerdict` path, run on throwaway fixtures in a `git archive` copy. "Real run" means a separate stdlib-only Go module where the before and after layouts were run with `go test`. Toolchain: go1.27.4 (pinned).

## Findings

### RULES-1 — blocker (rule 1): writes through aliases are not seen
- **Where:** tools/astequal/startup.go:178-193 (`markShared`), :318-339 (`write`); startup_calls.go:198-210 (`builtin`).
- **Cause:** `markShared` marks a local as shared only when the left side is a bare name and the right side names a package variable or a shared local. Memory reached through a call result, a field or an array element is never marked, so a write through it counts as no effect.
- **Inputs:** TestA moves p→q and reads `shared[0]`; `shared` is copied; the builder stays in p. The tool accepted every variant:
  - `s := get(); s[0] = 99` (get returns the package slice)
  - `var h struct{ s []int }; h.s = shared; h.s[0] = 99`
  - `var a [1][]int; a[0] = shared; a[0][0] = 99`
  - `for _, r := range rows() { r[0] = 99 }`
  - `clear(get())`
  - the same write inside a test-file helper the builder calls
- **Control:** the direct `shared[0] = 99` is reported as a write.
- **Real run (call-result case):** before passes; after fails with `[1 2 3]`.
- **Fix:**
  - Treat a reference-holding local as shared unless the walk proves it fresh (made with make, new, or a composite literal with no shared parts).
  - Mark the root name of a field or index target in `markShared`.
  - Treat a call result passed first to append/copy/clear/delete as shared.

### RULES-2 — blocker (rules 1 and 2): mutual recursion caches a wrong result
- **Where:** startup.go:88-107, the empty placeholder at line 92.
- **Cause:** when f is read first, f calls g and g calls f. g is then read against f's empty placeholder and cached as `{}` for good.
- **Input:** `var count int`; `f(n)` does `count++; return count` when n is 0 and otherwise calls `g(n-1)`; `g(n)` calls `f(n)`; `var first = f(1)`.
- **Rule 1 (tool):** a `var later = g(1)` left behind is accepted. The control `later = f(1)` is reported.
- **Rule 2 (tool):** a reshape that moves `var c = g(1)` after `var d = f(1)` exits 0. The control exits 2.
- **Real run (rule 2):** before passes; after fails with `3 2` (c and d swap values).
- **Fix:** never cache a result that depended on an unfinished placeholder (group mutually recursive functions, or re-read until nothing changes).

### RULES-3 — blocker (rule 2): a call through an interface reads a variable without a Go init dependency
- **Where:** order.go:75-90, kinds.go:370-390.
- **Cause:** a method called through an interface creates no init dependency. A reader that stays in the order can see the order-free variable before or after it is set.
- **Input (reshape):** before, `var x = strings.Repeat("ab", 2)`; `impl.get()` returns x; `var g getter = impl{}`; `var y = g.get()`. After, x moves to z_test.go.
- **Tool:** exit 0.
- **Real run:** before passes; after fails with `y = ""`.
- **Note:** a constant x such as `int64(5)` is set before start-up runs, so it shows no run-time change. The proof cannot tell the two apart.
- **Fix:** skip the relaxation in a unit that has any dynamic call (an interface method or a function value) in an initialiser, or keep the free variables' order relative to those entries.

### RULES-4 — blocker (rule 1): Format and time.Date fix the process time zone at start-up
- **Where:** startup.go:33 and :40-42; startup_calls.go:105-106.
- **Cause:** processReads is only a read, which rule 1 ignores, and time.Date is not in it. The first use of time.Local loads TZ once and never reloads it (time/zoneinfo.go:89-96); `os.Setenv("TZ")` does not reset it.
- **Input:** `var stamp = time.UnixMilli(0).Format("15")` stays behind. TestA does `os.Setenv("TZ","Asia/Tokyo")` and expects `"00"`.
- **Tool:** accepted. `time.Date(..., time.Local)` is also accepted.
- **Real run with TZ=UTC:** before passes; after fails with `09`.
- **Fix:** make loading the process time zone an effect for rule 1, and add time.Date (or any use of time.Local) to processReads.

### RULES-5 — blocker (rule 1): range-over-func is not followed
- **Where:** startup.go:249-267. Only call expressions are followed, so `range X` over a function never reads X's body.
- **Input:** `func seq(yield func(int) bool) { shared[0] = 99 }` with `var builder = func() int { for range seq {}; return 1 }()`.
- **Tool:** accepted. The variable form `var it = func(yield ...) {...}` is also accepted.
- **Real run:** none.
- **Fix:** judge a `range` over a function as a call of that function.

### RULES-6 — blocker (rule 1), probably older than these commits: a flag spec with an effectful value is never judged
- **Where:** testmoves_startup.go:99-102 with harness_users.go:64-76.
- **Input:** `var n, setErr = flag.Int("n", 1, "usage"), os.Setenv("X", "1")` stays behind.
- **Tool:** accepted.
- **Not checked:** whether the parent commit also accepted it; I only read the code.
- **Fix:** judge every value of the spec except the flag call, or refuse a spec that mixes a flag call with other values.

### RULES-7 — later (rule 2): two panicking order-free variables can be swapped
- **Tool:** exit 0 for `strings.Repeat("a", -1)` swapped with `strings.Repeat("b", -2)`.
- **Effect:** only the panic message changes; every test fails either way. Worth a line in the design note.

### RULES-8 — later (pure list)
- **Read only:** every entry on the list has no effect except Format and time.Date (RULES-4).
- **regexp.MustCompile's panic at start-up is acceptable:** its input is constant or a pure read, so the panic always happens or never does, and the commit before the move is already red. Rare exceptions: a pattern built with filepath.Join that panics only on Windows, or one built from a time-zone-dependent Format.
- **Rare, rule 2:** `fmt.Sprintf` of a pointer prints a heap address, which depends on allocation order.
- **Over-strict, not a false pass:** reading time.UTC or time.Local counts as a read, so `time.Date(..., time.UTC)` is never order-free.

## Not reached
- **Hook case:** a function variable reassigned by a compared builder. The fixture was refused for an unrelated reason ("has no use left in p"), so this is not concluded.
- **Range-over-func under rule 2:** the fixture did not compile.
- **Range over a method value** (`range obj.All`).
- **Real runs** of RULES-1's other variants and of RULES-2 under rule 1.
- **Arriving-variables rule (ac90bdba):** read only, and I found no new hole. If a variable is order-free on one side only, the two orders differ in length and are refused. Arriving variables are compared only with each other, without the order-free exemption.
- **GitNexus and the memory bank:** I did not check the index freshness or search the memory bank.

## Verdicts
- **45acec58:** not acceptable. Rule 1's effect check has false passes (RULES-1, 2, 4, 5), and RULES-6 is still open.
- **5e619465:** not acceptable. Rule 2 has false passes through interface calls (RULES-3) and the recursion cache (RULES-2).
