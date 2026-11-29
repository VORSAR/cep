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
