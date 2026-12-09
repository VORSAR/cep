"""The nets list's loader: gate/nets.json's nets and retirements, every refusal named."""

import contextlib
import dataclasses
import faulthandler
import json
import os
import re
import resource
import shutil
import signal
import subprocess
import sys
import tempfile
import unittest
import unittest.mock

from gate import wait
from gate.bench import mutate, nets

FROM = "docs/sprints/s1-1c-7-plants/E1-C3.json#"
# The nets row's slowest recorded CI time, in seconds: its record's duration_ms in the dispatched nightlies
# 46222786584, 46229102774 and 46230451356 on e501a248 (593.6, 784.5 and 631.7 s), and the confirming nightly
# 46232497662 on 9e9fdf3c (639.9 s). Its --budget must be at least 3 x this (Budget).
SLOWEST_CI_NETS_S = 784.5


def find(**over):
    base = {
        "id": "g2-111",
        "from": FROM + "0",
        "file": "internal/runtime/handover.go",
        "find": "ErrRemoved",
        "replace": "ErrStarted",
        "test": "TestActivateRacingRemoveOfAnInactiveAppEitherWinsOrIsErrRemoved",
        "subtest": "a/b",
        "pkg": "internal/runtime",
        "timeout": "120s",
        "expect": "caught",
        "guards": "Activate on a removing app is refused with ErrRemoved",
    }
    base.update(over)
    return base


def patch(**over):
    base = {
        "id": "p-1",
        "from": "docs/sprints/s1-1c-7-plants/p.diff",
        "patch": "--- a/x\n+++ b/x\n",
        "test": "TestX",
        "timeout": "2m",
        "expect": "passes",
        "guards": "a tolerance",
    }
    base.update(over)
    return base


def py(**over):
    base = {
        "id": "py-1",
        "from": FROM + "1",
        "file": "gate/runner/timing.py",
        "find": "a",
        "replace": "b",
        "py": "gate.runner.tests.test_timing.Parses",
        "timeout": "60s",
        "expect": "caught",
        "guards": "the timing list's loader",
    }
    base.update(over)
    return base


def retired(**over):
    base = {"from": FROM + "9", "reason": "names no test"}
    base.update(over)
    return base


def doc(ns=(), rs=(), **top):
    body = {"schema": 1, "nets": list(ns), "retired": list(rs)}
    body.update(top)
    return json.dumps(body)


