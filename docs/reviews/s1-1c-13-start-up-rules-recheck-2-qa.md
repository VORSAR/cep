# S1.1c-13's start-up rules — second blind QA re-review

*The second blind re-review of the Go move proof's start-up rules, on `s1-1c-13/tools-2` (11 commits after 53c7571d: the fixes for the [first re-review](s1-1c-13-start-up-rules-recheck-qa.md)), 2026-12-15, by a fresh reviewer. The owner then replaced the analysis by a rule ([2026-12-15](../sprints/decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), "Start-up effects ruled out"). Each finding's end is in the [record](../sprints/s1-1c-13-record.md#findings).*

## Summary
- The fixes close RR-1, RR-2, RR-4 and RR-7 completely. I rebuilt each earlier repro, plus 5 or 6 variants of each, and every one is refused.
- RR-3, RR-5 and RR-6 are closed for their own repros, but variants of each still pass.
- New findings:
  - 6 blocker classes (false passes). Each was confirmed with `go test` on both layouts: it passes before the commit and fails after.
  - 1 should-fix (over-refusal). It confirms the author's expectation and goes further.
- Two of the blockers (RR2-3, RR2-4) are gaps in the owner's 2026-12-13 rule (2) as worded, not bugs in how it was built. They need an owner question.

## Setup
- **Tool:** built from a `git archive` copy of origin/s1-1c-13/tools-2 with the pinned go1.27.5.
- **Fixtures:** each case is a throwaway git repo with a before commit and an after commit.
  - Module: `module example.com/m` / `go 1.27`.
  - Map: schema 2, at docs/sprints/s1-1c-13-renames/TG-1.json.
  - Command: `astequal -renames <map> <before> <after>`.
- **Real runs:** `go test -count=1 -v ./...` on both layouts, with TZ=UTC.
- **Default map:** `{"schema": 2, "commit": "test(q): TestA moves to q", "moves": [{"from": "p", "to": "q", "decls": [...], "qualifiers": {}, "copies": [...]}]}`.
- **Clean-up:** all scratch directories are deleted.

## Findings

### RR2-1: blocker (owner 2026-12-13 answer (1)). A writer is matched only by the exact name "writes <the variable read>", so a write through an alias is missed
- **Where:** testmoves_arrivals.go:51.
  - `strings.CutPrefix(e, "writes ")` must equal one of the arrival's reads.
  - A writer whose effect names an alias ("writes through p", "writes q.alias", "writes q.t") is not counted.
- **Shared shape:** the c3 shape from RR-3.
  - p/s_test.go and q/zz_test.go each hold s and its writer w, identical and unchanged by the commit.
  - `var m = <read of s>` and TestA (which wants m == 20) move from p/z_test.go to q/z_test.go.
  - The copy p/p.s -> q/q.s is listed; q already holds s.
  - Before, the order is s, w, m. After, it is s, m, w.
- **Cases:**
  - **w1:**
    ```go
    var s = 1
    var w = setS()
    func setS() int { p := &s; *p = 2; return 0 }
    ```
    m = s * 10.
  - **w7:**
    ```go
    var s = 1
    var alias = &s
    var w = func() int { *alias = 2; return 0 }()
    ```
    m = s * 10.
  - **w8:**
    ```go
    type cell struct{ v int }
    var s = &cell{1}
    var t = s
    var w = func() int { t.v = 2; return 0 }()
    ```
    m = s.v * 10. The copies also list cell.
- **Tool:** w1, w7 and w8 each exit 0, `2 declarations moved, 1 (w8: 2) copied, 1 tests; harness, rows and paths equal`.
- **go test:**
  - Before: TestA and TestQ pass.
  - After: q's TestA fails with `z_test.go:9: m = 10`.
- **Controls:** direct writes are refused (exit 2, "the arriving q.m reads a variable a start-up writes ...").
  - `s[0] = 2`
  - `s.f = 2`
  - `s["a"] = 2`
  - a pointer field written as `s.v = 2`
- **Fix (fail-safe):** count as a writer every step before the arrival whose effects are not all writes provably apart from what the arrival reads. Name matching cannot follow aliases.

### RR2-2: blocker (owner 2026-12-13 answer (1)). Writers that are not variable initialisers of the arrival's directory are never looked at
- **Where:**
  - testmoves_arrivals.go:36-58: `writersBefore` iterates `initPlaces`, which holds only variables.
  - testmoves_order.go:92-104: `initPlaces` is built from `types.Info.InitOrder`.
  - testmoves_arrivals.go:47: `wv.dir != bv.dir` skips every other package of the binary.
  - startup_calls.go:96: in the default (non-sourced) mode, a write behind a call of a production function is "calls q.set", not "writes ...".
- **The rule:** the owner's rule speaks of "a variable some start-up step writes". An init function, a production function and another package's start-up are all start-up steps.
- **Shared shape (n2):**
  - r/r.go: `package r; var X = 1`.
  - `var m = r.X * 10` and TestA (which wants m == 10) move from p/m_test.go (package p_test) to q/m_test.go (package q_test).
  - p keeps TestP, and q has TestQ.
  - Map decls: `["p/p_test.TestA", "p/p_test.m"]`, with no copies.
- **Cases:**
  - **n2-init:** q/q.go = `package q; import "example.com/m/r"; func init() { r.X = 2 }`.
  - **n2-namedvar:** q/q.go = `...; var Done = set(); func set() int { r.X = 2; return 0 }`. `var _ = set()` (n2-var) behaves the same.
  - **n3:** the writer is in another package. s/s.go = `package s; import "example.com/m/r"; func init() { r.X = 2 }`, and q/q.go = `package q; import _ "example.com/m/s"`. q's binary holds s on both sides and p's on neither, so the import check sees no change.
  - **n1:** the writer is an init function in an in-package test file. p and q each hold an identical export_test.go: `var S = 1; func init() { S = 2 }`.
    - Before, p/m_test.go (package p_test) has `var m = p.S * 10` and wants 20.
    - After, q/m_test.go (package q, in-package) has `var m = S * 10`.
    - Map decls: `["p/p_test.TestA", "p/p_test.m"]`, copies `[{"from": "p/p.S", "to": "q/q.S"}]`.
- **Tool:** all four exit 0, `2 declarations moved, 0 (n1: 1) copied, 1 tests; harness, rows and paths equal`.
- **go test:**
  - Before: everything passes.
  - After, n2-init, n2-namedvar and n3: q's TestA fails with `m_test.go:13: m = 20`.
  - After, n1: q's TestA fails with `m_test.go:11: m = 10`. q's init now runs after m.
- **Fix (fail-safe):** refuse a reading arrival unless the same start-up steps run before it on both sides. That means every package of the binary initialised before its package, the in-package init functions when it moves between a test package and its package under test, and the production initialisers. Or treat any unfollowed effect before it as a writer.

### RR2-3: blocker (gap in owner 2026-12-13 answer (2); owner question). The same package set can initialise in a new order
- **Where:** testmoves_imports.go:38-49. `importChangeRefusals` compares sets only. `case before[pkg] && after[pkg]: continue`.
- **Mechanism:**
  - An in-package test file makes the package under test depend on what it imports.
  - A package that sorted after the package under test, and was linked only through the external test package, now initialises before it.
- **Repro (n5):**
  - z/z.go:
    ```go
    package z
    import "os"
    func init() { os.Setenv("CEP_MODE", "x") }
    func F() int { return 1 }
    ```
  - q/q.go: `package q; import "os"; var Mode = os.Getenv("CEP_MODE")`.
  - q/q_test.go: package q_test. It imports q and z, and TestQ wants `q.Mode == ""`.
  - p/b_test.go (package p) imports z and keeps TestB, so p's binary keeps z.
  - TestA (package p, in-package) imports z and calls z.F(). It moves from p/a_test.go to q/a_test.go (package q). Map decls: `["p/p.TestA"]`.
- **Tool:** exit 0, `1 declarations moved, 0 copied, 1 tests; harness, rows and paths equal`.
- **go test:** before, all tests pass. After, TestQ fails with `q_test.go:12: x`.
- **The mirror case:** the same thing happens in the source. When the in-package import leaves p, p's production initialisers now run before z.
- **Owner options:**
  - Compare, per binary, the order of the packages with start-up work relative to the package under test.
  - Or refuse a move that changes the imports of a package under test's in-package test variant when any package reachable from them has start-up work.

### RR2-4: blocker (gap in owner 2026-12-13 answer (2); owner question). The moved test's own binary changes, and that change is never compared
- **Where:**
  - testmoves_imports.go:19-33 compares p-before with p-after and q-before with q-after.
  - The moved test goes from p-before's binary to q-after's. No check compares those two sets.
  - When q is a new binary, testmoves_imports.go:29 skips q altogether (`before != nil && after != nil`).
- **Repro (n6), a registry pattern:**
  - r/r.go:
    ```go
    package r
    var names []string
    func Register(n string) { names = append(names, n) }
    func Names() []string { return names }
    ```
  - p/p.go: `package p; import "example.com/m/r"; func init() { r.Register("p") }`.
  - q/q.go: `package q`.
  - p keeps TestP, and q has TestQ.
  - TestA (package p_test) imports only r and wants `len(r.Names()) == 1`. It moves to q_test. Map decls: `["p/p_test.TestA"]`.
- **Tool:** exit 0, `1 declarations moved, 0 copied, 1 tests; harness, rows and paths equal`. With q holding no test before (n6-newq), it also exits 0.
- **go test:** before, all tests pass. After, q's TestA fails with `a_test.go:11: 0 registered`.
- **Note:** every move leaves the package under test p behind unless the test imports it. So a sound rule must say which start-up differences between p's binary and q's binary a moved test may see. That is the owner's call.

### RR2-5: blocker (owner 2026-12-13 answer (3) and 2026-12-10 answer (3)). The skip for moves within one directory, combined with `startLastRefusals`, sees only variables; an init function observes the effect
- **Where:**
  - testmoves_effects.go:25: `if from == to { continue }`.
  - testmoves_order.go:114: `startLastRefusals` places the effect only against staying variables (InitOrder).
  - The package under test's init functions run after its own variables but before the external test package's variables.
- **Repro (n9):**
  - p/init_test.go (package p) stays:
    ```go
    var mode string
    func init() { mode = os.Getenv("CEP_Y") }
    func TestZ(t *testing.T) { if mode != "1" { t.Fatalf("mode %q", mode) } }
    ```
  - `var setErr = os.Setenv("CEP_Y", "1")` and TestA move from p/a_test.go (package p) to p/a_ext_test.go (package p_test).
  - Map: `{"from": "p", "to": "p", "decls": ["p/p.TestA", "p/p.setErr"]}`.
- **Tool:** exit 0, `2 declarations moved, 0 copied, 1 tests; harness, rows and paths equal`.
- **go test:** before, all tests pass. After, TestZ fails with `init_test.go:14: mode ""`.
- **Controls:** the same move is refused (exit 2, "the departing p.setErr had a start-up effect ... initialised before p.mode") in two cases:
  - When the observer is `var mode = os.Getenv(...)` (rr6w).
  - When the move crosses directories into a binary with tests (rr6, rr6d).
- **Fix:** treat the init functions of the package under test, test files and production files alike, as staying steps that run after its variables. Refuse an effect that moves across them.

### RR2-6: blocker, latent (cep has no cgo today). Files with `import "C"` are never read, so an init there is missed
- **Where:**
  - typed.go:103 and :112 build units and `side.sources` from go list's `GoFiles` only, which excludes `CgoFiles`.
  - testmoves_imports.go:134-145: `packageWork` scans `cu.unit.files` for `func init`.
- **Repro (n10):** the RR-5 shape (q has TestQ, which wants Mode == "").
  - a/a.go: `package a; func F() int { return 1 }`.
  - a/c.go:
    ```go
    package a
    // int one(void) { return 1; }
    import "C"
    import "os"
    func init() { os.Setenv("CEP_MODE", "x"); _ = C.one() }
    ```
  - TestA (package p_test) calls a.F() and moves to q_test.
- **Tool:** exit 0, `1 declarations moved, 0 copied, 1 tests; ...`. Without the cgo file, the control is refused ("now imports example.com/m/a, whose start-up runs an init function").
- **go test:** before, all tests pass. After, TestQ fails with `q_test.go:11: x`.
- **Likelihood:** `git grep 'import "C"'` finds nothing in cep. A dependency's cgo package whose GoFiles type-check alone would hit the same gap.
- **Fix:** treat a package with CgoFiles as "is not read", or read CgoFiles too.

### RR2-7: should-fix (over-refusal). The author's expectation is confirmed, and it goes further
- **o2, an ordinary move of data variables:** `var errBad = fmt.Errorf("bad %d", 1)` and `var def = lex.MustSimple("a+")` move with TestA from p to q. lex is a module package and MustSimple is trivially pure Go. p and q keep tests.
  - **Tool:** exit 2, four refusals. Each variable is refused as arriving and as departing: "has a start-up effect (calls fmt.Errorf)" and "(calls example.com/m/lex.MustSimple)".
  - **Why:** in the default mode, the judge does not follow module production functions (startup_calls.go:96, `sourced` only). It could, as `packageWork` already does.
- **o1, a moved test that uses 30 ordinary packages:** it got 53 "imports" refusals for each of p and q. Among them:
  - "runs an init function": log, log/slog, mime, archive/tar, crypto/md5, crypto/sha1, crypto/sha512, text/template/parse.
  - "sets ... with an effect": text/template (reflect.ValueOf), html/template, net/url and mime/multipart (internal/godebug.New), math/big ("takes the address of math/big.floatZero"), net/netip (unique.Make), html (strings.NewReplacer), example.com/m/e1 (fmt.Errorf).
  - "is not read: the tool cannot read the package's source": net, net/http, net/http/httptest, crypto/tls, crypto/x509, crypto/ecdsa and every vendor/golang.org/x/... package. A probable cause, which I read but did not verify: `sourceSide` type-checks with `s.external`, which does not apply go list's ImportMap. So a package importing a vendored path cannot be resolved.
  - **Accepted:** encoding/json, regexp, encoding/csv, bufio, sort, path/filepath, os/exec, testing/fstest, compress/gzip, hash/*, encoding/{hex,base64,binary}, go/parser, text/tabwriter, math/rand/v2, container/heap, crypto/sha256, crypto/rand, and the module packages e2 (errors.New) and e3 (regexp.MustCompile).
- **Impact:** a move that brings log, net/http, text/template or a module package with a `fmt.Errorf` sentinel into a binary that already has tests is refused.

## RR-1..RR-7

| Finding | Status | Evidence (all run) |
|---|---|---|
| RR-1 range over a channel | closed | Base repro: exit 1, "its start-up receives from a channel". 6 variants exit 1: range in a called helper, a generic `C ~chan int`, `range get().c` (a struct field), `reflect.Value.TryRecv`, `var r <-chan int = ch`, and select inside a literal passed to a helper ("calls the function value f"). |
| RR-2 rebound function variable | closed | Base: exit 1, "calls the function value example.com/m/p.hook". 5 variants exit 1: rebinding inside a closure, a struct field `h.f = ...`, `var hp = &hook; *hp = ...`, a map of funcs, and a slice of funcs. |
| RR-3 arrival's own value | closed for c3 and c3b (exit 2, "same writers"); variants open | RR2-1 (alias writers: w1, w7, w8) and RR2-2 (init functions, production writers, other packages: n1, n2-init, n2-var, n2-namedvar, n3). Controls `s[0]=`, `s.f=`, `s["a"]=`, `s.v=`: exit 2. Writers with the same name but different code (n8) are caught by check 3, exit 1. |
| RR-4 unsafe | closed | Base: exit 1, "uses unsafe". 5 variants exit 1: unsafe in production-style helpers (poke/addrOf), a dot import of unsafe, a type alias `ptr = unsafe.Pointer`, reflect `SetInt`, and an array-pointer conversion. |
| RR-5 imported packages' start-up | closed for its repro and for set changes; variants open | Base, a package reached only through another added package (v1), an effect through another module package (v2) and the source dropping the package (rr5-drop): all exit 2, named correctly. Open: RR2-3 (same set, new order), RR2-4 (the moved test's own binary), RR2-6 (cgo files). |
| RR-6 moving an effect | closed for c5 and c5d (exit 2); variant open | Copy, not move, with the effect through a helper (rr6c): exit 2. Within one directory with a staying variable observer (rr6w): exit 2. Open: RR2-5 (an init function observer within one directory). |
| RR-7 flag call arguments | closed | Base: exit 1, "calls os.Setenv". 6 variants exit 1: a blank flag spec, a flag inside a literal, a multi-flag spec, `flag.CommandLine.Bool`, an effect nested in an argument literal, and a parenthesised flag call. |

## What I ran and what I only read
- **Tool runs:** about 60 fixtures through the CLI.
  - Every RR-1..RR-7 repro, with 2 to 6 variants each.
  - The new-class probes: w1-w9, n1-n10, n1b, n8.
  - The over-refusal probes o1 and o2.
- **go test on both layouts:**
  - RR2-1: w1, w7, w8.
  - RR2-2: n1, n2-init, n2-namedvar, n3.
  - RR2-3: n5.
  - RR2-4: n6.
  - RR2-5: n9.
  - RR2-6: n10.
  - Controls: n1b, n8, rr6w, rr5-drop.
- **Read only:**
  - The vendored-import cause in RR2-7.
  - `typeInfoOfFile` and variant selection in sourced mode.
  - `testBinaryDeps` keying.
  - The dirRelative collision (`example.com/m/p.v2` would turn into `§.v2`). It can only give an over-refusal or a name-equal pair, and check 3 compares the writers' code.
- **Not found:** a false pass in sourced mode itself, beyond cgo. Its fail-safe paths hold: a function with no body, an unreadable package, a function value or an interface call each count as an effect or as "not read".
- **GitNexus:** not used. Its cep index is of the main checkout, not this branch.
- **The memory bank:** not available in this session.
