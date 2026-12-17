"""Re-proves one shard of a refactor branch's commits with the frozen proof tools.

    python3 -I -B .github/reproof/reproof.py --shard <i> --shards <n> --logs <dir> [--only <sha>,...]
    python3 -I -B .github/reproof/reproof.py --plan [--shard <i> --shards <n>] [--only <sha>,...]
    python3 -I -B .github/reproof/reproof.py --plants [--plan] [--shard <i> --shards <n>] [--logs <dir>] [--only ...]

Reads .github/reproof/config.json: {"base": <the commit the refactor commits start after>, "tools": <the tools commit>,
"plants": <true runs --plants; optional>}. The refactor commits are base..HEAD^ (HEAD is the commit adding this script).
Shard i takes every n-th commit from the i-th. For each: every rename map it adds under docs/sprints/s1-1c-13-renames/
is proven against its parent (astequal -renames, or renamecheck.py for a Python map), then testlist runs under those
maps; a commit adding no map that changes Go code must pass astequal's plain mode. Three tables name the commits no
committed map can prove: a rename made by hand is proven by putting the old names back (PUT_BACK), a review fix that
changes a test on purpose must change test paths only (TEST_ONLY), and a map whose row numbers a later rebase made stale
is proven, corrected, on a stand-in commit (CORRECTED). A commit at which a gate test is red in the middle of its pull
request, green again at a later commit of the same pull request, has its maps proven as any commit's, but its testlist
runs once over the whole red span instead (SPAN): from the last commit before the test turned red to the commit that
turned it green, under every map a commit in the span adds, in order, so the same tests must exist and pass at both
ends. A commit that leaves a topic naming no file, which a later commit of its pull request removes, has its testlist
run with each red side replaced by a stand-in without that topic's line and with the topic count pin one lower
(LATER_FIX). Shard 0 also checks that no file outside the tests, their data, the maps, plants, gate data and documents
changed in base..HEAD^. --only runs just the commits whose shas start with the given prefixes. --plan prints every
command the harness would run for the selected commits (the proof worktree, the astequal build and each proof) and runs
none of them; it reads git only, writes no log and makes no stand-in commit. --plants judges, instead of the proofs
above, only the commits whose added maps list plant files (the shards split those): for each such map, astequal -renames
gives a Go entry's touched, added and kept units, testlist under the commit's maps gives its changed tests' lost
subtests (its `lost` lines), and plants.py compares every plant-backed entry's units and lost subtests with its plant
files and approved exceptions through the tools commit's testledger.plant_findings; a commit with any finding, or with
a map, unit or lost-subtest list it cannot read, is bad. A commit whose committed plant file names a wrong place, target
or version text is judged on a stand-in holding a corrected copy (CORRECTED_PLANTS), once the copy is checked to be the
committed file with exactly the listed fields changed. Exit 0 only when every check holds.
"""

import argparse
import copy
import glob
import json
import os
import re
import shlex
import subprocess
import sys
import tempfile

MAPS = "docs/sprints/s1-1c-13-renames/"
ALLOWED = (
    r"_test\.go$",
    r"(^|/)testdata/",
    r"^docs/",
    r"^gate/(nets|registry|law|timing|testtopics|testnames)\.json$",
    r"^gate/.*/tests/",
    r"^gate/tests/",
    r"^gate/proofs/drivers/",
)
# Law files that the coordinator's owner-approved rows change in a refactor pull request (a nightly stress row, the
# test_imports entries): accepted, and printed so a reviewer reads them.
# A no-map commit the coordinator makes for an owner-approved row (a nightly row, a law or import-rule edit) is no
# refactor, so no proof applies; the pull request's own gate run judges it.
COORDINATOR_SUBJECT = re.compile(r"^(feat|chore)\((gate|tools/importcheck)\): ")
# Prints the comment-only verdict of one Python module between two commits (exit 1 with the finding).
COMMENT_ONLY = (
    "import subprocess, sys; sys.path.insert(0, sys.argv[1]); from gate.bench import testledger;"
    'show = lambda r: subprocess.run(["git", "show", f"{r}:{sys.argv[4]}"], capture_output=True, text=True).stdout;'
    "f = testledger.comment_only_py(show(sys.argv[2]), show(sys.argv[3]));"
    'print(f or "comment-only"); sys.exit(bool(f))'
)
# testledger.py names one test file by its path; the owner approved that edit with the rename.
# Two renames of constants that the proof refuses because documents use the old names for other things. The owner asked for
# them to be made by hand; with the old names put back, each module's syntax tree is the one before.
# A tool, feature or coordinator commit (a proof tool's fix, a gate feature, a CI change) is no refactor: no move
# proof applies, and its pull request's own gate run and review judged it. Refactor commits are test(...), chore(nets)
# and docs(...), which are proven below.
TOOL_SUBJECT = re.compile(r"^(feat|fix|refactor|perf|ci)(\([^)]*\))?!?: |^chore\((gate|tools/importcheck)\): ")
# No-map commits a reviewer read and accepted, by commit, each with what was checked.
REVIEWED = {
    "0a3592d9": "imports changed from `from M import x` to `M.x` only, nothing patches the names; same tests pass before and after",
    "2953483e": "the test reads the guard module's path from the pyfloor row instead of a literal, the same path at this commit",
    "0cd793c7": "the canary's pin note, a string nothing reads but its type check, names a test class",
}


def reviewed(sha: str) -> str:
    return next((why for k, why in REVIEWED.items() if sha.startswith(k)), "")


