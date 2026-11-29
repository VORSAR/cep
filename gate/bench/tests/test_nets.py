"""The nets list's loader: gate/nets.json's nets and retirements, every refusal named (S1.1c-11 design note N1.3)."""

import json
import os
import tempfile
import unittest

from gate.bench import mutate, nets

FROM = "docs/sprints/s1-1c-7-plants/E1-C3.json#"


def find(**over):
    base = {
        "id": "g2-111",
        "from": FROM + "0",
        "file": "internal/runtime/transitions.go",
        "find": "ErrRemoved",
        "replace": "ErrStarted",
        "test": "TestBreakitActivateRacesRemove",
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
                    "file": "internal/runtime/transitions.go",
                    "find": "ErrRemoved",
                    "replace": "ErrStarted",
                    "test": "TestBreakitActivateRacesRemove",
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
# from the design note's N1.4 state table: no control is "not run", a control that is not green is "unjudged", no
# plant run is "not run", then the plant's outcome decides.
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
