"""The timing list's loader: go tests with a count, python ids with runs (S1.1c-11 S5)."""

import importlib
import json
import os
import re
import tempfile
import unittest

from gate.runner import timing
from gate.runner.tests import support


def go(**over):
    base = {"pkg": "internal/playback", "test": "TestLiveEqualsReplay", "count": 3, "timeout_s": 1200}
    base.update(over)
    return base


def py(**over):
    base = {"id": "gate.runner.tests.test_clock.RealTimers", "runs": 20}
    base.update(over)
    return base


def doc(gos=(), pys=(), **top):
    body = {"schema": 1, "go": list(gos), "py": list(pys)}
    body.update(top)
    return json.dumps(body)


class Parses(unittest.TestCase):
    def test_a_valid_file_round_trips_to_the_dataclasses_in_file_order(self):
        got = timing.parse(
            doc(
                [go(), go(pkg="gate", test="Test", count=1, timeout_s=5)],
                [py(), py(id="gate.runner.tests.test_timing", runs=1)],
            )
        )
        self.assertEqual(
            got,
            timing.Timing(
                go=(
                    timing.GoTest(pkg="internal/playback", test="TestLiveEqualsReplay", count=3, timeout_s=1200),
                    timing.GoTest(pkg="gate", test="Test", count=1, timeout_s=5),
                ),
                py=(
                    timing.PyTest(id="gate.runner.tests.test_clock.RealTimers", runs=20),
                    timing.PyTest(id="gate.runner.tests.test_timing", runs=1),
                ),
            ),
        )
        with self.assertRaises(AttributeError):
            got.go[0].count = 9

    def test_an_empty_go_and_py_list_is_valid(self):
        self.assertEqual(timing.parse(doc()), timing.Timing(go=(), py=()))

    def test_load_reads_a_real_file(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = os.path.join(tmp, "timing.json")
            with open(path, "w", encoding="utf-8") as f:
                f.write(doc([go()], [py()]))
            got = timing.load(path)
        self.assertEqual(got.go, (timing.GoTest("internal/playback", "TestLiveEqualsReplay", 3, 1200),))
        self.assertEqual(got.py, (timing.PyTest("gate.runner.tests.test_clock.RealTimers", 20),))

    def test_the_default_path_is_gate_timing_json(self):
        self.assertEqual(timing.PATH, "gate/timing.json")


class Refuses(unittest.TestCase):
    def refused(self, text, message):
        with self.assertRaises(timing.LoadError) as cm:
            timing.parse(text)
        self.assertEqual(str(cm.exception), message)

    def test_a_key_repeated_in_one_object_is_refused(self):
        self.refused('{"schema": 1, "go": [], "py": [], "py": []}', "timing.json: duplicate key 'py'")

    def test_nan_and_infinity_are_refused(self):
        for name in ("NaN", "Infinity", "-Infinity"):
            with self.subTest(name=name):
                text = '{"schema": 1, "go": [], "py": [{"id": "a.b", "runs": ' + name + "}]}"
                self.refused(text, f"timing.json: {name} is not JSON")

    def test_text_that_is_not_json_is_refused(self):
        with self.assertRaises(timing.LoadError) as cm:
            timing.parse("{not json")
        self.assertTrue(str(cm.exception).startswith("timing.json: not UTF-8 JSON: "), cm.exception)

    def test_a_missing_file_is_refused_naming_it(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = os.path.join(tmp, "absent.json")
            with self.assertRaises(timing.LoadError) as cm:
                timing.load(path)
        self.assertEqual(str(cm.exception), f"timing.json: cannot read {path}: No such file or directory")

    def test_a_directory_is_refused_naming_it(self):
        with tempfile.TemporaryDirectory() as tmp, self.assertRaises(timing.LoadError) as cm:
            timing.load(tmp)
        self.assertEqual(str(cm.exception), f"timing.json: cannot read {tmp}: Is a directory")

    def test_a_file_that_is_not_utf8_is_refused(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = os.path.join(tmp, "timing.json")
            with open(path, "wb") as f:
                f.write(b'{"schema": 1, "go": [], "py": ["\xff"]}')
            with self.assertRaises(timing.LoadError) as cm:
                timing.load(path)
        self.assertTrue(str(cm.exception).startswith("timing.json: not UTF-8 JSON: "), cm.exception)

    def test_a_top_level_without_exactly_schema_go_py_is_refused(self):
        msg = "timing.json: the top level must be an object with exactly schema, go, py"
        for text in ("[]", '"x"', '{"schema": 1, "go": []}', doc(extra=1)):
            with self.subTest(text=text):
                self.refused(text, msg)

    def test_a_schema_other_than_the_integer_1_is_refused(self):
        for schema in (2, True, "1", 1.0):
            with self.subTest(schema=schema):
                self.refused(doc(schema=schema), "timing.json: schema must be 1")

    def test_go_or_py_not_a_list_is_refused(self):
        self.refused(doc(go={}), "timing.json: go must be a list")
        self.refused(doc(py="x"), "timing.json: py must be a list")

    def test_an_entry_that_is_not_an_object_is_refused(self):
        self.refused(doc([go(), "x"]), "timing.json: go entry 1 is not an object")
        self.refused(doc([], [[]]), "timing.json: py entry 0 is not an object")

    def test_unknown_keys_are_refused_sorted(self):
        self.refused(doc([go(zz=1, aa=2)]), "timing.json: go entry 0: unknown keys ['aa', 'zz']")
        self.refused(doc([], [py(x=1)]), "timing.json: py entry 0: unknown keys ['x']")

    def test_missing_keys_are_refused_sorted(self):
        self.refused(doc([{"test": "Test"}]), "timing.json: go entry 0: missing ['count', 'pkg', 'timeout_s']")
        self.refused(doc([], [py(), {}]), "timing.json: py entry 1: missing ['id', 'runs']")

    def test_a_pkg_that_is_not_a_repo_relative_package_directory_is_refused(self):
        for pkg in ("", 7, None, "./x", "/x", "x/", "a/../b", "..", "a/...", "...", "a\\b", "internal//playback"):
            with self.subTest(pkg=pkg):
                self.refused(
                    doc([go(pkg=pkg)]),
                    f"timing.json: go entry 0: pkg {pkg!r} is not a repo-relative package directory",
                )

    def test_a_pkg_with_dots_inside_a_part_is_accepted(self):
        self.assertEqual(timing.parse(doc([go(pkg="a/b..c/d")])).go[0].pkg, "a/b..c/d")

    def test_a_test_that_is_not_a_top_level_go_test_name_is_refused(self):
        for name in ("Testx", "Foo", "TestA/sub", "", 3, "Test-A", "BenchmarkA"):
            with self.subTest(name=name):
                self.refused(
                    doc([go(test=name)]),
                    f"timing.json: go entry 0: test {name!r} is not a top-level Go test name",
                )

    def test_top_level_go_test_names_are_accepted(self):
        for name in ("Test", "TestA", "Test_x", "Test1", "TestLiveEqualsReplay"):
            with self.subTest(name=name):
                self.assertEqual(timing.parse(doc([go(test=name)])).go[0].test, name)

    def test_an_id_that_is_not_a_dotted_unittest_id_is_refused(self):
        for ident in ("gate", "", "a..b", "a.1b", "a.b-c", ".a", "a.", 5, None):
            with self.subTest(ident=ident):
                self.refused(
                    doc([], [py(id=ident)]),
                    f"timing.json: py entry 0: id {ident!r} is not a dotted unittest id",
                )

    def test_a_count_that_is_not_a_positive_integer_is_refused(self):
        for count in (0, -1, True, False, 1.5, "3", None):
            with self.subTest(count=count):
                self.refused(doc([go(count=count)]), "timing.json: go entry 0: count must be a positive integer")

    def test_a_timeout_s_that_is_not_a_positive_integer_is_refused(self):
        for timeout_s in (0, -1, True, False, 1.5, "300", None):
            with self.subTest(timeout_s=timeout_s):
                self.refused(
                    doc([go(timeout_s=timeout_s)]), "timing.json: go entry 0: timeout_s must be a positive integer"
                )

    def test_runs_that_are_not_a_positive_integer_are_refused(self):
        for runs in (0, -2, True, 2.0, "20"):
            with self.subTest(runs=runs):
                self.refused(doc([], [py(runs=runs)]), "timing.json: py entry 0: runs must be a positive integer")

    def test_the_same_go_test_twice_is_refused(self):
        self.refused(
            doc([go(), go(pkg="other"), go(count=1)]),
            "timing.json: go internal/playback TestLiveEqualsReplay: listed twice",
        )

    def test_the_same_py_id_twice_is_refused(self):
        self.refused(
            doc([], [py(), py(runs=1)]),
            "timing.json: py gate.runner.tests.test_clock.RealTimers: listed twice",
        )

    def test_a_py_id_inside_another_listed_id_is_refused(self):
        for first, second in (("a.b", "a.b.c"), ("a.b.c", "a.b")):
            with self.subTest(first=first, second=second):
                self.refused(doc([], [py(id=first), py(id=second)]), "timing.json: py a.b.c: inside a.b, listed too")

    def test_a_py_id_that_only_shares_a_string_prefix_is_accepted(self):
        listed = timing.parse(doc([], [py(id="a.b"), py(id="a.bc")])).py
        self.assertEqual([entry.id for entry in listed], ["a.b", "a.bc"])

    def test_checks_run_in_order_and_stop_at_the_first_refusal(self):
        self.refused(
            doc([go(pkg="./x", test="bad", count=0)]),
            "timing.json: go entry 0: pkg './x' is not a repo-relative package directory",
        )
        self.refused(
            doc([go(test="bad", count=0)]), "timing.json: go entry 0: test 'bad' is not a top-level Go test name"
        )
        self.refused(doc(go={}, py={}), "timing.json: go must be a list")
        self.refused(doc(["x"], ["y"]), "timing.json: go entry 0 is not an object")


def _resolves(dotted):
    parts = dotted.split(".")
    for cut in range(len(parts), 0, -1):
        try:
            obj = importlib.import_module(".".join(parts[:cut]))
        except ImportError:
            continue
        try:
            for name in parts[cut:]:
                obj = getattr(obj, name)
        except AttributeError:
            return False
        return True
    return False


class RealList(unittest.TestCase):
    """The committed gate/timing.json loads and every name in it exists, so a rename fails at T2."""

    def committed(self):
        return timing.load(os.path.join(support.REPO, timing.PATH))

    def test_the_committed_list_loads(self):
        got = self.committed()
        self.assertTrue(got.go)
        self.assertTrue(got.py)

    def test_every_listed_go_test_is_declared_in_its_package(self):
        missing = []
        for entry in self.committed().go:
            pkg = os.path.join(support.REPO, entry.pkg)
            pattern = re.compile(rf"^func {re.escape(entry.test)}\(\w+ \*testing\.T\)", re.M)
            found = False
            for name in sorted(os.listdir(pkg)):
                if not name.endswith("_test.go"):
                    continue
                with open(os.path.join(pkg, name), encoding="utf-8") as f:
                    if pattern.search(f.read()):
                        found = True
                        break
            if not found:
                missing.append(f"{entry.pkg} {entry.test}")
        self.assertEqual(missing, [], f"not declared: {missing}")

    def test_the_overflow_tests_neighbours_are_listed_after_them_count_10(self):
        names = [(entry.pkg, entry.test, entry.count) for entry in self.committed().go]
        overflow = names.index(("internal/runtime", "TestAnOverflowedRecordingWritesItsQueuedRecordsThenSettles", 10))
        neighbours = [
            ("internal/runtime", "TestCloseStopsAnIdleRecorderItGaveUpOn", 10),
            ("internal/runtime", "TestRecorderQueueFullEndsTheRecording", 10),
            ("internal/playback", "TestARecordingThatFallsBehindStops", 10),
        ]
        self.assertEqual(names[overflow + 1 : overflow + 4], neighbours)

    def test_every_listed_py_id_resolves(self):
        unresolved = [entry.id for entry in self.committed().py if not _resolves(entry.id)]
        self.assertEqual(unresolved, [], f"does not resolve: {unresolved}")


if __name__ == "__main__":
    unittest.main()