# Renames made by hand, with no map, each proven by putting the old names back: in every changed file the commit's
# text, with each new name replaced by its old one as a whole identifier and each renamed file's new path by its old
# one, must equal the parent's text byte for byte. "files" are the renamed files (new path, old path), whose blobs must
# be equal; "comments" are Python modules whose change must be comments only; "layout" are Go files whose put-back
# text may differ from the parent's only as gofmt breaks lines, which astequal's plain mode judges on a stand-in commit
# holding the put-back text.
PUT_BACK: dict[str, dict[str, list]] = {
    "12b5fc8e": {"names": [("textLogBody", "bkBody"), ("pendingTimers", "bkState"), ("allocFreeBody", "bkQuiet")]},
    "24a10c40": {"names": [("countedBody", "qaCounted")]},
    "34fadd90": {"names": [("failingWriter", "cnFailWriter")]},
    "37cb3f2d": {"names": [("qualifiedAttrRef", "qa")], "layout": ["internal/expr/helpers_test.go"]},
    "5a2df12f": {"names": [("endlessReader", "cnEndless"), ("failingReader", "cnFailing")]},
    "7eb88ae0": {"names": [("fullDiskWriter", "bkErrWriter")]},
    "cf5520f1": {"names": [("RUNTIME_TEST_CHILD", "BK_CHILD")]},
    "9b710b8e": {
        "names": [("TestABodysEmitOnAnUnknownStreamLeavesTheProcessRunning", "TestBkEmitOnUnknownStreamCrashesProcess")]
    },
    "fbc76d9c": {
        "names": [],
        "files": [
            (
                "gate/proofs/drivers/test_apipartition_clockgolden_apidiff_planted.py",
                "gate/proofs/drivers/test_api_planted.py",
            )
        ],
        "comments": ["gate/bench/testlist.py", "gate/proofs/drivers/test_lawdelta_planted.py"],
    },
}
# Review fixes that change a test on purpose, by commit: (pull request, what the change does). Each may change test
# paths only.
TEST_ONLY = {
    "dd5a7fdf": (106, "attrJSON decodes with encoding/json/v2, so a member written twice is an error"),
    "e5cb8b6a": (103, "TestHandleReachesNoModel closes the runtime first and requires reaching *partition.Rule"),
    "f265409f": (106, "checkEveryEntryPointErrClosed calls every entry point in one order, then in the reverse"),
    "c9257ca6": (102, "the testreach scope test asserts docs/language/checks/test_semantics.py is outside again"),
    "f59519f9": (99, "support.py drops its self-alias and test_renamecheck imports directly; behaviour kept"),
    "963edc57": (99, "a fixture string names an invented module"),
    "b2e730ed": (99, "two new tests pin that a string is plain data"),
    "ebd2b756": (99, "the stress test patches os.killpg and signal.pthread_sigmask by their written names"),
    "204e2d75": (99, "the stress test builds its patch objects by written name"),
    "66229a8c": (
        99,
        "fixture strings name invented modules; the stopped-driver programs move to support_stop_children.py",
    ),
}
TEST_PATH = (r"_test\.go$", r"(^|/)testdata/", r"^gate/(.+/)?tests/", r"^gate/proofs/drivers/")
# Maps whose row numbers a later rebase made stale (rows were inserted before the ones they point at), by commit:
# (the committed map, its corrected copy in this directory). The corrected copy differs only in its pointers.
CORRECTED = {
    "9e50acc1": (MAPS + "W3s-190.json", ".github/reproof/maps/W3s-190.json"),
    "9ec89aac": (MAPS + "W3s-191.json", ".github/reproof/maps/W3s-191.json"),
}
PLANT_FILES = "docs/sprints/s1-1c-13-plants/"
_VULNS = "gate/runner/tests/test_vulns_row.py"
_VALIDATOR = "internal/parser/fragment_validator_test.go"
_PARITY = "gate/toolchain/tests/test_parity.py"
_TIDY = "gate/runner/tests/test_fix_s11c4.py"
_EXPECT = "gate/proofs/drivers/test_expect_planted.py"
_BREAKIT = "tools/archcheck/breakit_s11c2_test.go"
_PINS = "gate/toolchain/tests/test_archive_pins.py"
_OPERANDS = "internal/validate/operands_test.go"
_OPERANDS_TEST = "go:github.com/vorsar/cep/internal/validate.TestEachConditionOperandDecides"
_CASES_TEST = "subtest:go:github.com/vorsar/cep/tools/archcheck.TestBreakitCasesBuildConstrainedFile"
_STARTS = "go:github.com/vorsar/cep/internal/runtime.TestCvStartRefusesMore"
_MALFORMED = "go:github.com/vorsar/cep/internal/runtime.TestValidateAppRefusesEachMalformedRule"
_GO_PATCH = {"version": ("go1.27.4", "go1.27.5")}


def _at(file: str, old: int, new: int) -> dict:
    """A plant's place moved from one line of the file to another."""
    return {"assertion": (f"{file}:{old}", f"{file}:{new}")}


def _case(line: int, name: str) -> dict:
    """A plant's place moved from a line of the operand test to the lost case of that test the plant is for."""
    return {"assertion": (f"{_OPERANDS}:{line}", f"subtest:{_OPERANDS_TEST}/{name}")}


# Commits whose committed plant file (or the map beside it) names a wrong place, target or version text, by commit:
# "name" is the base name both files share, "why" what is wrong, "plants" each plant's changed fields and "map" the
# map's changes. Each corrected copy lies in this directory, plants/<name>.json and maps/<name>.json, and is judged in
# the committed file's place on a stand-in commit. A field is written (committed value, corrected value): "assertion"
# or "successor" (None: absent) is a place, "version" a Go version replaced in the find and replace texts or the patch,
# "dropped" a plant the copy leaves out. A map change is "units", an exception's place, "into", the successors an entry
# gains, or "entries", a test listed after another entry with that entry's finding and plants. corrected_copies refuses
# a copy that differs from the committed file in anything else, so no planted fault changes but in its version text.
CORRECTED_PLANTS: dict[str, dict] = {
    "2bffe268": {
        "name": "P2-22",
        "why": "the places name no check at either side; the parent's two checks are at :84 and :90",
        "plants": {
            **{f"P2-22#{k}": _at(_VULNS, 98, 84) for k in (0, 1, 2)},
            **{f"P2-22#{k}": _at(_VULNS, 104, 90) for k in (3, 4, 5)},
        },
    },
    "669ee7e5": {
        "name": "W3s-153",
        "why": "the places are the commit's lines; the parent's, before the dropped import, are one lower down",
        "plants": {f"W3s-153#{k}": _at(_VALIDATOR, n, n + 1) for k, n in enumerate((39, 42, 55, 60, 68))},
    },
    "75dc13e9": {
        "name": "P4-11",
        "why": "the places are 40 lines above the parent's checks, the exception's too",
        "plants": {f"P4-11#{k}": _at(_PARITY, n, n + 40) for k, n in enumerate((490, 495, 509, 773))},
        "map": {"units": {f"{_PARITY}:788": f"{_PARITY}:828"}},
    },
    "529c4ff3": {
        "name": "W3s-150",
        "why": "each plant is for the renamed case its before target names, not for the check all cases share",
        "plants": {
            "W3s-150#0": _case(261, "G1_untimed_unproduced"),
            "W3s-150#1": _case(261, "G2_untimed_one_producer"),
            "W3s-150#2": _case(261, "G3_untimed_two_producers"),
            "W3s-150#3": _case(261, "G4_timed_unproduced"),
            "W3s-150#4": _case(261, "G5_timed_produced_read"),
            "W3s-150#5": _case(261, "G6_timed_produced_unread_source"),
            "W3s-150#6": _case(261, "G7_timed_produced_unread_sink"),
        },
    },
    "aeabd746": {
        "name": "W3s-65",
        "why": "the places are the shared helper's line, not each test's own assertDiverged call",
        "plants": {f"W3s-65#{k}": _at(_EXPECT, 103, n) for k, n in enumerate((118, 134, 150, 167, 172, 188), 1)},
    },
    "25500c98": {
        "name": "G2-8",
        "why": "the map does not name the test that holds the dropped cases as a successor",
        "map": {"into": {_STARTS: [_STARTS, _MALFORMED]}, "entries": {_MALFORMED: _STARTS}},
    },
    "0051e197": {
        "name": "G5-43",
        "why": "the map does not name TestCycle, which takes the case, as a successor; #0 is the lost case's plant",
        "plants": {"G5-43#0": _case(352, "cycle_two_steps_one_edge")},
        "map": {"into": {_OPERANDS_TEST: [_OPERANDS_TEST, "go:github.com/vorsar/cep/internal/validate.TestCycle"]}},
    },
    "ddbe6f13": {
        "name": "P2-7",
        "why": "the places are one line below the parent's checks",
        "plants": {f"P2-7#{k}": _at(_TIDY, n, n - 1) for k, n in enumerate((336, 338, 339))},
    },
    "b38dbbe5": {
        "name": "G6-3",
        "why": "a removed test's cases are no lost subtests; both plants redden its one check, at :63",
        "plants": {
            "G6-3#1": {"assertion": (f"{_CASES_TEST}/go:build_ignore", f"{_BREAKIT}:63")},
            "G6-3#2": {"assertion": (f"{_CASES_TEST}/+build_never", f"{_BREAKIT}:63")},
        },
    },
    "f81cb9de": {
        "name": "P4-9",
        "why": "the mutated go.mod files name go1.27.5 at this commit",
        "plants": {f"P4-9#{k}": _GO_PATCH for k in (0, 1, 3, 4)},
    },
    "87e1bca7": {
        "name": "W3s-48",
        "why": "tools.json and both go.mod files name go1.27.5 at this commit",
        "plants": {"W3s-48#0": _GO_PATCH, "W3s-48#2": _GO_PATCH},
    },
    "052e2a6b": {
        "name": "W2s-47",
        "why": "#3 names no successor for the call the commit rewrites, which #8 lists as an added check instead; #7"
        " repeats #3's fault for another check, which the new #9 plants",
        "plants": {
            "W2s-47#3": {"successor": (None, "internal/plan/body_test.go:347")},
            "W2s-47#7": {"dropped": True},
            "W2s-47#8": {"dropped": True},
        },
    },
    "da7963c8": {
        "name": "P4-7",
        "why": "#2 names no successor for the with statement the commit rewrites",
        "plants": {"P4-7#2": {"successor": (None, f"{_PINS}:98")}},
    },
}
GO_VERSION = re.compile(r"go1\.[0-9]+\.[0-9]+")