class Load(unittest.TestCase):
    def refused(self, text, message):
        with self.assertRaises(nets.LoadError) as caught:
            nets.parse(text)
        self.assertEqual(str(caught.exception), message)

    def test_a_valid_document_round_trips_in_file_order(self):
        re_net = find(id="re-1", **{"from": FROM + "2"}, reanchored=True)
        del re_net["subtest"]
        got = nets.parse(doc([find(), patch(), py(), re_net], [retired()]))
        self.assertEqual(
            got.nets[0],
            nets.Net(
                id="g2-111",
                source=FROM + "0",
                spec={
                    "file": "internal/runtime/handover.go",
                    "find": "ErrRemoved",
                    "replace": "ErrStarted",
                    "test": "TestActivateRacingRemoveOfAnInactiveAppEitherWinsOrIsErrRemoved",
                    "subtest": "a/b",
                    "pkg": "internal/runtime",
                },
                timeout="120s",
                expect="caught",
                guards="Activate on a removing app is refused with ErrRemoved",
                reanchored=False,
            ),
        )
        self.assertEqual([n.id for n in got.nets], ["g2-111", "p-1", "py-1", "re-1"])
        self.assertEqual(got.nets[1].spec, {"patch": "--- a/x\n+++ b/x\n", "test": "TestX"})
        self.assertEqual(got.nets[1].expect, "passes")
        self.assertEqual(
            got.nets[2].spec,
            {
                "file": "gate/runner/timing.py",
                "find": "a",
                "replace": "b",
                "py": "gate.runner.tests.test_timing.Parses",
            },
        )
        self.assertTrue(got.nets[3].reanchored)
        self.assertNotIn("reanchored", got.nets[3].spec)
        self.assertEqual(got.retired, ((FROM + "9", "names no test"),))
        for net in got.nets:
            with self.subTest(net=net.id):
                self.assertLessEqual(set(net.spec), mutate.PLAIN_KEYS)

    def test_spec_of_drops_the_nets_own_keys(self):
        self.assertEqual(nets.spec_of(patch(reanchored=True)), {"patch": "--- a/x\n+++ b/x\n", "test": "TestX"})

    def test_not_utf8_json(self):
        with self.assertRaises(nets.LoadError) as caught:
            nets.parse("{")
        self.assertTrue(str(caught.exception).startswith("nets.json: not UTF-8 JSON: "), caught.exception)

    def test_a_duplicate_key(self):
        self.refused('{"schema": 1, "schema": 1, "nets": [], "retired": []}', "nets.json: duplicate key 'schema'")

    def test_nan_and_infinity(self):
        for name in ("NaN", "Infinity", "-Infinity"):
            with self.subTest(name=name):
                self.refused(f'{{"schema": {name}, "nets": [], "retired": []}}', f"nets.json: {name} is not JSON")

    def test_the_top_level(self):
        message = "nets.json: the top level must be an object with exactly schema, nets, retired"
        for text in ("[]", '{"schema": 1, "nets": []}', doc(extra=1)):
            with self.subTest(text=text):
                self.refused(text, message)

    def test_schema(self):
        for value in (True, 2, "1", 1.0):
            with self.subTest(value=value):
                self.refused(doc(schema=value), "nets.json: schema must be 1")

    def test_lists(self):
        self.refused(doc(nets={}), "nets.json: nets must be a list")
        self.refused(doc(retired="x"), "nets.json: retired must be a list")

    def test_an_entry_not_an_object(self):
        self.refused(doc([find(), 3]), "nets.json: nets entry 1 is not an object")
        self.refused(doc([], [[]]), "nets.json: retired entry 0 is not an object")

    def test_unknown_keys(self):
        self.refused(doc([find(zeta=1, note="x")]), "nets.json: net g2-111: unknown keys ['note', 'zeta']")
        self.refused(doc([find(id=7, note="x")]), "nets.json: nets entry 0: unknown keys ['note']")
        self.refused(doc([], [retired(id="x")]), "nets.json: retired entry 0: unknown keys ['id']")

    def test_missing_keys(self):
        net = find()
        del net["guards"], net["timeout"]
        self.refused(doc([net]), "nets.json: net g2-111: missing ['guards', 'timeout']")
        net = find()
        del net["id"]
        self.refused(doc([net]), "nets.json: nets entry 0: missing ['id']")
        self.refused(doc([], [{"from": FROM + "1"}]), "nets.json: retired entry 0: missing ['reason']")

    def test_a_non_string(self):
        for key in ("from", "find", "pkg", "guards", "timeout", "expect"):
            with self.subTest(key=key):
                self.refused(doc([find(**{key: 1})]), f"nets.json: net g2-111: {key} must be a string")
        self.refused(doc([], [retired(reason=None)]), "nets.json: retired entry 0: reason must be a string")

    def test_expect(self):
        self.refused(doc([find(expect="red")]), "nets.json: net g2-111: expect must be caught or passes")

    def test_a_timeout_mutate_refuses(self):
        for value, said in (("10x", "is not a Go duration"), ("0s", "is not positive")):
            with self.subTest(value=value):
                self.refused(doc([find(timeout=value)]), f"nets.json: net g2-111: timeout {value!r} {said}")

    def test_reanchored_must_be_true(self):
        for value in (False, 1, "true"):
            with self.subTest(value=value):
                self.refused(
                    doc([find(reanchored=value)]), "nets.json: net g2-111: reanchored must be true when present"
                )

    def test_the_mutation(self):
        message = "nets.json: net g2-111: the mutation is file, find and replace, or patch"
        partial = find()
        del partial["replace"]
        neither = find()
        for key in ("file", "find", "replace"):
            del neither[key]
        for name, net in (("both", find(patch="x")), ("neither", neither), ("partial", partial)):
            with self.subTest(name=name):
                self.refused(doc([net]), message)

    def test_the_target(self):
        both = py(test="TestX")
        neither = py()
        del neither["py"]
        sub = py(subtest="a")
        cases = (
            (both, "the designated test is test or py: not both"),
            (neither, "the designated test is test or py: neither is given"),
            (sub, "subtest names a Go subtest: not with py"),
            (find(test="Fuzz"), "--test 'Fuzz' is not a top-level Test identifier"),
        )
        for net, said in cases:
            with self.subTest(said=said):
                self.refused(doc([net]), f"nets.json: net {net['id']}: {said}")
        self.refused(doc([py(pkg="gate")]), "nets.json: net py-1: pkg names a Go package: not with py")

    def test_an_id_twice(self):
        self.refused(doc([find(), patch(id="g2-111")]), "nets.json: net g2-111: the id is not unique")

    def test_an_id_not_one_printable_token(self):
        for value in ("", "a b", "a\tb", "a\x00"):
            with self.subTest(value=value):
                self.refused(doc([find(id=value)]), f"nets.json: net {value!r}: the id is not one printable token")

    def test_a_from_named_twice(self):
        self.refused(doc([find(), py(**{"from": FROM + "0"})]), f"nets.json: {FROM}0: named twice")
        self.refused(doc([find()], [retired(**{"from": FROM + "0"})]), f"nets.json: {FROM}0: named twice")

    def test_a_retirement_with_no_reason(self):
        for value in ("", "a\nb", "a\tb", "a b"):
            with self.subTest(value=value):
                self.refused(doc([], [retired(reason=value)]), f"nets.json: retired {FROM}9: no reason")

    def test_guards_one_line(self):
        for value in ("", "a\nb", "a\x07"):
            with self.subTest(value=value):
                self.refused(doc([find(guards=value)]), "nets.json: net g2-111: guards must be one line")

    def test_load_reads_a_file(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = os.path.join(tmp, "nets.json")
            with open(path, "w", encoding="utf-8") as f:
                f.write(doc([patch()], [retired()]))
            got = nets.load(path)
            self.assertEqual([n.id for n in got.nets], ["p-1"])
            self.assertEqual(got.retired, ((FROM + "9", "names no test"),))
            with open(path, "wb") as f:
                f.write(b'{"schema": 1, "nets": [], "retired": ["\xff"]}')
            with self.assertRaises(nets.LoadError) as caught:
                nets.load(path)
            self.assertTrue(str(caught.exception).startswith("nets.json: not UTF-8 JSON: "), caught.exception)

    def test_load_a_missing_path(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = os.path.join(tmp, "absent.json")
            with self.assertRaises(nets.LoadError) as caught:
                nets.load(path)
            self.assertEqual(str(caught.exception), f"nets.json: cannot read {path}: No such file or directory")


if __name__ == "__main__":
    unittest.main()


# (control, plant) -> (the verdict under expect "caught", the verdict under expect "passes"), written out by hand
# from the state table: no control is "not run", a control that is not green is "unjudged", no plant run is
# "not run", then the plant's outcome decides.
JUDGED = {
    (None, None): ("not run", "not run"),
    (None, "red"): ("not run", "not run"),
    (None, "green"): ("not run", "not run"),
    (None, "timeout"): ("not run", "not run"),
    (None, "invalid"): ("not run", "not run"),
    ("red", None): ("unjudged", "unjudged"),
    ("red", "red"): ("unjudged", "unjudged"),
    ("red", "green"): ("unjudged", "unjudged"),
    ("red", "timeout"): ("unjudged", "unjudged"),
    ("red", "invalid"): ("unjudged", "unjudged"),
    ("green", None): ("not run", "not run"),
    ("green", "red"): ("caught", "tolerance failed"),
    ("green", "green"): ("escaped", "passes"),
    ("green", "timeout"): ("timeout", "timeout"),
    ("green", "invalid"): ("invalid", "invalid"),
    ("timeout", None): ("unjudged", "unjudged"),
    ("timeout", "red"): ("unjudged", "unjudged"),
    ("timeout", "green"): ("unjudged", "unjudged"),
    ("timeout", "timeout"): ("unjudged", "unjudged"),
    ("timeout", "invalid"): ("unjudged", "unjudged"),
    ("invalid", None): ("unjudged", "unjudged"),
    ("invalid", "red"): ("unjudged", "unjudged"),
    ("invalid", "green"): ("unjudged", "unjudged"),
    ("invalid", "timeout"): ("unjudged", "unjudged"),
    ("invalid", "invalid"): ("unjudged", "unjudged"),
}


class Judge(unittest.TestCase):
    def test_every_control_plant_and_expect(self):
        cases = 0
        for (control, plant), (if_caught, if_passes) in sorted(JUDGED.items(), key=repr):
            for expect, word in (("caught", if_caught), ("passes", if_passes)):
                with self.subTest(control=control, plant=plant, expect=expect):
                    got = nets.judge(control, plant, expect)
                    self.assertEqual(got, nets.Verdict(word, word in ("caught", "passes")))
                    cases += 1
        self.assertEqual(cases, 50)

    def test_stale_overrides_everything(self):
        for control, plant, expect in (
            ("green", "red", "caught"),
            ("green", "green", "passes"),
            (None, None, "caught"),
            ("red", "green", "passes"),
        ):
            with self.subTest(control=control, plant=plant, expect=expect):
                self.assertEqual(nets.judge(control, plant, expect, stale="x.go moved"), nets.Verdict("stale", False))

    def test_a_bad_outcome_or_expect_is_a_programming_error(self):
        for control, plant, expect in (
            ("blue", "red", "caught"),
            ("green", "blue", "caught"),
            ("green", "red", "maybe"),
            ("green", "red", ""),
        ):
            with self.subTest(control=control, plant=plant, expect=expect), self.assertRaises(ValueError):
                nets.judge(control, plant, expect)

    def test_only_caught_and_passes_pass(self):
        self.assertEqual(
            nets.VERDICTS,
            (
                "caught",
                "passes",
                "escaped",
                "tolerance failed",
                "unjudged",
                "stale",
                "broken",
                "timeout",
                "invalid",
                "not run",
            ),
        )
        self.assertEqual(nets.PASSING, frozenset({"caught", "passes"}))
        self.assertEqual(nets.COVERING, frozenset({"caught", "passes", "escaped", "tolerance failed"}))
        self.assertTrue(nets.judge("green", "red", "caught").passed)
        self.assertTrue(nets.judge("green", "green", "passes").passed)
        self.assertFalse(nets.judge("green", "green", "caught").passed)
        self.assertFalse(nets.judge("green", "red", "passes").passed)


def entry(new, pkg):
    return mutate.Entry(id="n", changes=(), old=new, new=new, pkg=pkg, note="", timeout="2m")


class Lines(unittest.TestCase):
    def test_caught_and_passes(self):
        self.assertEqual(
            nets.line("g2-111", "caught", "./p TestX", FROM + "0", "2m", 3.94), "net g2-111 caught (3.9 s)"
        )
        self.assertEqual(nets.line("p-1", "passes", "./p TestX", FROM + "0", "2m", 12.0), "net p-1 passes (12.0 s)")

    def test_escaped_and_tolerance_failed(self):
        self.assertEqual(
            nets.line("g2-111", "escaped", "./p TestX/a", "d/e.json#0", "2m", 1.0),
            "net g2-111 escaped: ./p TestX/a passes with its plant from d/e.json#0",
        )
        self.assertEqual(
            nets.line("p-1", "tolerance failed", "./p TestX", "d/p.diff", "2m", 1.0),
            "net p-1 tolerance failed: ./p TestX fails with its plant from d/p.diff",
        )

    def test_timeout_and_invalid(self):
        self.assertEqual(
            nets.line("g2-111", "timeout", "./p TestX", "s", "120s", None),
            "net g2-111 timeout: ./p TestX ran past 120s with its plant",
        )
        self.assertEqual(
            nets.line("g2-111", "invalid", "a.b.C.test_d", "s", "2m", 1.0),
            "net g2-111 invalid: a.b.C.test_d is invalid with its plant (a build or import failure, a skip, or no run)",
        )

    def test_message_lines(self):
        for word in ("stale", "broken", "not run", "unjudged"):
            with self.subTest(word=word):
                self.assertEqual(
                    nets.line("g2-111", word, "./p TestX", "s", "2m", None, "the m"), f"net g2-111 {word}: the m"
                )
        self.assertEqual(
            nets.line("g2-111", "not run", "t", "s", "2m", None, "the budget ran out (3 s left, 9 s needed)"),
            "net g2-111 not run: the budget ran out (3 s left, 9 s needed)",
        )

    def test_control_reasons(self):
        self.assertEqual(nets.control_reason("./p TestX", "red", "2m"), "./p TestX fails without its plant")
        self.assertEqual(
            nets.control_reason("./p TestX", "timeout", "120s"), "./p TestX ran past 120s without its plant"
        )
        self.assertEqual(
            nets.control_reason("./p TestX/a", "invalid", "2m"),
            "./p TestX/a is invalid without its plant "
            "(no run, a skip, a build failure, or a subtest probe not counting one)",
        )
        self.assertEqual(
            nets.line(
                "g2-111", "unjudged", "./p TestX", "s", "2m", None, nets.control_reason("./p TestX", "red", "2m")
            ),
            "net g2-111 unjudged: ./p TestX fails without its plant",
        )

    def test_target_name(self):
        sub = entry(mutate.Target(test="TestBreakit", levels=("a", "b_c")), "internal/runtime")
        self.assertEqual(nets.target_name(sub), "./internal/runtime TestBreakit/a/b_c")
        top = entry(mutate.Target(test="TestBreakit"), "internal/runtime")
        self.assertEqual(nets.target_name(top), "./internal/runtime TestBreakit")
        python = entry(mutate.Target(py="gate.bench.tests.test_nets.Load.test_x"), "")
        self.assertEqual(nets.target_name(python), "gate.bench.tests.test_nets.Load.test_x")

    def test_summary_zeros_and_order(self):
        self.assertEqual(
            nets.summary({}, 0.0),
            "nets: caught 0, passes 0, escaped 0, tolerance failed 0, unjudged 0, stale 0, timeout 0, invalid 0, "
            "not run 0, broken 0; wall 0.0 s",
        )
        counts = {
            "broken": 10,
            "not run": 9,
            "invalid": 8,
            "timeout": 7,
            "stale": 6,
            "unjudged": 5,
            "tolerance failed": 4,
            "escaped": 3,
            "passes": 2,
            "caught": 1,
        }
        self.assertEqual(
            nets.summary(counts, 123.456),
            "nets: caught 1, passes 2, escaped 3, tolerance failed 4, unjudged 5, stale 6, timeout 7, invalid 8, "
            "not run 9, broken 10; wall 123.5 s",
        )

    def test_judge_covers_its_one_list_only_when_a_net_got_a_covering_verdict(self):
        # GATE_COVERED for --judge is 1 or 0: verdict.py wants it equal to the expected scope, gate/nets.json alone.
        self.assertEqual(nets.list_covered({"not run": 3, "unjudged": 2, "stale": 1, "broken": 1}), 0)
        self.assertEqual(nets.list_covered({}), 0)
        self.assertEqual(nets.list_covered({"not run": 3, "escaped": 1}), 1)
        self.assertEqual(nets.list_covered({"caught": 7, "passes": 9}), 1)

    def test_covered_sums_the_four(self):
        counts = {
            "caught": 1,
            "passes": 20,
            "escaped": 300,
            "tolerance failed": 4000,
            "unjudged": 50000,
            "stale": 50000,
            "broken": 50000,
            "timeout": 50000,
            "invalid": 50000,
            "not run": 50000,
        }
        self.assertEqual(nets.covered(counts), 4321)
        self.assertEqual(nets.covered({}), 0)


P_GO = "package p\n\nfunc Add(a, b int) int { return a + b }\n\nfunc Mul(a, b int) int { return a * b }\n"
P_TEST = (
    'package p\n\nimport "testing"\n\nfunc TestX(t *testing.T) {\n\tt.Run("a case", func(t *testing.T) {\n'
    '\t\tif Add(1, 2) != 3 {\n\t\t\tt.Fatal("bad")\n\t\t}\n\t})\n}\n'
)
M_T = (
    "from m.base import Far\n\n\nclass Base:\n    def inherited(self):\n        pass\n\n\n"
    "class Child(Base, Far):\n    level = 1\n\n    def own(self):\n        pass\n"
)
M_BASE = "class Far:\n    async def remote(self):\n        pass\n"
PATCH = (
    "--- a/p/p.go\n+++ b/p/p.go\n@@ -3 +3 @@\n-func Add(a, b int) int { return a + b }\n"
    "+func Add(a, b int) int { return a - b }\n"
)
REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(nets.__file__))))


