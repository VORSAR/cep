# S1.1c-12 — sprint record

**Sprint:** S1.1c-12 — the production names · **Routine:** full, no semantics panel ([decisions](decisions.md#owner-decisions-2026-11-29--s11c-12s-plan-check), 1)
**What to build and how each item is proven:** [the plan check §12](s1-1c-12-plan-check.md#12-the-card) · **How it runs:** [the plan check §1](s1-1c-12-plan-check.md#1-routine-shape-waves) · **Process:** [00-sprint-model.md](00-sprint-model.md)

*This record holds the plan check, the owner's decisions at the gates, every proof as it is made, the done-done checklist and the retro. Status stays in code and git.*

---

## Plan check (step 0)

The full plan is [s1-1c-12-plan-check.md](s1-1c-12-plan-check.md) (v2), drafted read-only from `main` @ 798a92f5.
- **Blind reviews of v1** ([architecture](../reviews/s1-1c-12-plan-check-architecture.md), [QA](../reviews/s1-1c-12-plan-check-qa.md)): one blocker shared by both — the proof compared only Go and Python syntax, so a rename commit could change a law, net or golden file unexamined — and QA's other, a renamed method linked across the module's edge and Python's dataclass fields and printed class names; every finding dispositioned in v2's §10.
- **What the plan did not know at first** (§0):
  - the rename proof Appendix A requires was never built: `astequal` keys declarations by name, so a rename is unequal by construction;
  - a name's spelling cannot tell the right declaration from the wrong one (`Raw` on two types; `Table.Snapshot` beside the type `Snapshot`), and three type assertions compile whatever a method is called — one of them on the embedder's writer;
  - the standard library's type checker covers the module and all 29 test variants with no new dependency, in seconds (`go list -export -deps -test` 2 s; `go test -list` 10 s cold, 964 top-level tests);
  - 35 findings carry a part that is not a rename; at least 56 of the 284 live nets name something the renames change.
- **The measurement behind §0:** three read-only agents, one JSON line per finding (230), GitNexus first and `git grep` where the graph had no answer; the coordinator checked a sample of the strongest claims and both reviewers re-derived the counts. The JSON lines seed the rename table's first columns in W0.

## Decisions at the gates

**The plan check — the owner, 2026-11-29** ([decisions](decisions.md#owner-decisions-2026-11-29--s11c-12s-plan-check); seven answers, all as recommended): the full loop without the semantics panel; a naming guide first; a type-resolved rename proof that examines every changed file, Appendix A's syntactic map replaced and annotated; renames, splits, moves and unexports, the other parts forwarded to S1.1c-15 (G6-31 to S1.1c-13); each lane re-anchors its own nets (a narrow exception to ground rule 17); the public names answered at G1 as one list; the card approved, G0 started.

**The design (G1) — the owner, 2026-11-29** ([decisions](decisions.md#owner-decisions-2026-11-29--s11c-12s-design-g1); nine answers, all as recommended): the Python rename proof strict, with no carve-outs (asked during W0, after the v2 re-check's bypasses); the naming guide approved; decision 3's new-name refusal applied by scope and its leftover scan by object (the plan check's §1 annotated); test-file formatting never blocks a Go rename; a kept string refused in any module with a computed-name lookup; the public names approved as recommended; `io/` → `cepio/` now (ADR-0001, ADR-0008 annotated); G6-6/G6-23's message changes to S1.1c-15; everything found beside the survey and every part the strict rules refuse forwarded to S1.1c-15 with its reason.

**At G0 — 2026-11-29:** main's CI green on #64's merge 24b97361 (the owner's report); on #65's docs-only merge 798a92f5 green too (the owner's report, 2026-11-30).

## Done-done

```
Sprint S1.1c-12 — the production names · routine: full, no semantics panel · SP ≈ 25 (inferred) · cap 2 weeks
Entry (G0)   ☑ card complete and approved (the plan check §12; the owner's answers)
             ☑ dependencies merged, main green (S1.1c-11 merged, #63–#65; main's CI green on 24b97361 and on 798a92f5, the owner's reports of 2026-11-29 and 2026-11-30)
             ☑ fits the cap, lanes ≤ 8 days (§1, §12: four waves, the largest lane ≈ 6 SP)
             ☑ plan check reviewed (architect, QA) and answered by the owner
             ☑ test material exists, or making it is an item (the table, the maps and every proof's cases are W0/W1 items, §6–§7)
             ☑ `gate/current-sprint` set, the first commit (cfa2fca5; the record opened after it)
Design (G1)  ☑ architecture + the-fool findings resolved ☑ QA testability findings resolved (DA-1..23, DQ-1..16, NR-1..6, NR2-1..2: each in the design note's tables, v2 to v4)
             ☑ owner decisions recorded (the guide, the public list, nine answers) ☑ ADRs written for lasting decisions — none new; ADR-0001 and ADR-0008 annotated for `cepio/`
Build (G2)   ☐ every lane at T2 ☐ T3 combine-check exit 0 (before each integration push for a PR)
             ☐ conformance cases for every construct shipped or changed — n/a (no construct)
             ☐ tests on the real code ☐ every breaker's red test committed
             ☐ the break-it of the proof on PR 1's combined build, every planted change exit 1 or 2
Review (G3)  ☐ architecture review of each PR's combined build: no drift
             ☐ QA break-it run ☐ every finding fixed, forwarded (owner consent for blockers) or rejected with reason
Verify (G4)  ☐ T4 strict-gate / CI exit 0, run complete ☐ the pinned proofs over every commit of each PR ☐ `make nets` exit 0 on each rename PR
             ☐ owner's check passed ☐ every acceptance line met by its named proof
Exit (G5)    ☐ three PRs, ≤ 100 commits each, merged by the owner
             ☐ main CI green on the merge commits
             ☐ sprint record + five-line retro ☐ known issues ☐ sprint-plan §Status line
             ☐ documents reconciled (plan + reasons only) ☐ memory updated
             ☐ worktrees removed ☐ points and duration recorded
             ☐ the row closed in gate/sprints.json as in the plan table (the T2 pin; S1.1c-1)
```

## Proofs as made

*Each proof goes in as it is made (sprint model §10).*

**G0 — 2026-11-29, on 3e759dcc** (the marker moved, so the `proofs` row ran alone before the next gate: [§10 rule](00-sprint-model.md#10-the-quality-bar) of 2026-11-12):
- T2 `make check` exit 0 (run 20261129T125609Z-95c12d, wall 238.6 s).
- `--tier T4 --job proofs` exit 0 (run 20261129T130008Z-066350; `proofs` covered 48, 256.5 s).

**G1 — 2026-11-29, on 794e798e:** T2 `make check` exit 0 (run 20261129T182109Z-a64878, wall 242.2 s).

**W0 — 2026-11-29, measurements on `main` @ 798a92f5** (scratch programs, the standard library only; each claim the design relies on was run, sprint model §10's "prove a library claim first"):
- `go list -export -deps -test -json ./...` plus the gc importer type-check the module's 21 packages and all 29 test variants with no error (2 s); `go test -list` 10 s cold, 964 top-level tests. Export data keeps the line, not the column: objects are matched across type-checks by package, name, file and line.
- A type-checked reference finder gave every Go row's reach (for example `Table.Snapshot`: 88 references, all tests, in three lanes; the survey's graph saw 18).
- `encoding/json` keys an embedded interface field by its type name and flattens an embedded struct (`w0/jsonspike`); values stored through `atomic.Value` or `context.WithValue` reach `json.Marshal` (the v3 re-check's run) — hence the strict json rule.
- The re-checks' bypasses ran as code before and after: a class-private attribute's JSON key, a base class's computed dispatch, a `%(k)s` format run, an interface method onto an unlinked type, a `%[1]d` run.
- Python: 182 test modules, 2,470 test ids, 0.45 s to list; under the strict rules 10 of 87 Python rows lose a part and 3 are forwarded whole; the strict json rule refuses 2 Go field renames (G5-178, G6-37); the test-file exemption returns 8 Go rows.

**W1 — 2026-11-30, the proof tools (PR 1), as they land.** Jobs are short agents in lane worktrees; each job's commits are verified by the coordinator and cherry-picked onto the integration branch; T2 runs there on a quiet machine (no agent running).
- On a95f22e5 (TG-1 map loader and shared fixtures; TG-2 canon split; TG-3a1 one side type-checked; TP-1 `testlist.py`; RL-1, RL-2 ledger checks 1, 2, 3, 6, 7): T2 `make check` exit 0 (run 20261130T154057Z-3f4a24, wall 255.7 s).
- An earlier T2 on 66b90a58, run while three agents compiled Go, failed one test: `test_load`'s hung-entry test measured 10.8 s against its 8 s wall bound (its 2 s cap was passed correctly; the excess was the machine). It passed 5 of 5 alone at 3.1 s. The bound measures the machine (testing.md rule 2); put to the owner.
- `testlist.py HEAD HEAD`: 969 Go and 2,481 Python tests equal, 27.0 s.
- Departures from the design note's §2.2 file table: the loader is `rmap.go` and `rmapcheck.go` (the 500-line file limit); the core's rule families get their own files as their jobs land.
- Table and sidecar corrections: G5-183's local `st` now in `sideState.parsed` (TG-2's split moved it); every sidecar row carries `checked` (109 rows gained an empty list).
- Clarifications and departures of the design note made while building (the coordinator's; each refuses more, none less, except the file layout):
  - **Rule 6 (§2.4a, NR-1):** the note compares satisfaction "before (under the map) and after", which a faithful rename makes equal by construction, so NR-1's own tests could never be red. Built as: on the before side, the satisfaction relation under the old names equals the relation under the new names; the after side's agreement is the symbolic-key compare's.
  - **Path forms (§2.9 P) for a `packages` pair:** a bare `from` is substituted only in `tools/importcheck/rules.json` (whose keys and values are repo-relative directories); `from/…` only when it names a tracked path under `from` or a pattern, so the standard library's `io/fs` is never touched (the note's v3 "never the standard library's `io`").
  - **Rule 5 (§2.4a) for a member of an anonymous struct or interface declared inside a function:** judged against that anonymous type itself (the note's rule found no owner and judged nothing).
  - **Python members (§3.4):** a member rename is refused when the new spelling, as well as the old, has another owner.
  - **Python layout (§3.1):** the rule families live in sibling modules of `gate/bench/renamecheck.py` (built in parallel); the entry point imports them from its own tree, as `testlist.py` imports `mutate` — the pinned-tree rule (DA-10) holds, the "imports nothing from `gate`" wording does not.
  - **Go layout (§2.2):** besides `rmap.go`/`rmapcheck.go`, the core's families are `objkey.go`, `symkey.go`, `scope.go`, `link.go`, `reflective.go`, `tokenrule.go`, `others.go`, `lawfiles.go`, `typed.go`.
- **A dry run of the whole table against the type checker** (2026-11-30, on 15396545): `astequal -project-golden docs/sprints/s1-1c-12-renames.json HEAD HEAD` — every Go entry of the sidecar resolves to exactly one object at today's tree (no refusal); the projected public golden differs from today's by 55 entries renamed (55 missing, 55 extra: the approved public names of G1 decision 6, e.g. `App`, `StreamInput`, `ReadBuildInfo`, `UnfiredTimers`, `cepio.RecordingWriter`).
- More clarifications while building (each refuses more): a printed class or record field is refused whatever the map lists (the note's "unless the printed text is a `literals` entry" was a loose carve-out, dropped under G1 decision 1); `._make` on a NamedTuple refuses its field renames; a moved non-Go file is refused (no table row moves one: `io/` holds only `.go` files); a stale `kept` entry (matching no occurrence) and a `literals` entry for a file the commit does not change are refused. Open points: apipartition ignores build tags while the proof's side holds `go list`'s files (no case today); a `#` inside a multi-line string of a non-Go driver can hide a path from the fixed set.
- **The proof's own renames on the real tree** (the plan check §7 "scratch-branch pair"): G5-184's rename alone proves equal (exit 0, 50 files, 33,841 identifiers); the same commit with one planted condition flip in `requoteString` exits 1 naming `func …requoteString differs`. The first real run found two proof defects, both fixed test-first: the proof's own `reflect` import (struct-tag parsing) made its other-imports row refuse every rename of its own package — the import is gone (`lookupStructTag`, held equal to `reflect.StructTag.Lookup`); and the fmt row read an interface-typed argument as holding every referenced type, refusing `pkgState` and `item` through `%T` of an `ast.Node` — now an interface reaches its implementers module-wide (the design note annotated). Also built while finishing: one meaning for `check` in the proof; the Python rule modules acyclic (`rename_pairing.py`); both naming passes (the owner's decision 3).
- **The proof's own renames, proven** (the pinned build at 137c9eec — `go build ./tools/astequal` — and `testlist.py` per commit): G5-183 a5cd4b81 (7 objects), G5-182 271094f6 (3), G5-181 c99ef0e1 (1; 83 `kept` strings read one by one, 1 literal names the method), G5-184 7a17dbb4, G5-185 72cc64b3 — each `astequal -renames` exit 0 ("51 files, 1157 declarations, 34350 identifiers equal"), each `testlist` exit 0 (1,277 Go and 2,808 Python tests equal).
- **The ledger over W1** (`renameledger.py ccb7cbdb HEAD --through W1 --astequal <pinned>`): exit 0, after two check-4 fixes its first real run found (the projection now takes the wave cut-off; a multi-line golden entry is one finding). `-project-golden … --through W1`: 114 entries equal.
- **T3** `make combine-check` exit 0 on 137c9eec (run 20261130T182613Z-b9f545, wall 319.0 s).

### The sidecar's mechanical corrections (2026-12-01, W1; [the owner's answers](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-second-batch) 4 and 6)

Found by a dry run of the proofs' own loaders and token readers over every row. Only `index`, `line`, a kept string's `text`, `scan` and the nine added `kept` entries changed; a script asserted that no other field of any row did. Rows that load as one map: 178 of 216 before, 193 after the first correction, 216 after the second.

- **`index` added to 1,040 source `kept` entries, 17 of them with `text` corrected** (a Python entry held a source line; it now holds the whole string token): G5-98 (5 index); G5-102 (14 index); G5-104 (2 index); G5-106 (14 index); G5-107 (14 index); G5-109 (45 index, 4 index, text); G5-111 (7 index); G5-114 (3 index); G5-115 (1 index); G5-119 (13 index); G5-121 (1 index); G5-123 (5 index); G5-125 (74 index, 2 index, text); G5-126 (4 index); G5-127 (121 index); G5-128 (3 index); G5-131 (73 index, 3 index, text); G5-132 (225 index, 1 index, text); G5-133 (2 index); G5-135 (10 index, 4 index, text); G5-136 (3 index); G5-137 (2 index); G5-138 (87 index); G5-139 (148 index); G5-143 (5 index); G5-144 (1 index); G5-145 (12 index, 1 index, text); G5-146 (1 index); G5-148 (8 index); G5-150 (1 index); G5-151 (19 index, 1 index, text); G5-152 (38 index, 1 index, text); G5-153 (4 index); G5-156 (1 index); G5-157 (47 index); G5-158 (10 index).
- **Nine `kept` entries added:** one in G5-109, one in G5-127 and two in G5-148 (the line holds the string twice), five in G5-38 (`main` in `gate/law.json`).
- **`scan`:** G5-11 gains `gate/bench/process_group.py` and `gate/bench/tests/test_gorun.py`; G6-38 gains `gate/proofs/drivers/test_api_planted.py`.
- **`line`:** G6-38's four whole-docstring literals start on line 1 (they gave the line of the mention).
- **`gate/nets.json` entries in the source form, with the guard** ([the third batch](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-third-batch), answer 3): 77 converted to 129 entries in the nets form (`net`, `field`, `index`, `context`), 27 that kept nothing removed, and G5-126's two. The occurrences come from the Go proof's own scan over each row, which reports none of the 129 as stale; the 12 occurrences it still reports lie in the fields the rows' own nets edits change. Per row (entries before → after): G5-1 (0 → 0); G6-1 (0 → 0); G5-2 (0 → 0); G6-2 (0 → 0); G5-3 (0 → 0); G6-3 (0 → 0); G5-4 (0 → 0); G6-4 (0 → 0); G5-5 (0 → 0); G6-5 (0 → 0); G5-6 (0 → 0); G6-6 (0 → 0); G5-7 (0 → 0); G6-7 (0 → 0); G5-8 (0 → 0); G6-8 (0 → 0); G5-9 (0 → 0); G6-9 (0 → 0); G5-10 (0 → 0); G6-10 (0 → 0); G5-11 (0 → 0); G6-11 (0 → 0); G5-12 (0 → 0); G6-12 (0 → 0); G5-13 (0 → 0); G6-13 (0 → 0); G5-14 (0 → 0); G6-14 (0 → 0); G5-15 (0 → 0); G6-15 (0 → 0); G5-16 (0 → 0); G6-16 (0 → 0); G5-17 (0 → 0); G6-17 (0 → 0); G5-18 (0 → 0); G6-18 (0 → 0); G5-19 (0 → 0); G6-19 (0 → 0); G5-20 (0 → 0); G6-20 (0 → 0); G5-21 (0 → 0); G6-21 (0 → 0); G5-22 (0 → 0); G6-22 (0 → 0); G5-23 (0 → 0); G6-23 (0 → 0); G5-24 (0 → 0); G6-24 (0 → 0); G5-25 (0 → 0); G6-25 (0 → 0); G5-26 (0 → 0); G6-26 (0 → 0); G5-27 (0 → 0); G6-27 (0 → 0); G5-28 (0 → 0); G6-28 (0 → 0); G5-29 (0 → 0); G6-29 (0 → 0); G5-30 (0 → 0); G6-30 (0 → 0); G5-31 (0 → 0); G6-31 (0 → 0); G5-32 (0 → 0); G6-32 (0 → 0); G5-33 (0 → 0); G6-33 (0 → 0); G5-34 (0 → 0); G6-34 (0 → 0); G5-35 (0 → 0); G6-35 (0 → 0); G5-36 (0 → 0); G6-36 (0 → 0); G5-37 (0 → 0); G6-37 (0 → 0); G5-38 (0 → 0); G6-38 (0 → 0); G5-39 (0 → 0); G6-39 (0 → 0); G5-40 (0 → 0); G6-40 (0 → 0); G5-41 (0 → 0); G6-41 (0 → 0); G5-42 (0 → 0); G5-43 (0 → 0); G5-44 (0 → 0); G5-45 (0 → 0); G5-46 (0 → 0); G5-47 (0 → 0); G5-48 (0 → 0); G5-49 (0 → 0); G5-50 (0 → 0); G5-51 (0 → 0); G5-52 (0 → 0); G5-53 (0 → 0); G5-54 (0 → 0); G5-55 (0 → 0); G5-56 (0 → 0); G5-57 (0 → 0); G5-58 (0 → 0); G5-59 (0 → 0); G5-60 (0 → 0); G5-61 (0 → 0); G5-62 (0 → 0); G5-63 (0 → 0); G5-64 (0 → 0); G5-65 (0 → 0); G5-66 (0 → 0); G5-67 (0 → 0); G5-68 (0 → 0); G5-69 (0 → 0); G5-70 (0 → 0); G5-71 (0 → 0); G5-72 (0 → 0); G5-73 (0 → 0); G5-74 (0 → 0); G5-75 (0 → 0); G5-76 (0 → 0); G5-77 (0 → 0); G5-78 (0 → 0); G5-79 (0 → 0); G5-80 (0 → 0); G5-81 (0 → 0); G5-82 (0 → 0); G5-83 (0 → 0); G5-84 (0 → 0); G5-85 (0 → 0); G5-86 (0 → 0); G5-87 (0 → 0); G5-88 (0 → 0); G5-89 (0 → 0); G5-90 (0 → 0); G5-91 (0 → 0); G5-92 (0 → 0); G5-93 (0 → 0); G5-94 (0 → 0); G5-95 (0 → 0); G5-96 (0 → 0); G5-97 (0 → 0); G5-98 (0 → 0); G5-99 (0 → 0); G5-100 (0 → 0); G5-101 (0 → 0); G5-102 (0 → 0); G5-103 (0 → 0); G5-104 (1 → 1); G5-105 (0 → 0); G5-106 (0 → 0); G5-107 (2 → 8); G5-108 (0 → 0); G5-109 (5 → 5); G5-110 (0 → 0); G5-111 (0 → 0); G5-112 (0 → 0); G5-113 (0 → 0); G5-114 (0 → 0); G5-115 (0 → 0); G5-116 (6 → 6); G5-117 (0 → 0); G5-118 (0 → 0); G5-119 (1 → 1); G5-120 (0 → 0); G5-121 (2 → 6); G5-122 (0 → 0); G5-123 (0 → 0); G5-124 (0 → 0); G5-125 (0 → 0); G5-126 (7 → 11, 29 removed); G5-127 (4 → 7); G5-128 (0 → 0); G5-129 (8 → 12); G5-130 (0 → 0); G5-131 (1 → 1); G5-132 (5 → 5); G5-133 (0 → 0); G5-134 (0 → 0); G5-135 (1 → 1); G5-136 (0 → 0); G5-137 (2 → 6); G5-138 (4 → 25); G5-139 (3 → 3); G5-140 (0 → 0); G5-141 (0 → 0); G5-142 (0 → 0); G5-143 (3 → 3); G5-144 (0 → 0); G5-145 (7 → 7); G5-146 (0 → 0); G5-147 (0 → 0); G5-148 (0 → 0); G5-149 (0 → 0); G5-150 (1 → 1); G5-151 (2 → 2); G5-152 (8 → 14); G5-153 (1 → 1); G5-154 (0 → 0); G5-155 (0 → 0); G5-156 (1 → 1); G5-157 (2 → 2); G5-158 (0 → 0); G5-159 (0 → 0); G5-160 (0 → 0); G5-161 (0 → 0); G5-162 (0 → 0); G5-163 (0 → 0); G5-164 (0 → 0); G5-165 (0 → 0); G5-166 (0 → 0); G5-167 (0 → 0); G5-168 (0 → 0); G5-169 (0 → 0); G5-170 (0 → 0); G5-171 (0 → 0); G5-172 (0 → 0); G5-173 (0 → 0); G5-174 (0 → 0); G5-175 (0 → 0); G5-176 (0 → 0); G5-177 (0 → 0); G5-178 (0 → 0); G5-179 (0 → 0); G5-180 (0 → 0); G5-181 (0 → 0); G5-182 (0 → 0); G5-183 (0 → 0); G5-184 (0 → 0); G5-185 (0 → 0); G5-186 (0 → 0); G5-187 (0 → 0); G5-188 (0 → 0); G5-189 (0 → 0). `test_every_committed_row_loads_as_a_map` was red on 23 rows and is green on all 216.
- **Left as it was, for W3 and the owner:** G6-38's four unlisted leftovers.
- **G5-69 gains one literal** ([the fifth batch](decisions.md#owner-decisions-2026-12-01--s11c-12s-w1-the-fifth-batch), answer 3): `gate/runner/tests/test_parity_stop.py:39`, `main.Deps(` → `main.Host(`, inside the child-process source string `HARNESS`; the table already named the call site, the sidecar row had no literal for it, and the Python proof's qualified-spelling rule now finds it.