def corrected_plants(top: dict, changes: dict[str, dict]) -> dict:
    """The committed plant file's data with the listed fields changed; ValueError when a listed plant or committed
    value is not there, or a field is none of a place, a version text and a dropped plant."""
    out = copy.deepcopy(top)
    unseen = set(changes) - {p["id"] for p in out["plants"]}
    if unseen:
        raise ValueError(f"lists plants the committed file lacks: {', '.join(sorted(unseen))}")
    kept = []
    for plant in out["plants"]:
        fields = changes.get(plant["id"], {})
        if fields.get("dropped") is True and len(fields) == 1:
            continue
        for field, (old, new) in sorted(fields.items()):
            if field in ("assertion", "successor") and old != new:
                if plant.get(field) != old:
                    raise ValueError(f"{plant['id']}: its committed {field} is {plant.get(field)}, not {old}")
                plant[field] = new
            elif field == "version" and old != new and all(GO_VERSION.fullmatch(v) for v in (old, new)):
                texts = [k for k in ("find", "replace", "patch") if old in plant.get(k, "")]
                if not texts:
                    raise ValueError(f"{plant['id']}: its mutation holds no {old}")
                for k in texts:
                    plant[k] = plant[k].replace(old, new)
            else:
                raise ValueError(f"{plant['id']}: {field} {old} -> {new} is no correction the table allows")
        kept.append(plant)
    out["plants"] = kept
    return out


def corrected_map(top: dict, changes: dict[str, dict]) -> dict:
    """The committed map's data with the listed exception places, successors and entries; ValueError when what a
    change starts from is not there exactly once, or a change is of another kind."""
    out = copy.deepcopy(top)
    if set(changes) - {"units", "into", "entries"}:
        raise ValueError(f"lists map changes of another kind: {', '.join(sorted(changes))}")
    for old, new in sorted(changes.get("units", {}).items()):
        held = [x for e in out["changed"] for x in e["proof"].get("exceptions", []) if x["unit"] == old]
        if len(held) != 1:
            raise ValueError(f"exception {old} is in the committed map {len(held)} times, not once")
        held[0]["unit"] = new
    by_id = {e["id"]: e for e in out["changed"]}
    for test_id, like in sorted(changes.get("entries", {}).items()):
        if test_id in by_id or like not in by_id:
            raise ValueError(f"entry {test_id} like {like}: the first must be absent and the second present")
        source = by_id[like]
        added = {"id": test_id, "finding": source["finding"], "proof": {"plants": list(source["proof"]["plants"])}}
        out["changed"].insert(out["changed"].index(source) + 1, added)
    for test_id, into in sorted(changes.get("into", {}).items()):
        if test_id not in by_id or "into" in by_id[test_id]:
            raise ValueError(f"entry {test_id} is absent from the committed map or has successors already")
        by_id[test_id]["into"] = list(into)
    return out


def corrected_copies(sha: str, table: dict) -> tuple[dict[str, str], list[str]]:
    """(each committed path's corrected text, findings) of one CORRECTED_PLANTS row. A copy whose data is not the
    committed file's with exactly the listed changes is a finding, and the commit is judged on nothing."""
    contents: dict[str, str] = {}
    findings: list[str] = []
    for key, folder, directory, make in (
        ("plants", PLANT_FILES, "plants", corrected_plants),
        ("map", MAPS, "maps", corrected_map),
    ):
        if key not in table:
            continue
        committed, fixed = f"{folder}{table['name']}.json", f".github/reproof/{directory}/{table['name']}.json"
        with open(fixed, encoding="utf-8") as f:
            text = f.read()
        try:
            want = make(json.loads(blob(sha, committed)), table[key])
            if json.loads(text) != want:
                findings.append(f"corrected copy {fixed} differs from {committed} in more than its listed fields")
        except (ValueError, KeyError, TypeError) as e:
            findings.append(f"corrected copy {fixed}: {type(e).__name__}: {e}")
        contents[committed] = text
    return contents, findings


# Commits at which a gate test is red in the middle of their pull request and green again at a later commit of the same
# pull request, by commit: (span start, span end, why). The start is the parent of the first commit the test is red at;
# the end is the commit that turns it green. The span's testlist runs once per shard and counts for every commit of the
# table that it holds.
SPAN = {
    "22b013fa": (
        "e0b28d72c5e91b86ff797a2f7b1e091df3fdfdee",
        "9d299dbb96800a1df5251f59e8748b0f503f6869",
        "PR #107: 22b013fa moves the determinism row's proofs out of the tripwire driver and the law's case counts"
        " trail it, so gate.runner.tests.test_instruments_pin.RealTree.test_the_real_tree_holds_its_teeth is red"
        " until 9d299dbb moves the counts and floors",
    ),
}