def go_net(**over):
    base = {
        "id": "n1",
        "from": FROM + "0",
        "file": "p/p.go",
        "find": "a + b",
        "replace": "Mul(a, b)",
        "test": "TestX",
        "subtest": "a_case",
        "timeout": "60s",
        "expect": "caught",
        "guards": "Add adds",
    }
    base.update(over)
    return base


def git(root, *argv):
    subprocess.run(
        ["git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", *argv],
        cwd=root,
        stdin=subprocess.DEVNULL,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
        check=True,
    )


def write(root, path, text):
    full = os.path.join(root, path)
    os.makedirs(os.path.dirname(full), exist_ok=True)
    with open(full, "w", encoding="utf-8") as f:
        f.write(text)


class TestFunc(unittest.TestCase):
    """check 4a's reading of a Go test declaration."""

    def found(self, text):
        return [m[1] for m in nets._TEST_FUNC.finditer(text)]

    def test_an_aliased_testing_import_and_extra_spaces_are_found(self):
        self.assertEqual(self.found('import tst "testing"\n\nfunc TestX(t *tst.T) {\n}\n'), ["TestX"])
        self.assertEqual(self.found("func TestY( t  *testing.T ) {\n}\n"), ["TestY"])

    def test_a_lower_case_name_and_a_benchmark_parameter_are_not_tests(self):
        self.assertEqual(self.found("func TestA(t *testing.T) {\n}\n"), ["TestA"])  # the witness
        self.assertEqual(self.found("func Testx(t *testing.T) {\n}\n"), [])
        self.assertEqual(self.found("func TestX(b *testing.B) {\n}\n"), [])