TOPICS = "gate/testtopics.json"
# The test module that pins the number of topics; a topic removed moves its pin down by one.
TOPIC_COUNT = "gate/runner/tests/test_testnames_schema.py"
COUNT_LINE = re.compile(r"^APPROVED_COUNT = (\d+)$", re.M)
# Commits at which a gate test is red because they leave a topic naming no tracked file, and a later commit of the same
# pull request removes the topic, by commit: (the red sides, the topic, the later commit, why). Each red side is proven
# on a stand-in: its tree with the topic's line removed from gate/testtopics.json exactly as the later commit removes
# it, and the topic count pin one lower. The map proofs run on the commit itself; testlist runs on the two sides with
# each red side replaced by its stand-in.
_GO_ROWS = (
    "go_rows",
    "3f404c5e2fb797155ec5a004162be22ec251e792",
    "PR #105: d87a5280 renames gate/runner/tests/support_go_rows.py to support_rows_go.py and leaves the go_rows topic"
    " naming no tracked file, so gate.bench.tests.test_testledger.TreeNames.test_every_topic_names_a_tracked_test_file"
    " is red until 3f404c5e drops the topic",
)
LATER_FIX = {
    "d87a5280": (("after",), *_GO_ROWS),
    "9944aa50": (("before", "after"), *_GO_ROWS),
}


def later_fix_contents(side: str, word: str, fix: str) -> tuple[dict[str, str], list[str]]:
    """(the stand-in's contents, findings) for one red side: gate/testtopics.json without the line the later commit
    removes for the topic, and the topic count pin one lower. A finding leaves the side unproven."""
    removed = [
        ln[1:]
        for ln in git("diff", f"{fix}^", fix, "--", TOPICS).splitlines()
        if ln.startswith("-") and not ln.startswith("---") and f'"word": "{word}"' in ln
    ]
    if len(removed) != 1:
        return {}, [f"later fix {fix[:8]} removes {len(removed)} lines of topic {word}, not one"]
    text = blob(side, TOPICS)
    line = removed[0] + "\n"
    if text.count(line) != 1:
        return {}, [f"{side[:8]}:{TOPICS} holds the line {fix[:8]} removes {text.count(line)} times, not once"]
    topics = text.replace(line, "", 1)
    real, fixed = json.loads(text), json.loads(topics)
    kept = [t for t in real["topics"] if t.get("word") != word]
    if fixed != {**real, "topics": kept} or len(kept) != len(real["topics"]) - 1:
        return {}, [f"{side[:8]}: the stand-in's topics are not the real ones without {word}"]
    pin = blob(side, TOPIC_COUNT)
    counts = COUNT_LINE.findall(pin)
    if counts != [str(len(real["topics"]))]:
        return {}, [f"{side[:8]}:{TOPIC_COUNT} pins {counts}, not the {len(real['topics'])} topics it holds"]
    pin = COUNT_LINE.sub(f"APPROVED_COUNT = {len(kept)}", pin, count=1)
    return {TOPICS: topics, TOPIC_COUNT: pin}, []


def later_fix_differs(side: str, standin: str) -> list[str]:
    """Findings when the stand-in differs from its side in more than the topic's one line and the count pin's."""
    numstat = sorted(git("diff", "--numstat", side, standin).splitlines())
    if numstat != [f"0\t1\t{TOPICS}", f"1\t1\t{TOPIC_COUNT}"]:
        return [f"stand-in {standin[:8]} differs from {side[:8]} in {numstat}"]
    return []


def added_maps(sha: str) -> list[str]:
    """The rename maps the commit adds, in the order git lists them."""
    changed = git("diff", "--name-status", f"{sha}^", sha).splitlines()
    return [ln.split("\t")[-1] for ln in changed if ln[0] == "A" and ln.split("\t")[-1].startswith(MAPS)]


def entry(table: dict, sha: str):
    """The table's value for the commit whose sha starts with one of its keys, or None."""
    return next((v for k, v in table.items() if sha.startswith(k)), None)


def blob(ref: str, path: str) -> str:
    """The file's bytes at ref, decoded so that encoding it again gives the same bytes."""
    done = subprocess.run(["git", "show", f"{ref}:{path}"], capture_output=True, check=False)
    if done.returncode:
        raise SystemExit(f"git show {ref}:{path}: {done.stderr.decode(errors='replace').strip()}")
    return done.stdout.decode("utf-8", errors="surrogateescape")


def stand_in(sha: str, parent: str, contents: dict[str, str]) -> str:
    """A commit on parent whose tree is sha's with each named file's content replaced, carrying sha's message,
    author and committer: the commit as it would be with only those files different."""
    with tempfile.TemporaryDirectory() as tmp:
        env = {**os.environ, "GIT_INDEX_FILE": os.path.join(tmp, "index")}

        def plumb(argv: list[str], data: bytes = b"") -> str:
            done = subprocess.run(["git", *argv], input=data, capture_output=True, env=env, check=False)
            if done.returncode:
                raise SystemExit(f"git {' '.join(argv)}: {done.stderr.decode(errors='replace').strip()}")
            return done.stdout.decode().strip()

        plumb(["read-tree", sha])
        for path, text in sorted(contents.items()):
            mode = plumb(["ls-tree", sha, "--", path]).split(" ")[0] or "100644"
            obj = plumb(["hash-object", "-w", "--stdin"], text.encode("utf-8", errors="surrogateescape"))
            plumb(["update-index", "--cacheinfo", f"{mode},{obj},{path}"])
        tree = plumb(["write-tree"])
        fields = git("log", "-1", "--format=%an%x00%ae%x00%aI%x00%cn%x00%ce%x00%cI", sha).split("\0")
        for key, value in zip(
            ("AUTHOR_NAME", "AUTHOR_EMAIL", "AUTHOR_DATE", "COMMITTER_NAME", "COMMITTER_EMAIL", "COMMITTER_DATE"),
            fields,
            strict=True,
        ):
            env[f"GIT_{key}"] = value
        raw = subprocess.run(["git", "cat-file", "commit", sha], capture_output=True, check=True).stdout
        return plumb(["commit-tree", tree, "-p", parent, "-F", "-"], raw.split(b"\n\n", 1)[1])


def put_back(
    sha: str, parent: str, table: dict[str, list], comment_only, astequal_plain, make_stand_in=None
) -> tuple[list[str], list[str]]:
    """(notes, log) of the put-back proof of a rename made by hand. make_stand_in (stand_in by default) makes the
    commit astequal judges when a file differs in layout only."""
    notes: list[str] = []
    log: list[str] = []
    renamed = {new: old for new, old in table.get("files", [])}
    names = [(re.compile(rf"(?<![A-Za-z0-9_]){re.escape(new)}(?![A-Za-z0-9_])"), old) for new, old in table["names"]]
    restored: dict[str, str] = {}
    layout: list[str] = []
    seen: set[str] = set()
    for ln in sorted(git("diff", "--name-status", "--find-renames", parent, sha).splitlines()):
        status, *paths = ln.split("\t")
        new = paths[-1]
        old = renamed.get(new, new)
        if status.startswith("R") and (len(paths) != 2 or paths[0] != old):
            notes.append(f"put-back: {ln!r} is no listed rename")
            continue
        if status != "M" and not status.startswith("R"):
            notes.append(f"put-back: {ln!r} neither changes nor renames a file")
            continue
        seen.add(new)
        if new in table.get("comments", []):
            finding = comment_only(parent, sha, new)
            log.append(f"put-back {new}: {finding or 'comment-only'}")
            if finding:
                notes.append(f"put-back: {new} is not comment-only: {finding}")
            continue
        text = blob(sha, new)
        for pattern, name in names:
            text = pattern.sub(name, text)
        for path_new, path_old in renamed.items():
            text = text.replace(path_new, path_old)
        restored[new] = text
        if text == blob(parent, old):
            log.append(f"put-back {new}: the parent's {old} byte for byte")
        elif new in table.get("layout", []):
            layout.append(new)
        else:
            diff = next(
                (
                    i
                    for i, (a, b) in enumerate(zip(text.splitlines(), blob(parent, old).splitlines(), strict=False), 1)
                    if a != b
                ),
                None,
            )
            notes.append(f"put-back: {new} with the old names put back differs from the parent's {old} (line {diff})")
    missing = sorted(set(renamed) - seen)
    if missing:
        notes.append(f"put-back: listed renames the commit does not make: {', '.join(missing)}")
    if layout and not notes:
        standin = (make_stand_in or stand_in)(sha, parent, restored)
        code, out = astequal_plain(parent, standin)
        log += [
            f"$ astequal {parent[:8]} {standin[:8]} (the put-back stand-in; {', '.join(layout)} differ in layout)",
            out,
            f"exit {code}",
        ]
        if code:
            notes.append(f"put-back: astequal plain mode on the stand-in exit {code}: {last(out)}")
    return notes, log


HAND_CHECKED = re.compile(
    r"named for what (they are, GROUPED_KEYS and|it is, SECOND_DRIVER)|is memoryRecording, and the recorder"
    r"|is built by db_entry, named for what it makes|start it with the rows' own flags, so a"
)
COORDINATOR = (
    r"^\.github/workflows/nightly\.yml$",
    r"^tools/importcheck/rules\.json$",
    r"^gate/bench/testledger\.py$",
    r"^gate/runner/rows/semantics\.py$",
)


def run(argv: list[str], cwd: str, env: dict[str, str], timeout: int = 9000) -> tuple[int, str]:
    try:
        done = subprocess.run(
            argv,
            cwd=cwd,
            env=env,
            capture_output=True,
            text=True,
            timeout=timeout,
            check=False,
        )
    except subprocess.TimeoutExpired:
        return 124, f"timed out after {timeout} s"
    return done.returncode, (done.stdout + done.stderr).strip()


def git(*args: str) -> str:
    done = subprocess.run(["git", *args], capture_output=True, text=True, check=False)
    if done.returncode:
        raise SystemExit(f"git {' '.join(args)}: {done.stderr.strip()}")
    return done.stdout.strip()


def pinned(name: str, binary: str) -> str:
    found = sorted(glob.glob(os.path.expanduser(f"~/.cache/vorsar/cep/tools/{name}-*/bin/{binary}")))
    # A machine that keeps its tools may hold an earlier build of the same version; tools.json names the pinned one's digest.
    with open("tools.json", encoding="utf-8") as f:
        pins = f.read()
    found = [p for p in found if p.split("/")[-3].rsplit("-", 1)[-1] in pins]
    if len(found) != 1:
        raise SystemExit(f"pinned {name}: {found}")
    return found[0]


def _ids(data: dict) -> list[str]:
    """Every test id a map names: removed, changed and its into, and each literal's tests."""
    found = [e.get("id", "") for e in data.get("removed", []) + data.get("changed", [])]
    found += [i for e in data.get("changed", []) for i in e.get("into", [])]
    found += [i for e in data.get("literals", []) for i in (e.get("test") or [])]
    return [i for i in found if isinstance(i, str)]


def proofs_for(data: dict) -> tuple[bool, bool]:
    """(run astequal, run renamecheck) for a map, read from its own entries; kept, checked and other edits name
    files of either language and decide nothing."""
    edits = data.get("edits", [])
    if (
        set(data) <= {"schema", "commit", "edits", "checked", "kept"}
        and edits
        and all(e.get("file") == "gate/nets.json" for e in edits)
    ):  # a re-anchor: astequal judges the Go fields and names the py ones, renamecheck judges the py ones
        return True, any(e.get("field") == "py" for e in edits)
    files = [p for pair in data.get("files", []) for p in (pair if isinstance(pair, list) else pair.values())]
    # A map that renames Go objects or Go files is astequal's even where its literals sit in Python files: astequal
    # checks those edits as text.
    go_content = bool(data.get("go")) or any(str(p).endswith(".go") for p in files)
    moves = data.get("moves", [])
    python = (
        bool(data.get("py"))
        or any(str(p).endswith(".py") for p in files)
        or any(
            "/" not in str(m.get("from", "/"))
            and str(m.get("from", "")) not in (".", "..")
            and "." in str(m.get("from", ""))
            for m in moves
        )
        or any(i.startswith("py:") for i in _ids(data))
        or not go_content
        and bool(data.get("literals"))
        and all(str(x.get("file", "")).endswith(".py") for x in data["literals"])
    )
    return not python or go_content, python


def last(out: str) -> str:
    return out.splitlines()[-1][:300] if out else ""


def plant_entries(data: dict) -> list[dict]:
    """The map's changed and removed entries whose proof lists plant files."""
    return [
        e
        for kind in ("changed", "removed")
        for e in data.get(kind, [])
        if isinstance(e, dict) and "plants" in (e.get("proof") or {})
    ]


def plant_maps(sha: str) -> list[str]:
    """The maps the commit adds that list plant files, in the order git lists them."""
    found = []
    for path in added_maps(sha):
        try:
            data = json.loads(git("show", f"{sha}:{path}"))
        except ValueError:
            found.append(path)  # an unreadable map is judged, and refused, by plants.py
            continue
        if isinstance(data, dict) and plant_entries(data) or not isinstance(data, dict):
            found.append(path)
    return found


PLANTS = ".github/reproof/plants.py"


def recorded_lost(sha: str, corrected: bool) -> tuple[int, list[str]] | None:
    """(run, testlist's `lost` lines) an earlier run of this mode read for the commit, or None: they are used only when
    that run's tools were this one's, since neither the commit nor testlist has changed then. A commit judged on
    corrected copies is found by its stand-in, whose hash is its content's: a copy changed since has another."""
    path = ".github/reproof/lost.json"
    if not os.path.exists(path):
        return None
    with open(path, encoding="utf-8") as f, open(".github/reproof/config.json", encoding="utf-8") as g:
        kept, config = json.load(f), json.load(g)
    held = kept["stand_ins"] if corrected else kept
    lines = held["commits"].get(sha)
    return None if lines is None or kept["tools"] != config["tools"] else (held["run"], lines)