class Anchors(unittest.TestCase):
    """The anchors' checks 1-5 on a tiny git repo of its own: one Go package p, one Python module m/t.py."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = os.path.realpath(tmp.name)
        for path, text in (("p/p.go", P_GO), ("p/p_test.go", P_TEST), ("m/t.py", M_T), ("m/base.py", M_BASE)):
            write(self.root, path, text)
        git(self.root, "init", "-q")
        git(self.root, "add", "-A")
        git(self.root, "commit", "-q", "-m", "world")

    def plant(self, ns, extra=()):
        """E1-C3.json from the nets' own mutations at their from indexes; gaps and extra are controls."""
        batch = [{"control": True}] * (1 + max([int(n["from"].rsplit("#", 1)[1]) for n in ns] + [len(extra) - 1]))
        for n in ns:
            batch[int(n["from"].rsplit("#", 1)[1])] = {k: n[k] for k in ("file", "find", "replace", "patch") if k in n}
        write(self.root, "docs/sprints/s1-1c-7-plants/E1-C3.json", json.dumps(batch))
        return [retired(**{"from": FROM + str(i)}) for i, e in enumerate(batch) if e.get("control")]

    def anchors(self, *ns, rs=None):
        """With rs None, the plants are the nets' own and every other entry is retired."""
        if rs is None:
            rs = self.plant(ns) if ns else []
        with contextlib.chdir(self.root):
            return nets.anchors(nets.parse(doc(ns, rs)), self.root)

    def edit(self, path, old, new):
        full = os.path.join(self.root, path)
        with open(full, encoding="utf-8") as f:
            text = f.read()
        self.assertIn(old, text)
        write(self.root, path, text.replace(old, new))

    def test_a_live_find_net_has_no_line(self):
        self.assertEqual(self.anchors(go_net()), [])

    def test_an_uncommitted_edit_under_the_find_text_is_stale(self):
        self.assertEqual(self.anchors(go_net()), [])
        self.edit("p/p.go", "a + b", "b + a")
        self.assertEqual(self.anchors(go_net()), ["net n1 stale: --find occurs 0 times in p/p.go, not exactly once"])

    def test_a_renamed_test_is_stale(self):
        self.assertEqual(self.anchors(go_net()), [])
        self.edit("p/p_test.go", "func TestX(", "func TestY(")
        self.assertEqual(self.anchors(go_net()), ["net n1 stale: TestX is declared in no _test.go file of ./p"])

    def test_a_lower_case_tail_is_no_test(self):
        self.edit("p/p_test.go", "func TestX(", "func Testx(")
        self.assertEqual(
            self.anchors(go_net(test="Testx", subtest="a")),
            ["net n1 stale: Testx is declared in no _test.go file of ./p"],
        )

    def test_a_renamed_subtest_literal_is_stale(self):
        self.assertEqual(self.anchors(go_net()), [])
        self.edit("p/p_test.go", '"a case"', '"b case"')
        self.assertEqual(self.anchors(go_net()), ["net n1 stale: subtest a_case is written in no _test.go file of ./p"])

    def test_a_subtest_written_as_one_literal_holding_a_slash_is_found(self):
        self.edit("p/p_test.go", '"a case"', '"repeat/escaped key"')
        self.assertEqual(self.anchors(go_net(subtest="repeat/escaped_key")), [])

    def test_a_nested_subtest_is_found_by_its_first_level(self):
        self.assertEqual(self.anchors(go_net(subtest="a_case/inner")), [])

    def test_a_renamed_slash_literal_is_still_stale(self):
        self.edit("p/p_test.go", '"a case"', '"again/escaped key"')
        self.assertEqual(
            self.anchors(go_net(subtest="repeat/escaped_key")),
            ["net n1 stale: subtest repeat is written in no _test.go file of ./p"],
        )

    def test_an_untracked_planted_file_is_stale(self):
        write(self.root, "p/new.go", P_GO)
        self.assertEqual(self.anchors(go_net(file="p/new.go")), ["net n1 stale: p/new.go is not tracked"])

    def test_an_untracked_path_returns_at_check_2_whatever_its_message(self):
        write(self.root, "p/new.go", P_GO)
        real, calls = nets.reader, []

        def fake_reader(root, tracked):
            read = real(root, tracked)

            def wrapped(path, label):
                calls.append((path, label))
                if path not in tracked:
                    raise nets.Untracked(f"{path} is outside git's index")
                return read(path, label)

            return wrapped

        with unittest.mock.patch.object(nets, "reader", fake_reader):
            got = self.anchors(go_net(file="p/new.go"))
        self.assertEqual(got, ["net n1 stale: p/new.go is outside git's index"])
        self.assertEqual(calls, [("p/new.go", "")])  # check 2 ran, and no check after it

    def test_a_patch_net_whose_file_was_renamed_is_stale(self):
        net = go_net(id="p1")
        for key in ("file", "find", "replace"):
            del net[key]
        net["patch"] = PATCH
        self.assertEqual(self.anchors(net), [])
        git(self.root, "mv", "p/p.go", "p/q.go")
        git(self.root, "commit", "-q", "-m", "rename")
        self.assertEqual(self.anchors(net), ["net p1 stale: p/p.go is not tracked"])

    def test_a_broken_patch_is_broken(self):
        net = go_net(id="p1")
        for key in ("file", "find", "replace"):
            del net[key]
        net["patch"] = "--- a/p/p.go\n"
        self.assertEqual(self.anchors(net), ["net p1 broken: --patch: a --- line without its +++ line"])

    def test_a_python_id_resolves_through_bases_and_a_missing_method_does_not(self):
        def net(ident):
            return go_net(file="m/t.py", find="level = 1", replace="level = 2", test=None, subtest=None, py=ident)

        def clean(n):
            return {k: v for k, v in n.items() if v is not None}

        for ident in ("m.t.Child", "m.t.Child.own", "m.t.Child.level", "m.t.Child.inherited", "m.t.Child.remote"):
            with self.subTest(ident):
                self.assertEqual(self.anchors(clean(net(ident))), [])
        for ident in ("m.t.Child.missing", "m.t.Nobody", "m.t.Child.own.deeper", "m.u.Child"):
            with self.subTest(ident):
                self.assertEqual(self.anchors(clean(net(ident))), [f"net n1 stale: {ident} does not resolve"])

    def test_a_renamed_replace_only_identifier_never_stales_the_net(self):
        self.assertEqual(self.anchors(go_net()), [])
        self.edit("p/p.go", "func Mul(", "func Times(")
        self.assertEqual(self.anchors(go_net()), [])

    def test_find_equal_to_replace_is_broken(self):
        self.assertEqual(
            self.anchors(go_net(replace="a + b")), ["net n1 broken: a plant that changes nothing: find equals replace"]
        )

    def test_one_line_per_net_in_file_order(self):
        self.edit("p/p_test.go", "func TestX(", "func TestY(")
        got = self.anchors(go_net(id="z", replace="a + b"), go_net(id="a", **{"from": FROM + "1"}))
        self.assertEqual(
            got,
            [
                "net z broken: a plant that changes nothing: find equals replace",
                "net a stale: TestX is declared in no _test.go file of ./p",
            ],
        )

    def run_main(self, nets_json):
        write(self.root, "gate/nets.json", nets_json)
        row = os.path.join(self.root, "row")
        os.makedirs(row, exist_ok=True)
        out = os.path.join(self.root, "main.stdout")
        env = dict(os.environ, GATE_ROW_DIR=row)
        with open(out, "wb") as f:
            done = subprocess.run(
                [sys.executable, "-I", "-B", "-X", "utf8", os.path.join(REPO, "gate/bench/nets.py"), "--anchors"],
                cwd=self.root,
                env=env,
                stdin=subprocess.DEVNULL,
                stdout=f,
                stderr=subprocess.STDOUT,
                timeout=60,
            )
        with open(out, "rb") as f:
            return done.returncode, f.read().decode("utf-8", errors="replace").splitlines()

    def test_main_prints_the_summary_the_coverage_and_the_failures(self):
        self.edit("p/p.go", "a + b", "b + a")
        ns = [go_net(), go_net(id="n2", file="p/p_test.go", find="1, 2", replace="2, 2", **{"from": FROM + "1"})]
        code, lines = self.run_main(doc(ns, self.plant(ns)))
        self.assertEqual(len(lines), 3, lines)
        self.assertRegex(lines[0], r"^nets-anchors: 2 nets, 0 retired, 2 plants, 1 stale; \d+\.\d\d s$")
        self.assertEqual(
            lines[1:], ["GATE_COVERED 1", "failed: net n1 stale: --find occurs 0 times in p/p.go, not exactly once"]
        )
        self.assertEqual(code, 1)

    def test_main_refuses_a_bad_nets_json_with_exit_2(self):
        code, lines = self.run_main("{}")
        self.assertEqual(len(lines), 1, lines)
        self.assertTrue(lines[0].startswith("error: refused: nets.json: "), lines)
        self.assertEqual(code, 2)

    # Checks 6-8: the plant directories' inflow and each net's source.

    def test_a_plant_neither_a_net_nor_retired_is_red(self):
        rs = self.plant([go_net()])
        self.assertEqual(self.anchors(go_net(), rs=rs), [])
        rs = self.plant([go_net()], extra=[{}, {}, {}])
        self.assertEqual(self.anchors(go_net(), rs=rs), [])
        rs.pop()
        self.assertEqual(self.anchors(go_net(), rs=rs), [f"plants {FROM}2: neither a net nor retired"])

    def test_a_deleted_net_without_a_retirement_is_red(self):
        ns = [go_net(), go_net(id="n2", **{"from": FROM + "1"})]
        rs = self.plant(ns)
        self.assertEqual(self.anchors(*ns, rs=rs), [])
        self.assertEqual(self.anchors(ns[0], rs=rs), [f"plants {FROM}1: neither a net nor retired"])

    def test_a_control_may_be_retired_but_not_a_net(self):
        rs = self.plant([go_net(**{"from": FROM + "1"})])
        self.assertEqual(rs, [retired(**{"from": FROM + "0"})])
        self.assertEqual(self.anchors(go_net(**{"from": FROM + "1"}), rs=rs), [])
        both = [go_net(**{"from": FROM + "1"}), go_net(id="c", **{"from": FROM + "0"})]
        self.assertEqual(self.anchors(*both, rs=[]), [f"net c: from {FROM}0 is a control, not a plant"])

    def test_an_entry_neither_a_plant_nor_a_control_is_red(self):
        rs = self.plant([go_net()])
        write(self.root, "docs/sprints/s1-1c-7-plants/Z.json", json.dumps([{"note": "no mutation"}]))
        self.assertEqual(
            self.anchors(go_net(), rs=rs),
            ["plants docs/sprints/s1-1c-7-plants/Z.json#0: neither a plant nor a control"],
        )
        write(self.root, "docs/sprints/s1-1c-7-plants/Z.json", json.dumps({"not": "a list"}))
        self.assertEqual(
            self.anchors(go_net(), rs=rs), ["plants docs/sprints/s1-1c-7-plants/Z.json: not a batch (a JSON list)"]
        )

    def test_a_from_that_names_no_entry_is_red(self):
        rs = self.plant([go_net()])
        self.assertEqual(self.anchors(go_net(), rs=rs), [])
        far = go_net(id="far", **{"from": FROM + "7"})
        self.assertEqual(self.anchors(go_net(), far, rs=rs), [f"net far: from {FROM}7 names no plant"])
        self.assertEqual(
            self.anchors(go_net(), rs=[*rs, retired(**{"from": FROM + "8"})]), [f"retired {FROM}8: names no entry"]
        )

    def test_a_net_whose_mutation_differs_from_its_source_is_red_unless_reanchored(self):
        rs = self.plant([go_net()])
        self.assertEqual(self.anchors(go_net(), rs=rs), [])
        moved = go_net(replace="Mul(b, a)")
        self.assertEqual(
            self.anchors(moved, rs=rs), [f"net n1: its mutation differs from {FROM}0's and it is not marked reanchored"]
        )
        self.assertEqual(self.anchors(go_net(replace="Mul(b, a)", reanchored=True), rs=rs), [])

    def test_a_diff_plant_is_a_net_by_its_text(self):
        source = "docs/sprints/s1-1c-7-plants/P.diff"
        write(self.root, source, PATCH)
        net = go_net(id="p1", **{"from": source})
        for key in ("file", "find", "replace"):
            del net[key]
        net["patch"] = PATCH
        self.assertEqual(self.anchors(net, rs=[]), [])
        net["patch"] = PATCH.replace("a - b", "b - a")
        self.assertEqual(
            self.anchors(net, rs=[]), [f"net p1: its mutation differs from {source}'s and it is not marked reanchored"]
        )
        self.assertEqual(self.anchors(rs=[]), [f"plants {source}: neither a net nor retired"])

    def test_the_three_non_plant_files_are_skipped(self):
        rs = self.plant([go_net()])
        for name in ("survey-index.json", "naming-prototype.json", "commit-map.json", "Y.json"):
            write(self.root, f"docs/sprints/s1-1c-7-plants/{name}", json.dumps({"not": "a batch"}))
        self.assertEqual(
            self.anchors(go_net(), rs=rs), ["plants docs/sprints/s1-1c-7-plants/Y.json: not a batch (a JSON list)"]
        )
        self.assertEqual(sorted(nets.plants(self.root)), [FROM + "0"])

    def test_a_body_change_plant_file_is_left_out_and_any_other_object_is_refused(self):
        rs = self.plant([go_net()])
        source = "docs/sprints/s1-1c-13-plants/G1-2.json"
        body = {"schema": 1, "plants": [{"file": "x/x.go", "find": "a", "replace": "b"}]}
        write(self.root, source, json.dumps(body))
        self.assertEqual(self.anchors(go_net(), rs=rs), [])
        self.assertEqual(sorted(nets.plants(self.root)), [FROM + "0"])
        for other in ({"schema": 1}, {"plants": []}, {"schema": 1, "plants": [], "note": "x"}):
            with self.subTest(other=other):
                write(self.root, source, json.dumps(other))
                self.assertEqual(self.anchors(go_net(), rs=rs), [f"plants {source}: not a batch (a JSON list)"])

    def test_an_empty_nets_list_covers_nothing(self):
        # An empty list judges nothing: GATE_COVERED 0, so the gate refuses the vacuous pass (covered != expected 1).
        code, lines = self.run_main(doc([], []))
        self.assertRegex(lines[0], r"^nets-anchors: 0 nets, 0 retired, 0 plants, 0 stale; \d+\.\d\d s$")
        self.assertEqual((code, lines[1:]), (0, ["GATE_COVERED 0"]))

    def test_one_list_with_many_nets_covers_one_file(self):
        ns = [go_net(), go_net(id="n2", **{"from": FROM + "1"}), go_net(id="n3", **{"from": FROM + "2"})]
        code, lines = self.run_main(doc(ns, self.plant(ns)))
        self.assertRegex(lines[0], r"^nets-anchors: 3 nets, 0 retired, 3 plants, 0 stale; \d+\.\d\d s$")
        self.assertEqual((code, lines[1:]), (0, ["GATE_COVERED 1"]))

    def test_the_summary_counts_the_plants(self):
        write(self.root, "docs/sprints/s1-1c-7-plants/P.diff", PATCH)
        ns = [go_net()]
        rs = [*self.plant(ns, extra=[{}, {}]), retired(**{"from": "docs/sprints/s1-1c-7-plants/P.diff"})]
        self.assertEqual(len(nets.plants(self.root)), 3)
        self.assertEqual(nets.plants(self.root)["docs/sprints/s1-1c-7-plants/P.diff"], PATCH)
        code, lines = self.run_main(doc(ns, rs))
        self.assertRegex(lines[0], r"^nets-anchors: 1 nets, 2 retired, 3 plants, 0 stale; \d+\.\d\d s$")
        self.assertEqual(lines[1:], ["GATE_COVERED 1"])
        self.assertEqual(code, 0)

    def test_an_internal_failure_is_exit_2(self):
        code, lines = self.run_main(doc())
        self.assertEqual((code, lines[1:]), (0, ["GATE_COVERED 0"]))
        git(self.root, "init", "-q")  # a witness that git ran; now take the repository away
        shutil.rmtree(os.path.join(self.root, ".git"))
        code, lines = self.run_main(doc())
        self.assertEqual(len(lines), 1, lines)
        self.assertTrue(lines[0].startswith("error: internal: git ls-files exited "), lines)
        self.assertEqual(code, 2)


# The nightly loop: a fake run_one, a fake clock and a tiny git repo for mutate.entry.

LOOP_GO = "package p\n\nconst A = 1\n"
LOOP_TEST = 'package p\n\nimport "testing"\n\nfunc TestA(t *testing.T) {}\n\nfunc TestB(t *testing.T) {}\n'
LOOP_IGNORED = "//go:build ignore\n\npackage p\n\nconst B = 1\n"


def loop_net(id_, test, replace, timeout="10s", expect="caught", n=0):
    return {
        "id": id_,
        "from": FROM + str(n),
        "file": "p/p.go",
        "find": "A = 1",
        "replace": replace,
        "test": test,
        "pkg": "p",
        "timeout": timeout,
        "expect": expect,
        "guards": "a guard",
    }


class Clock:
    def __init__(self):
        self.now = 0.0

    def __call__(self):
        return self.now


class FakeRun:
    """Outcomes keyed by (target, "control" or the plant's replace text); each call advances the clock by its wall."""

    def __init__(self, clock, log, outcomes=None, walls=None, notes=None):
        self.clock, self.log = clock, log
        self.outcomes, self.walls, self.notes = outcomes or {}, walls or {}, notes or {}
        self.calls, self.active, self.most = [], 0, 0

    def __call__(self, e, args, scratch, trees, head):
        self.active += 1
        self.most = max(self.most, self.active)
        try:
            if e.changes:
                mark = next(m for _, m in self.outcomes if m != "control" and f"{m}\n" in e.changes[0].mutant)
            else:
                mark = "control"
            key = (nets.target_name(e), mark)
            self.calls.append((key, e))
            self.log.append(("run", key))
            self.clock.now += self.walls.get(key, 1.0)
            return self.outcomes[key], key, list(self.notes.get(key, ()))
        finally:
            self.active -= 1