def plants_mode(args, mine, head, proof, astequal, py, env, execute, make_stand_in, planned, note) -> int:
    """--plants: for each commit, each added map listing plant files is judged by plants.py against the commit's
    units (for a Go entry, the astequal -renames proof's unit lines). Returns the count of bad commits."""
    bad = 0
    for sha in mine:
        planned.clear()
        parent = git("rev-parse", f"{sha}^")
        subject = git("log", "-1", "--format=%s", sha)
        maps = plant_maps(sha)
        notes: list[str] = []
        log: list[str] = []
        proved = sha
        corrected = entry(CORRECTED, sha)
        if corrected:
            # The committed map's stale row numbers would fail astequal; its corrected copy differs only in them.
            committed, fixed = corrected
            with open(fixed, encoding="utf-8") as f:
                proved = make_stand_in(sha, parent, {committed: f.read()})
            log.append(f"a map a later rebase made stale: judged on stand-in {proved} with {fixed} as {committed}")
        said_of = ""
        recorded = entry(CORRECTED_PLANTS, sha)
        if recorded:
            contents, refused = corrected_copies(sha, recorded)
            if not refused:
                proved = make_stand_in(sha, parent, contents)
                differ = sorted(contents) if args.plan else sorted(git("diff", "--name-only", sha, proved).splitlines())
                if differ != sorted(contents):
                    refused = [f"stand-in {proved[:8]} differs from the commit in {differ}, not in {sorted(contents)}"]
            if refused:
                notes += refused
                maps = []
                said_of = f" [corrected copies of {recorded['name']}.json refused: nothing judged]"
            else:
                log.append(f"corrected copies, stand-in {proved}: {', '.join(sorted(contents))}: {recorded['why']}")
                said_of = f" [judged on corrected copies of {recorded['name']}.json: {recorded['why']}]"
        if not maps:
            log.append("adds no map that lists plant files: nothing to compare" if not notes else "nothing judged")
        lost_file = "-"
        read = recorded_lost(proved if recorded else sha, bool(recorded)) if maps else None
        if read is not None:
            lost_file = os.path.join(args.logs or "<logs>", f"{sha[:8]}.lost.txt")
            log.append(f"lost subtests: the {len(read[1])} run {read[0]} read with these tools, its testlist exit 0")
            if not args.plan:
                with open(lost_file, "w", encoding="utf-8") as f:
                    f.write("".join(f"{ln}\n" for ln in read[1]))
        elif maps:
            # The changed tests' lost subtests are testlist's `lost` lines, under every map the commit adds.
            argv = [py, "-I", "-B", f"{proof}/gate/bench/testlist.py", parent, proved]
            for path in added_maps(sha):
                argv += ["--map", path]
            code, out = execute(argv, os.getcwd(), env)
            log += [f"$ testlist {parent[:8]} {proved[:8]}", out, f"exit {code}"]
            if code == 2:
                notes.append(f"testlist exit 2, its lost subtests unread: {last(out)}")
            lost_file = os.path.join(args.logs or "<logs>", f"{sha[:8]}.lost.txt")
            if not args.plan:
                with open(lost_file, "w", encoding="utf-8") as f:
                    f.write("".join(f"{ln}\n" for ln in out.splitlines() if ln.startswith("testlist: lost ")))
        for path in maps:
            data = json.loads(git("show", f"{sha}:{path}") or "null")
            entries = plant_entries(data if isinstance(data, dict) else {})
            go = any(str(e.get("id", "")).startswith("go:") for e in entries)
            lines_file = "-"
            if go:
                argv = [astequal, "-renames", path, parent, proved]
                code, out = execute(argv, os.getcwd(), env)
                log += [f"$ astequal {' '.join(argv[-3:])}", out, f"exit {code}"]
                if code:
                    notes.append(f"{os.path.basename(path)}: astequal exit {code}, its unit lines unread: {last(out)}")
                    continue
                lines_file = os.path.join(args.logs or "<logs>", f"{sha[:8]}-{os.path.basename(path)}.astequal.txt")
                if not args.plan:
                    with open(lines_file, "w", encoding="utf-8") as f:
                        f.write(out + "\n")
            argv = [py, "-I", "-B", PLANTS, proof, parent, proved, head, path, lines_file, lost_file]
            if recorded:
                # Each corrected plant must name a check of the change; plants.py says which, or a finding.
                moved = [k for k, v in recorded.get("plants", {}).items() if "dropped" not in v]
                argv.append(",".join(moved) or "-")
            code, out = execute(argv, os.getcwd(), env)
            log += [f"$ plants {path}", out, f"exit {code}"]
            if code:
                said = [
                    ln
                    for ln in out.splitlines()
                    if not re.match(r"^(changed|removed) \S+( \(with [^)]*\))?: olds \d+ news \d+; units ", ln)
                    and not re.match(r"^corrected \S+: \S+ is a (touched|kept|lost|added) check of ", ln)
                ]
                notes += [f"{os.path.basename(path)}: {ln}" for ln in said[:-1]] or []
                notes.append(f"{os.path.basename(path)}: plants exit {code}: {last(out)}")
        bad += bool(notes)
        if args.plan:
            told = [ln for ln in log if not (ln.startswith("$ ") or ln == note or re.fullmatch(r"exit \d+", ln))]
            print(
                f"{sha[:8]} {'   ' if not notes else 'BAD'} {subject[:90]}{said_of}"
                + "".join(f"\n    # {t}" for t in told)
                + "".join(f"\n    $ {shlex.join(argv)}" for argv in planned)
                + "".join(f"\n    {n}" for n in notes),
                flush=True,
            )
            continue
        with open(os.path.join(args.logs, f"{sha[:8]}.plants.txt"), "w", encoding="utf-8") as f:
            f.write(f"{sha} {subject}\n" + "\n".join(log) + "\n")
        print(
            f"{sha[:8]} {'ok ' if not notes else 'BAD'} {subject[:90]}{said_of}" + "".join(f"\n    {n}" for n in notes),
            flush=True,
        )
    return bad


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--shard", type=int, default=0)
    parser.add_argument("--shards", type=int, default=1)
    parser.add_argument("--logs", default="", help="the directory each commit's log is written to (not with --plan)")
    parser.add_argument("--only", default="", help="comma-separated sha prefixes: run just those commits")
    parser.add_argument("--plan", action="store_true", help="print every command the harness would run; run none")
    parser.add_argument(
        "--plants",
        action="store_true",
        help="compare each plant-backed entry's units with its plant files and exceptions, only for the commits "
        "whose added maps list plant files",
    )
    args = parser.parse_args()
    if not args.plan and not args.logs:
        parser.error("--logs is required unless --plan")
    if not args.plan:
        os.makedirs(args.logs, exist_ok=True)
    with open(".github/reproof/config.json", encoding="utf-8") as f:
        config = json.load(f)
    # config.json's "plants": true selects the plants mode where the workflow's command line cannot.
    args.plants = args.plants or config.get("plants") is True
    py, go = pinned("python-3.15.2", "python3.15"), pinned("go-go1.27.5", "go")
    env = {
        **os.environ,
        "PATH": os.pathsep.join([os.path.dirname(go), os.path.dirname(py), os.environ["PATH"]]),
    }
    temp = os.environ.get("RUNNER_TEMP", "/tmp")
    proof, astequal = os.path.join(temp, "proof"), os.path.join(temp, "astequal")
    planned: list[list[str]] = []  # under --plan, the commands of the commit at hand, in the order they would run
    note = "(planned, not run)"

    def execute(argv: list[str], cwd: str, env: dict[str, str], timeout: int = 9000) -> tuple[int, str]:
        """run, or under --plan the command recorded and nothing run: exit 0, so the plan follows a passing path."""
        if args.plan:
            planned.append(argv)
            return 0, note
        return run(argv, cwd, env, timeout)

    # Under --plan no stand-in commit is made; the commands name the commit they would run on.
    make_stand_in = (lambda s, p, c: f"<stand-in of {s[:8]}>") if args.plan else stand_in
    setup = [
        ["git", "worktree", "prune"],
        ["git", "worktree", "add", "-q", "--force", "--detach", proof, config["tools"]],
    ]
    if args.plan:
        print(f"plan: tools {config['tools'][:8]}; no command below runs")
        print("".join(f"$ {shlex.join(argv)}\n" for argv in setup), end="")
        print(f"$ (in {proof}) {shlex.join([go, 'build', '-o', astequal, './tools/astequal'])}")
    else:
        # A machine that keeps its checkout still lists the job before's worktree, whose directory is gone.
        for argv in setup:
            git(*argv[1:])
        code, out = run([go, "build", "-o", astequal, "./tools/astequal"], proof, env)
        if code:
            raise SystemExit(f"building astequal: {out}")
    head = git("rev-parse", "HEAD^")
    commits = git("rev-list", "--reverse", f"{config['base']}..{head}").split()
    # Under --plants only the commits whose added maps list plant files are judged, so the shards split those.
    selected = [c for c in commits if plant_maps(c)] if args.plants else commits
    mine = selected[args.shard :: args.shards]
    if args.only:
        prefixes = args.only.split(",")
        mine = [c for c in commits if any(c.startswith(p) for p in prefixes)]
        unmatched = [p for p in prefixes if sum(c.startswith(p) for c in commits) != 1]
        if unmatched:
            raise SystemExit(f"--only: prefixes naming no commit, or more than one, in the range: {unmatched}")
    among = f" (of {len(commits)}, those adding maps that list plants)" if args.plants else ""
    tools = config["tools"][:8]
    print(f"shard {args.shard}/{args.shards}: {len(mine)} of {len(selected)} commits{among}; tools {tools}")
    if args.plants:
        bad = plants_mode(args, mine, head, proof, astequal, py, env, execute, make_stand_in, planned, note)
        print(f"shard {args.shard}: {len(mine)} commits, {bad} bad (plants)")
        return 0 if not bad else 1
    bad = 0
    spans: dict[tuple[str, str], tuple[int, str]] = {}  # each span's testlist (exit, output), once per shard
    for sha in mine:
        planned.clear()
        parent = git("rev-parse", f"{sha}^")
        subject = git("log", "-1", "--format=%s", sha)
        changed = git("diff", "--name-status", parent, sha).splitlines()
        maps = added_maps(sha)
        notes: list[str] = []
        log: list[str] = []
        # The commit the map proofs run on: the commit itself, or its stand-in with a corrected map.
        proved = sha
        corrected, table, why = entry(CORRECTED, sha), entry(PUT_BACK, sha), entry(TEST_ONLY, sha)
        if corrected:
            committed, fixed = corrected
            with open(fixed, encoding="utf-8") as f:
                proved = make_stand_in(sha, parent, {committed: f.read()})
            differ = [committed] if args.plan else git("diff", "--name-only", sha, proved).splitlines()
            log.append(f"a map a later rebase made stale: proven on stand-in {proved} with {fixed} as {committed}")
            if differ != [committed] or committed not in maps:
                notes.append(f"stand-in {proved[:8]} differs from the commit in {differ}, not only in {committed}")
                maps = []
        if table is not None:
            maps = []

            def comment_only(before: str, after: str, p: str) -> str:
                code, out = execute([py, "-I", "-B", "-c", COMMENT_ONLY, proof, before, after, p], os.getcwd(), env)
                return "" if code == 0 else (last(out) or f"exit {code}")

            found, lines = put_back(
                sha,
                parent,
                table,
                comment_only,
                lambda a, b: execute([astequal, a, b], os.getcwd(), env),
                make_stand_in,
            )
            notes += found
            log += ["a rename made by hand, proven by putting the old names back", *lines]
        elif why is not None:
            maps = []
            paths = git("diff", "--name-only", "--no-renames", parent, sha).splitlines()
            log.append(f"a review fix that changes a test on purpose (PR #{why[0]}): {why[1]}")
            log += [f"test path: {p}" for p in paths]
            others = [p for p in paths if not any(re.search(t, p) for t in TEST_PATH)]
            if others or not paths:
                notes.append(f"a test-only review fix changes paths that are no test paths: {others or 'none changed'}")
        for path in maps:
            # Under --plan the stand-in is not made, so a corrected map's entries are read from the commit.
            data = json.loads(git("show", f"{sha if args.plan else proved}:{path}"))
            if data.get("commit") != subject:
                notes.append(f"{os.path.basename(path)}: its commit field is not the subject")
            go_proof, py_proof = proofs_for(data)
            runs = [[astequal, "-renames", path, parent, proved]] if go_proof else []
            if py_proof:
                runs.append(
                    [
                        py,
                        "-I",
                        "-B",
                        f"{proof}/gate/bench/renamecheck.py",
                        path,
                        parent,
                        proved,
                    ]
                )
            for argv in runs:
                code, out = execute(argv, os.getcwd(), env)
                tool = "astequal" if argv[0] == astequal else "renamecheck"
                log += [f"$ {tool} {' '.join(argv[-3:])}", out, f"exit {code}"]
                if code:
                    notes.append(f"{os.path.basename(path)}: {tool} exit {code}: {last(out)}")
        # The two sides testlist compares: the parent and the commit, or a red side's stand-in.
        before, after = parent, proved
        later = entry(LATER_FIX, sha)
        if later:
            sides, word, fix, reason = later
            log.append(f"a gate test red until a later commit of its pull request: {reason}")
            for side in sides:
                real = parent if side == "before" else sha
                contents, found = later_fix_contents(real, word, fix)
                notes += found
                if found:
                    continue
                standin = make_stand_in(real, git("rev-parse", f"{real}^"), contents)
                notes += [] if args.plan else later_fix_differs(real, standin)
                log.append(f"{side} side {real[:8]} proven on stand-in {standin}: without topic {word}, as {fix[:8]}")
                before, after = (standin, after) if side == "before" else (before, standin)
            if not maps:
                notes.append("a later-fix commit adds no map")
        span = entry(SPAN, sha)
        if span:
            # The commit's own testlist would be red: the test it breaks is fixed later in its pull request. One
            # testlist over the span judges it instead, under every map the span's commits add; testlist composes
            # several maps in the order given, each reading the ids the earlier ones made.
            start, end, reason = span
            inside = git("rev-list", "--reverse", f"{start}..{end}").split()
            through = [p for c in inside for p in added_maps(c)]
            log += [
                f"a gate test red in the middle of its pull request, proven over the span {start[:8]}..{end[:8]}"
                f" ({len(inside)} commits): {reason}",
                f"span maps, in order: {', '.join(through) or 'none'}",
            ]
            stale = [
                c[:8]
                for c in inside
                if entry(CORRECTED, c) or entry(PUT_BACK, c) or entry(TEST_ONLY, c) or entry(LATER_FIX, c)
            ]
            if sha not in inside or sha == end or end not in commits:
                notes.append(f"span {start[:8]}..{end[:8]} does not hold {sha[:8]} before its end inside the range")
            elif stale:
                notes.append(f"span {start[:8]}..{end[:8]} holds commits no committed map proves: {', '.join(stale)}")
            else:
                if (start, end) in spans:
                    log.append("the span's testlist already ran in this shard; its verdict counts for this commit too")
                else:
                    argv = [py, "-I", "-B", f"{proof}/gate/bench/testlist.py", start, end]
                    for path in through:
                        argv += ["--map", path]
                    log.append(f"$ testlist {start[:8]} {end[:8]} (the span)")
                    spans[start, end] = execute(argv, os.getcwd(), env)
                code, out = spans[start, end]
                log += [out, f"exit {code}"]
                if code:
                    notes.append(f"span testlist {start[:8]}..{end[:8]} exit {code}: {last(out)}")
        elif later and notes:
            log.append("testlist not run: a red side has no stand-in")
        elif maps:
            argv = [py, "-I", "-B", f"{proof}/gate/bench/testlist.py", before, after]
            for path in maps:
                argv += ["--map", path]
            code, out = execute(argv, os.getcwd(), env)
            log += [f"$ testlist {before[:8]} {after[:8]}", out, f"exit {code}"]
            if code:
                notes.append(f"testlist exit {code}: {last(out)}")
        elif table is not None or why is not None or corrected:
            pass  # judged above
        elif TOOL_SUBJECT.match(subject):
            log.append("not a refactor (a tool, feature or coordinator commit): its pull request's gate judged it")
        elif reviewed(sha):
            log.append(f"read and accepted by a reviewer: {reviewed(sha)}")
        elif HAND_CHECKED.search(subject):
            log.append("a rename made by hand and checked by putting the old names back: no proof applies")
        elif any(ln.split("\t")[-1].endswith(".go") for ln in changed):
            code, out = execute([astequal, parent, sha], os.getcwd(), env)
            log += [f"$ astequal {parent[:8]} {sha[:8]}", out, f"exit {code}"]
            if code:
                notes.append(f"no map, astequal plain mode exit {code}: {last(out)}")
        elif any(ln.split("\t")[-1].endswith(".py") for ln in changed):
            paths = [ln.split("\t")[-1] for ln in changed if not ln.endswith(".md")]  # a document beside a comment
            changed = [ln for ln in changed if not ln.endswith(".md")]
            if HAND_CHECKED.search(subject):
                log.append("a rename made by hand and checked by putting the old names back: no proof applies")
            elif all(p.endswith(".py") and ln.split("\t")[0] == "M" for p, ln in zip(paths, changed, strict=True)):
                # a Python comment-only commit: each changed module differs only in comments and docstrings
                for p in paths:
                    code, out = execute([py, "-I", "-B", "-c", COMMENT_ONLY, proof, parent, sha, p], os.getcwd(), env)
                    log += [f"$ comment-only {p}", out, f"exit {code}"]
                    if code:
                        notes.append(f"no map, {p} is not comment-only: {last(out)}")
            elif COORDINATOR_SUBJECT.match(subject):
                log.append("a coordinator commit (law, row or import rule): the pull request's gate run judges it")
            else:
                notes.append("no map, and a Python file changed")
        bad += bool(notes)
        if args.plan:
            told = [ln for ln in log if not (ln.startswith("$ ") or ln == note or re.fullmatch(r"exit \d+", ln))]
            print(
                f"{sha[:8]} {'   ' if not notes else 'BAD'} {subject[:90]}"
                + "".join(f"\n    # {t}" for t in told)
                + "".join(f"\n    $ {shlex.join(argv)}" for argv in planned)
                + "".join(f"\n    {n}" for n in notes),
                flush=True,
            )
            continue
        with open(os.path.join(args.logs, f"{sha[:8]}.txt"), "w", encoding="utf-8") as f:
            f.write(f"{sha} {subject}\n" + "\n".join(log) + "\n")
        print(
            f"{sha[:8]} {'ok ' if not notes else 'BAD'} {subject[:90]}" + "".join(f"\n    {n}" for n in notes),
            flush=True,
        )
    outside: list[str] = []
    if args.shard == 0 and not args.only and not args.plan:
        paths = git("diff", "--name-only", config["base"], head).splitlines()
        coordinator = [p for p in paths if any(re.search(a, p) for a in COORDINATOR)]
        # A Go or Python file is proven by each commit that changes it, above. Any other file outside the test
        # paths may change only in tool, feature or coordinator commits, or in a reviewed one.
        judged: list[str] = []
        for p in paths:
            if any(re.search(a, p) for a in ALLOWED + COORDINATOR) or p.endswith((".go", ".py")):
                continue
            touching = git("log", "--format=%H %s", f"{config['base']}..{head}", "--", p).splitlines()
            if all(TOOL_SUBJECT.match(t.split(" ", 1)[1]) or reviewed(t) for t in touching):
                judged.append(p)
            else:
                outside.append(p)
        print(f"production unchanged: {'ok' if not outside else 'BAD ' + ', '.join(outside[:20])}")
        if judged:
            print(
                f"changed by tool, feature or coordinator commits only (their gates judged them): {', '.join(judged)}"
            )
        if coordinator:
            print(f"coordinator law files changed (owner-approved rows): {', '.join(coordinator)}")
    print(f"shard {args.shard}: {len(mine)} commits, {bad} bad")
    return 0 if not bad and not outside else 1


if __name__ == "__main__":
    sys.exit(main())