class LoopBase(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = os.path.realpath(tmp.name)
        write(self.root, "go.mod", "module example.invalid/w\n\ngo 1.21\n")
        write(self.root, "p/p.go", LOOP_GO)
        write(self.root, "p/p_test.go", LOOP_TEST)
        write(self.root, "p/ignored.go", LOOP_IGNORED)
        git(self.root, "init", "-q")
        git(self.root, "add", "-A")
        git(self.root, "commit", "-q", "-m", "world")
        self.head = subprocess.run(
            ["git", "rev-parse", "HEAD"], cwd=self.root, capture_output=True, text=True, check=True
        ).stdout.strip()
        self.clock, self.log = Clock(), []

    def judge_all(self, ns, outcomes, walls=None, budget=10_000.0, notes=None):
        self.run = FakeRun(self.clock, self.log, outcomes, walls, notes)
        loaded = nets.parse(doc(ns, []))
        with contextlib.chdir(self.root), mutate.Worktrees() as trees:
            return nets.judge_all(
                loaded,
                budget,
                lambda text: self.log.append(("out", text)),
                run=self.run,
                clock=self.clock,
                head=self.head,
                trees=trees,
                scratch=self.root,
            )

    def outs(self):
        return [text for kind, text in self.log if kind == "out"]


class ControlTimeout(LoopBase):
    def test_the_control_runs_with_the_largest_timeout_of_its_nets(self):
        ns = [loop_net("n1", "TestA", "A = 11", "10s", n=0), loop_net("n2", "TestA", "A = 12", "300s", n=1)]
        out = {("./p TestA", "control"): "green", ("./p TestA", "A = 11"): "red", ("./p TestA", "A = 12"): "red"}
        self.judge_all(ns, out)
        controls = [e for (_, mark), e in self.run.calls if mark == "control"]
        self.assertEqual(len(controls), 1)
        self.assertGreaterEqual(mutate.seconds(controls[0].timeout), 300)
        self.assertEqual(controls[0].changes, ())


class Loop(LoopBase):
    def test_an_invalid_plant_is_red_with_its_details_indented(self):
        key = ("./p TestA", "A = 11")
        out = {("./p TestA", "control"): "green", key: "invalid"}
        with unittest.mock.patch.object(mutate, "tail", lambda result: [f"tail of {result[1]}"]):
            counts, failed = self.judge_all([loop_net("n1", "TestA", "A = 11")], out, notes={key: ["a note"]})
        head = "net n1 invalid: ./p TestA is invalid with its plant (a build or import failure, a skip, or no run)"
        self.assertEqual(counts, {"invalid": 1})
        self.assertEqual(failed, [head])
        self.assertEqual(self.outs()[-3:], [head, "  tail of A = 11", "  a note"])

    def test_a_plant_that_times_out_is_red_naming_its_timeout(self):
        out = {("./p TestA", "control"): "green", ("./p TestA", "A = 11"): "timeout"}
        counts, failed = self.judge_all([loop_net("n1", "TestA", "A = 11")], out)
        want = "net n1 timeout: ./p TestA ran past 10s with its plant"
        self.assertEqual(counts, {"timeout": 1})
        self.assertEqual(failed, [want])
        self.assertEqual(self.outs()[-1], want)

    def test_a_green_control_and_a_red_plant_is_caught(self):
        counts, failed = self.judge_all(
            [loop_net("n1", "TestA", "A = 11")], {("./p TestA", "control"): "green", ("./p TestA", "A = 11"): "red"}
        )
        self.assertEqual(counts, {"caught": 1})
        self.assertEqual(failed, [])
        self.assertEqual(self.outs(), ["control ./p TestA: green (1.0 s)", "net n1 caught (1.0 s)"])

    def test_a_green_plant_escapes_naming_its_source(self):
        counts, failed = self.judge_all(
            [loop_net("n1", "TestA", "A = 11")], {("./p TestA", "control"): "green", ("./p TestA", "A = 11"): "green"}
        )
        want = f"net n1 escaped: ./p TestA passes with its plant from {FROM}0"
        self.assertEqual(counts, {"escaped": 1})
        self.assertEqual(failed, [want])
        self.assertEqual(self.outs()[-1], want)

    def test_a_red_control_leaves_every_net_of_its_target_unjudged_and_runs_no_plant(self):
        ns = [loop_net("n1", "TestA", "A = 11", n=0), loop_net("n2", "TestA", "A = 12", n=1)]
        out = {("./p TestA", "control"): "red", ("./p TestA", "A = 11"): "red", ("./p TestA", "A = 12"): "red"}
        counts, failed = self.judge_all(ns, out)
        self.assertEqual([key for key, _ in self.run.calls], [("./p TestA", "control")])  # the control had its run
        want = [f"net {i} unjudged: ./p TestA fails without its plant" for i in ("n1", "n2")]
        self.assertEqual(counts, {"unjudged": 2})
        self.assertEqual(failed, want)
        self.assertEqual(self.outs(), ["control ./p TestA: red (1.0 s)", *want])

    def test_a_passes_net_red_is_tolerance_failed(self):
        counts, failed = self.judge_all(
            [loop_net("n1", "TestA", "A = 11", expect="passes")],
            {("./p TestA", "control"): "green", ("./p TestA", "A = 11"): "red"},
        )
        self.assertEqual(counts, {"tolerance failed": 1})
        self.assertEqual(failed, [f"net n1 tolerance failed: ./p TestA fails with its plant from {FROM}0"])

    def three(self):
        ns = [
            loop_net("n1", "TestB", "A = 11", n=0),
            loop_net("n2", "TestA", "A = 12", n=1),
            loop_net("n3", "TestB", "A = 13", n=2),
        ]
        out = {
            ("./p TestA", "control"): "green",
            ("./p TestB", "control"): "green",
            ("./p TestB", "A = 11"): "red",
            ("./p TestA", "A = 12"): "red",
            ("./p TestB", "A = 13"): "red",
        }
        return self.judge_all(ns, out)

    def test_targets_run_in_the_order_of_their_first_net(self):
        self.three()
        self.assertEqual(
            [key for key, _ in self.run.calls],
            [
                ("./p TestB", "control"),
                ("./p TestB", "A = 11"),
                ("./p TestB", "A = 13"),
                ("./p TestA", "control"),
                ("./p TestA", "A = 12"),
            ],
        )

    def test_one_control_per_target(self):
        counts, _ = self.three()
        self.assertEqual(counts, {"caught": 3})
        self.assertEqual(
            sorted(key for key, _ in self.run.calls if key[1] == "control"),
            [
                ("./p TestA", "control"),
                ("./p TestB", "control"),
            ],
        )


def largest_need(loaded):
    """The largest target group's need, a control plus one net (a subtest net counting two walls), from the nets
    alone: no git and no mutate.entry, so an uncommitted edit to a planted file cannot make it raise Dirty."""
    groups: dict[tuple[object, ...], list[tuple[str, bool]]] = {}
    for net in loaded.nets:
        side = {key: net.spec.get(f"new_{key}", net.spec.get(key)) for key in ("test", "subtest", "py")}
        target = (mutate.pkg_of(net.spec), side["test"], side["subtest"], side["py"])
        groups.setdefault(target, []).append((net.timeout, side["subtest"] is not None))
    largest = 0.0
    for group in groups.values():
        ctl_timeout = max((timeout for timeout, _ in group), key=lambda t: mutate.seconds(t, "timeout"))
        plant = max(nets.need_of(timeout, subtest) for timeout, subtest in group)
        largest = max(largest, nets.need_of(ctl_timeout, group[0][1]) + plant)
    return largest


class Budget(LoopBase):
    def test_a_run_that_does_not_fit_names_it_and_every_later_net_not_run(self):
        # need("10s") = 10 + 120 + 30 = 160 s. Budget 400: the control (t=0) and n1 (t=150) fit; n2 at t=300 does not.
        ns = [
            loop_net("n1", "TestA", "A = 11", n=0),
            loop_net("n2", "TestA", "A = 12", n=1),
            loop_net("n3", "TestB", "A = 13", n=2),
        ]
        out = {
            ("./p TestA", "control"): "green",
            ("./p TestA", "A = 11"): "red",
            ("./p TestA", "A = 12"): "red",
            ("./p TestB", "control"): "green",
            ("./p TestB", "A = 13"): "red",
        }
        walls = {key: 150.0 for key in out}
        counts, failed = self.judge_all(ns, out, walls, budget=400.0)
        self.assertEqual([key for key, _ in self.run.calls], [("./p TestA", "control"), ("./p TestA", "A = 11")])
        why = "the budget ran out (100 s left, 160 s needed)"
        self.assertEqual(counts, {"caught": 1, "not run": 2})
        self.assertEqual(failed, [f"net n2 not run: {why}", f"net n3 not run: {why}"])

    def test_a_subtest_target_needs_two_walls(self):
        plain = mutate.Entry(
            id="",
            changes=(),
            old=mutate.Target(test="TestA"),
            new=mutate.Target(test="TestA"),
            pkg="p",
            note="",
            timeout="10s",
        )
        sub = dataclasses.replace(plain, new=mutate.Target(test="TestA", levels=("a",)))
        self.assertEqual(nets.need(plain, "10s"), 160.0)  # 10 + 120 + 30
        self.assertEqual(nets.need(sub, "10s"), 290.0)  # 2 * (10 + 120) + 30

    def test_the_nets_rows_budget_and_its_largest_need_fit_its_timeout_s(self):
        # --budget leaves 300 s of timeout_s for setup, the summary and cleanup, and the committed list's largest
        # group (control plus one net, a subtest net counting two walls) fits the budget: a row whose one net cannot
        # fit is red at T2, not at night.
        from gate.runner import registry

        repo = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
        found = [row for row in registry.load(os.path.join(repo, "gate", "registry.json")) if row.id == "nets"]
        self.assertEqual(len(found), 1, "gate/registry.json has no single nets row")
        row = found[0]
        command = list(row.command)
        budget = float(command[command.index("--budget") + 1])
        self.assertLessEqual(budget + 300, row.timeout_s)
        loaded = nets.load(os.path.join(repo, "gate", "nets.json"))
        self.assertTrue(loaded.nets, "the committed gate/nets.json has no net")
        self.assertGreaterEqual(budget, largest_need(loaded))

    def test_the_nets_budget_is_at_least_3_x_its_slowest_ci_run(self):
        from gate.runner import registry

        repo = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
        found = [row for row in registry.load(os.path.join(repo, "gate", "registry.json")) if row.id == "nets"]
        self.assertEqual(len(found), 1, "gate/registry.json has no single nets row")
        command = list(found[0].command)
        budget = float(command[command.index("--budget") + 1])
        floor = 3 * SLOWEST_CI_NETS_S
        self.assertGreaterEqual(budget, floor, f"--budget {budget:g} < 3 x the slowest CI run {SLOWEST_CI_NETS_S:g} s")

    def test_the_largest_need_reads_the_nets_alone_not_a_clean_tree(self):
        # The pin above must not go red for the wrong reason: an uncommitted edit to a file a net plants into.
        # need("10s") = 10 + 120 + 30 = 160 s; the control plus its one net = 320 s.
        write(self.root, "p/p.go", LOOP_GO + "// an uncommitted edit\n")
        loaded = nets.parse(doc([loop_net("n1", "TestA", "A = 11")], []))
        with contextlib.chdir(self.root):
            self.assertEqual(largest_need(loaded), 320.0)


class Verdicts(LoopBase):
    def test_each_verdict_reaches_out_as_it_comes(self):
        ns = [loop_net("n1", "TestA", "A = 11", n=0), loop_net("n2", "TestA", "A = 12", n=1)]
        out = {("./p TestA", "control"): "green", ("./p TestA", "A = 11"): "red", ("./p TestA", "A = 12"): "red"}
        self.judge_all(ns, out)
        self.assertEqual(
            self.log,
            [
                ("run", ("./p TestA", "control")),
                ("out", "control ./p TestA: green (1.0 s)"),
                ("run", ("./p TestA", "A = 11")),
                ("out", "net n1 caught (1.0 s)"),
                ("run", ("./p TestA", "A = 12")),
                ("out", "net n2 caught (1.0 s)"),
            ],
        )


class Sequential(LoopBase):
    def test_at_most_one_run_at_a_time(self):
        ns = [loop_net("n1", "TestA", "A = 11", n=0), loop_net("n2", "TestB", "A = 12", n=1)]
        out = {
            ("./p TestA", "control"): "green",
            ("./p TestB", "control"): "green",
            ("./p TestA", "A = 11"): "red",
            ("./p TestB", "A = 12"): "red",
        }
        self.judge_all(ns, out)
        self.assertEqual(len(self.run.calls), 4)  # the witness: four runs had their chance to overlap
        self.assertEqual(self.run.most, 1)


class Compiled(LoopBase):
    """The check_compiled step: one go list per package before any run."""

    def test_a_plant_in_a_file_the_test_build_never_compiles_is_stale(self):
        ns = [
            {**loop_net("n1", "TestA", "B = 11", n=0), "file": "p/ignored.go", "find": "B = 1"},
            loop_net("n2", "TestA", "A = 12", n=1),
        ]
        out = {("./p TestA", "control"): "green", ("./p TestA", "B = 11"): "red", ("./p TestA", "A = 12"): "red"}
        counts, failed = self.judge_all(ns, out)
        want = "net n1 stale: p/ignored.go is not compiled by ./p's test build"
        self.assertEqual(counts, {"stale": 1, "caught": 1})
        self.assertEqual(failed, [want])
        self.assertIn(("./p TestA", "A = 12"), [key for key, _ in self.run.calls])  # the witness: n2's plant ran
        self.assertNotIn(("./p TestA", "B = 11"), [key for key, _ in self.run.calls])

    def test_one_go_list_per_package(self):
        ns = [loop_net("n1", "TestA", "A = 11", n=0), loop_net("n2", "TestB", "A = 12", n=1)]
        out = {
            ("./p TestA", "control"): "green",
            ("./p TestB", "control"): "green",
            ("./p TestA", "A = 11"): "red",
            ("./p TestB", "A = 12"): "red",
        }
        with unittest.mock.patch.object(mutate, "compiled", wraps=mutate.compiled) as listed:
            counts, _ = self.judge_all(ns, out)
        self.assertEqual(counts, {"caught": 2})
        self.assertEqual(listed.call_count, 1)

    def test_a_package_that_does_not_list_leaves_its_nets_unjudged(self):
        ns = [loop_net("n1", "TestA", "A = 11", n=0), loop_net("n2", "TestB", "A = 12", n=1)]
        out = {("./p TestA", "control"): "green", ("./p TestB", "control"): "green"}
        boom = mutate.Refused("go list ./p at abc: exit 1: boom")
        with unittest.mock.patch.object(mutate, "compiled", side_effect=boom) as listed:
            counts, failed = self.judge_all(ns, out)
        self.assertEqual(listed.call_count, 1)  # the witness: the list was tried
        want = [f"net {i} unjudged: ./p does not list: go list ./p at abc: exit 1: boom" for i in ("n1", "n2")]
        self.assertEqual(counts, {"unjudged": 2})
        self.assertEqual(failed, want)
        self.assertEqual(self.run.calls, [])

    def test_a_per_entry_list_that_fails_leaves_that_net_unjudged(self):
        ns = [loop_net("n1", "TestA", "A = 11", n=0), loop_net("n2", "TestB", "A = 12", n=1)]
        out = {("./p TestA", "control"): "green", ("./p TestB", "control"): "green", ("./p TestB", "A = 12"): "red"}
        sizes = []

        def fake(entries, *rest):
            sizes.append(len(entries))
            if len(sizes) == 1:
                raise mutate.Stale("p/p.go is not compiled by ./p's test build")
            if len(sizes) == 2:
                raise mutate.Refused("go list ./p at abc: exit 1: boom")

        with unittest.mock.patch.object(mutate, "check_compiled", side_effect=fake):
            counts, failed = self.judge_all(ns, out)
        self.assertEqual(sizes, [2, 1, 1])  # the witness: the package, then each entry, was listed
        self.assertEqual(counts, {"unjudged": 1, "caught": 1})
        self.assertEqual(failed, ["net n1 unjudged: ./p does not list: go list ./p at abc: exit 1: boom"])
        self.assertIn(("./p TestB", "A = 12"), [key for key, _ in self.run.calls])  # n2 was still judged


class UnwritableVerdicts(unittest.TestCase):
    def test_an_unwritable_verdicts_file_is_exit_2(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = os.path.realpath(tmp)
            write(root, "go.mod", "module example.invalid/w\n\ngo 1.21\n")
            write(root, "p/p.go", LOOP_GO)
            write(root, "p/p_test.go", LOOP_TEST)
            write(root, "gate/nets.json", doc([loop_net("n1", "TestA", "A = 11")], []))
            git(root, "init", "-q")
            git(root, "add", "-A")
            git(root, "commit", "-q", "-m", "world")
            row = os.path.join(root, "row")
            os.mkdir(row)
            os.mkdir(os.path.join(row, "verdicts.txt"))  # a directory where the file goes: open fails
            env = dict(os.environ, GATE_ROW_DIR=row)
            out = os.path.join(root, "main.stdout")
            with open(out, "wb") as f:
                done = subprocess.run(
                    [
                        sys.executable,
                        "-I",
                        "-B",
                        "-X",
                        "utf8",
                        os.path.join(REPO, "gate/bench/nets.py"),
                        "--judge",
                        "--budget",
                        "600",
                    ],
                    cwd=root,
                    env=env,
                    stdin=subprocess.DEVNULL,
                    stdout=f,
                    stderr=subprocess.STDOUT,
                    timeout=120,
                )
            with open(out, "rb") as f:
                text = f.read().decode("utf-8", errors="replace")
        self.assertEqual(done.returncode, 2, text)
        self.assertIn("error: internal: ", text)


# TestFast fails at once under its plant (A = 11); TestSlow blocks only under its plant (A = 12), so its control is
# green and quick while its plant run outlives the test's SIGTERM.
SIGTERM_TEST = """\
package p

import (
\t"testing"
\t"time"
)

func TestFast(t *testing.T) {
\tif A != 1 {
\t\tt.Fatal("planted")
\t}
}

func TestSlow(t *testing.T) {
\tif A == 12 {
\t\ttime.Sleep(time.Hour)
\t}
}
"""


def ps_rows():
    """(pid, ppid, pgid, command) of every process, read from ps."""
    done = subprocess.run(
        ["ps", "-A", "-o", "pid=,ppid=,pgid=,command="],
        stdin=subprocess.DEVNULL,
        capture_output=True,
        timeout=30,
        check=True,
    )
    rows = []
    for text in done.stdout.decode("utf-8", errors="replace").splitlines():
        parts = text.split(None, 3)
        if len(parts) >= 3:
            rows.append((int(parts[0]), int(parts[1]), int(parts[2]), parts[3] if len(parts) == 4 else ""))
    return rows


def descendants(root_pid):
    """The rows of root_pid's descendants (not root_pid itself)."""
    rows = ps_rows()
    kids = {}
    for row in rows:
        kids.setdefault(row[1], []).append(row)
    found, todo = [], [root_pid]
    while todo:
        for row in kids.get(todo.pop(), []):
            found.append(row)
            todo.append(row[0])
    return sorted(found)


class Sigterm(unittest.TestCase):
    """The first TERM ends --judge with the verdicts written so far kept, its worktree removed and no go test left
    running."""

    def setUp(self):
        faulthandler.dump_traceback_later(600, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = os.path.realpath(tmp.name)
        self.groups = set()
        self.addCleanup(self.kill_groups)

    def kill_groups(self):
        for pgid in sorted(self.groups):
            with contextlib.suppress(ProcessLookupError, PermissionError):
                os.killpg(pgid, signal.SIGKILL)

    def live_in_groups(self):
        return sorted(row for row in ps_rows() if row[2] in self.groups)

    def test_a_sigterm_keeps_earlier_verdicts_and_leaves_no_worktree(self):
        repo = os.path.join(self.root, "repo")
        write(repo, "go.mod", "module example.invalid/w\n\ngo 1.21\n")
        write(repo, "p/p.go", LOOP_GO)
        write(repo, "p/p_test.go", SIGTERM_TEST)
        ns = [loop_net("n1", "TestFast", "A = 11", n=0), loop_net("n2", "TestSlow", "A = 12", timeout="600s", n=1)]
        write(repo, "gate/nets.json", doc(ns, []))
        git(repo, "init", "-q")
        git(repo, "add", "-A")
        git(repo, "commit", "-q", "-m", "world")
        row = os.path.join(self.root, "row")
        os.mkdir(row)
        verdicts = os.path.join(row, "verdicts.txt")
        # The run's own temp dir: mutate's worktree goes under TMPDIR (-I keeps it), so another process's
        # mutate-wt-* in the system temp dir can never reach these listings.
        temp = os.path.join(self.root, "tmp")
        os.mkdir(temp)

        def worktree_dirs():
            return sorted(name for name in os.listdir(temp) if name.startswith("mutate-wt-"))

        out = os.path.join(self.root, "main.stdout")
        argv = [sys.executable, "-I", "-B", "-X", "utf8", os.path.join(REPO, "gate/bench/nets.py")]
        with open(out, "wb") as f:
            proc = subprocess.Popen(
                [*argv, "--judge", "--budget", "1200"],
                cwd=repo,
                env=dict(os.environ, GATE_ROW_DIR=row, TMPDIR=temp),
                stdin=subprocess.DEVNULL,
                stdout=f,
                stderr=subprocess.STDOUT,
                start_new_session=True,
            )
        self.groups.add(proc.pid)
        self.addCleanup(proc.wait, 60)
        self.addCleanup(self.kill_groups)

        def caught():
            with contextlib.suppress(FileNotFoundError), open(verdicts, encoding="utf-8") as v:
                return any(text.startswith("net n1 caught") for text in v)
            return False

        def slow_running():
            rows = descendants(proc.pid)
            self.groups.update(r[2] for r in rows)
            return [r for r in rows if "TestSlow" in r[3]]

        wait.until("verdicts.txt to hold net n1 caught", caught, cap_s=120)
        wait.until("a go test for TestSlow's plant in the run", slow_running, cap_s=120)
        self.assertNotEqual(self.live_in_groups(), [])  # the witness: the group check sees the live run
        self.assertNotEqual(worktree_dirs(), [])  # the witness: the run made its worktree in its own temp dir
        planted = os.path.join(tempfile.gettempdir(), "mutate-wt-planted")  # a concurrent mutate run's worktree
        os.mkdir(planted)
        self.addCleanup(os.rmdir, planted)
        proc.send_signal(signal.SIGTERM)
        code = proc.wait(timeout=60)
        with open(out, "rb") as f:
            text = f.read().decode("utf-8", errors="replace")
        self.assertNotEqual(code, 0, text)
        with open(verdicts, encoding="utf-8") as v:
            self.assertIn("net n1 caught", v.read(), text)
        listed = subprocess.run(
            ["git", "-C", repo, "worktree", "list", "--porcelain"],
            stdin=subprocess.DEVNULL,
            capture_output=True,
            timeout=30,
            check=True,
        ).stdout.decode("utf-8", errors="replace")
        self.assertEqual([t for t in listed.splitlines() if t.startswith("worktree ")], [f"worktree {repo}"], text)
        self.assertEqual(worktree_dirs(), [], text)
        try:
            wait.until("the run's process groups to empty", lambda: not self.live_in_groups(), cap_s=10)
        except wait.WaitTimeout:
            self.fail(f"left running: {self.live_in_groups()}\n{text}")


class RealAnchorsCheck(unittest.TestCase):
    """The real `nets.py --anchors` over the committed gate/nets.json: how fast it judges and that it can, never what
    it finds. Whether a net is stale is the nets-anchors row's to say."""

    def test_it_reaches_a_verdict_on_the_committed_list_within_10_s_of_cpu_time(self):
        """A green verdict (exit 0) and a red one (exit 1, with a `failed:` line) both pass, once the summary line is
        printed: a commit that renames a test a net names is red in the row until the commit that re-anchors the net.
        A check that could not judge the list (exit 2) fails, and so does one that crashed after its summary, which
        exits 1 and names no failure. The 10 s are CPU time, its git children's included, not wall, since pytests
        runs modules in parallel and T2 measured 6.3 s of wall for a run of 0.8 s alone; a check that ran a git
        process per file, as changes_of does (18.9 s measured), fails it."""
        faulthandler.dump_traceback_later(120, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        with tempfile.TemporaryDirectory() as tmp:
            row = os.path.join(tmp, "row")
            os.makedirs(row)
            out = os.path.join(tmp, "anchors.stdout")
            begun = resource.getrusage(resource.RUSAGE_CHILDREN)
            with open(out, "wb") as f:
                done = subprocess.run(
                    [sys.executable, "-I", "-B", "-X", "utf8", os.path.join(REPO, "gate/bench/nets.py"), "--anchors"],
                    cwd=REPO,
                    env=dict(os.environ, GATE_ROW_DIR=row),
                    stdin=subprocess.DEVNULL,
                    stdout=f,
                    stderr=subprocess.STDOUT,
                    start_new_session=True,
                    timeout=60,
                )
            ended = resource.getrusage(resource.RUSAGE_CHILDREN)
            cpu_s = (ended.ru_utime - begun.ru_utime) + (ended.ru_stime - begun.ru_stime)
            with open(out, "rb") as f:
                said = f.read().decode("utf-8", errors="replace")
        self.assertEqual(done.returncode, 1 if re.search(r"(?m)^failed: ", said) else 0, said)
        self.assertRegex(said, r"(?m)^nets-anchors: \d+ nets, \d+ retired, \d+ plants, \d+ stale; ", said)
        self.assertLess(cpu_s, 10.0, said)


class DirtyTree(unittest.TestCase):
    """A planted file edited and not committed is a refusal naming the cause, never a broken net."""

    def test_a_dirty_planted_file_is_refused_not_broken(self):
        faulthandler.dump_traceback_later(300, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        with tempfile.TemporaryDirectory() as tmp:
            root = os.path.realpath(tmp)
            write(root, "go.mod", "module example.invalid/w\n\ngo 1.21\n")
            write(root, "p/p.go", LOOP_GO)
            write(root, "p/p_test.go", LOOP_TEST)
            write(root, "gate/nets.json", doc([loop_net("n1", "TestA", "A = 11")], []))
            git(root, "init", "-q")
            git(root, "add", "-A")
            git(root, "commit", "-q", "-m", "world")
            write(root, "p/p.go", LOOP_GO + "\n// edited, not committed\n")
            row = os.path.join(root, "row")
            os.mkdir(row)
            out = os.path.join(root, "main.stdout")
            argv = [sys.executable, "-I", "-B", "-X", "utf8", os.path.join(REPO, "gate/bench/nets.py"), "--judge"]
            with open(out, "wb") as f:
                done = subprocess.run(
                    [*argv, "--budget", "600"],
                    cwd=root,
                    env=dict(os.environ, GATE_ROW_DIR=row),
                    stdin=subprocess.DEVNULL,
                    stdout=f,
                    stderr=subprocess.STDOUT,
                    timeout=120,
                )
            with open(out, "rb") as f:
                text = f.read().decode("utf-8", errors="replace")
        self.assertEqual(done.returncode, 2, text)
        self.assertIn("error: refused: p/p.go differs from HEAD: every net runs at HEAD, so commit first\n", text)
        self.assertNotIn("broken", text)
