"""The path rule of a schema-2 move across directories: each path expression built from a module's __file__ is
evaluated to the repository path it names at each side, the before side's passed through the map's files moves, so a
module moved to another depth with the same text names another directory and differs."""

import ast
import json
import unittest

from gate.bench import rename_map, rename_paths, rename_scopes

RUN_GUARD = "gate/runner/tests/test_run_guard.py"
RUN_GUARD_MOVED = "gate/tests/test_run_guard.py"
DIRNAME_4 = "REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))\n"
DIRNAME_3 = "REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))\n"


def v2_map(**keys: object) -> rename_map.RenameMap:
    """A schema-2 map of the given keys, read by the loader."""
    data = json.dumps({"schema": 2, "commit": "test: a move", **keys}).encode()
    return rename_map.load_map("test", data)


def files_map(*pairs: tuple[str, str]) -> rename_map.RenameMap:
    return v2_map(files=[{"from": a, "to": b} for a, b in pairs])


def expr(text: str) -> ast.expr:
    node = ast.parse(text, mode="eval").body
    return node


def sides(path_before: str, text_before: str, path_after: str, text_after: str, **others: tuple[str, str]):
    """The two indexes of a move of one module, with other modules (path → (before text, after text))."""
    before = {path_before: text_before, **{p: t[0] for p, t in others.items() if t[0] is not None}}
    after = {path_after: text_after, **{p: t[1] for p, t in others.items() if t[1] is not None}}
    return rename_scopes.index_modules(before), rename_scopes.index_modules(after)


def targets(before, after, rmap) -> tuple[list[str], list[str]]:
    """Each side's targets in (module, line, col) order."""
    b, a = rename_paths.rebased_targets(before, after, rmap)
    return [b[k] for k in sorted(b)], [a[k] for k in sorted(a)]


class EvaluateTest(unittest.TestCase):
    """Each form of the design note's §3.2 table, by hand."""

    HERE = "gate/runner/tests/test_x.py"

    def value(self, text: str, names: dict[str, str] | None = None, side_paths: dict[str, str] | None = None):
        return rename_paths.evaluate(expr(text), self.HERE, names or {}, side_paths or {})

    def test_file_is_the_modules_own_path(self) -> None:
        self.assertEqual(self.value("__file__"), self.HERE)

    def test_wrappers_keep_the_value(self) -> None:
        for text in (
            "os.path.abspath(__file__)",
            "os.path.realpath(__file__)",
            "os.path.normpath(__file__)",
            "os.fspath(__file__)",
            "str(__file__)",
            "pathlib.Path(__file__)",
            "Path(__file__)",
            "Path(__file__).resolve()",
            "Path(__file__).absolute()",
        ):
            with self.subTest(text=text):
                self.assertEqual(self.value(text), self.HERE)

    def test_dirname_and_parent_are_the_parent(self) -> None:
        self.assertEqual(self.value("os.path.dirname(__file__)"), "gate/runner/tests")
        self.assertEqual(self.value("Path(__file__).parent"), "gate/runner/tests")
        self.assertEqual(self.value("Path(__file__).parent.parent"), "gate/runner")

    def test_parents_index_is_the_k_plus_first_parent(self) -> None:
        self.assertEqual(self.value("Path(__file__).parents[0]"), "gate/runner/tests")
        self.assertEqual(self.value("Path(__file__).parents[3]"), "")

    def test_above_the_root_is_written_with_dot_dot(self) -> None:
        self.assertEqual(self.value("Path(__file__).parents[4]"), "..")
        self.assertEqual(self.value("Path(__file__).parents[5]"), "../..")

    def test_joins_normalise(self) -> None:
        self.assertEqual(
            self.value('os.path.join(os.path.dirname(__file__), "testdata", "a.json")'),
            "gate/runner/tests/testdata/a.json",
        )
        self.assertEqual(
            self.value('Path(__file__).parent / "testdata" / "x.json"'), "gate/runner/tests/testdata/x.json"
        )
        self.assertEqual(self.value('Path(__file__).parent.joinpath("..", "rows")'), "gate/runner/rows")

    def test_a_path_name_has_its_bindings_value(self) -> None:
        self.assertEqual(self.value('REPO / "gate"', names={"REPO": ""}), "gate")

    def test_another_modules_file(self) -> None:
        paths = {"gate.bench.nets": "gate/bench/nets.py"}
        self.assertEqual(self.value("os.path.dirname(gate.bench.nets.__file__)", side_paths=paths), "gate/bench")

    def test_what_is_no_path_expression_is_none(self) -> None:
        for text in (
            "os.getcwd()",
            '"gate/x"',
            '__file__.rsplit("/", 1)',
            "os.path.join(__file__, name)",
            "Path(__file__).parents[k]",
            "unknown.__file__",
        ):
            with self.subTest(text=text):
                self.assertIsNone(self.value(text))


class RebasedTargetsTest(unittest.TestCase):
    """The design note's §8.2 path cases on the targets the compare substitutes."""

    def test_run_guard_moved_with_repo_unchanged_is_unequal(self) -> None:
        text = "import os\n" + DIRNAME_4
        before, after = sides(RUN_GUARD, text, RUN_GUARD_MOVED, text)
        b, a = targets(before, after, files_map((RUN_GUARD, RUN_GUARD_MOVED)))
        self.assertEqual((b, a), ([""], [".."]))

    def test_run_guard_moved_with_repo_rebased_is_equal(self) -> None:
        before, after = sides(RUN_GUARD, "import os\n" + DIRNAME_4, RUN_GUARD_MOVED, "import os\n" + DIRNAME_3)
        b, a = targets(before, after, files_map((RUN_GUARD, RUN_GUARD_MOVED)))
        self.assertEqual((b, a), ([""], [""]))

    def test_pathlib_parents_index_rebased_is_equal(self) -> None:
        before_text = "import pathlib\nREPO = pathlib.Path(__file__).parents[3]\n"
        after_text = "import pathlib\nREPO = pathlib.Path(__file__).parents[2]\n"
        before, after = sides(RUN_GUARD, before_text, RUN_GUARD_MOVED, after_text)
        b, a = targets(before, after, files_map((RUN_GUARD, RUN_GUARD_MOVED)))
        self.assertEqual((b, a), ([""], [""]))

    def test_pathlib_parents_index_kept_is_unequal(self) -> None:
        text = "import pathlib\nREPO = pathlib.Path(__file__).parents[3]\n"
        before, after = sides(RUN_GUARD, text, RUN_GUARD_MOVED, text)
        b, a = targets(before, after, files_map((RUN_GUARD, RUN_GUARD_MOVED)))
        self.assertEqual((b, a), ([""], [".."]))

    def test_testdata_path_follows_its_moved_file_is_equal(self) -> None:
        text = 'from pathlib import Path\nDATA = Path(__file__).parent / "testdata" / "x.json"\n'
        before, after = sides(RUN_GUARD, text, RUN_GUARD_MOVED, text)
        # the loader takes only .go and .py files in files, so the map is built by hand
        moves = (RUN_GUARD, RUN_GUARD_MOVED), ("gate/runner/tests/testdata/x.json", "gate/tests/testdata/x.json")
        rmap = rename_map.RenameMap(2, "test: a move", files=tuple(rename_map.PathMove(a, b) for a, b in moves))
        b, a = targets(before, after, rmap)
        self.assertEqual((b, a), (["gate/tests/testdata/x.json"], ["gate/tests/testdata/x.json"]))

    def test_module_reading_another_modules_file_follows_its_move_is_equal(self) -> None:
        reader = (
            "import os\nfrom gate.bench import nets\n"
            "REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(nets.__file__))))\n"
            "SOURCE = os.path.abspath(nets.__file__)\n"
        )
        before, after = sides(
            "gate/bench/nets.py",
            "X = 1\n",
            "gate/ci/nets.py",
            "X = 1\n",
            **{"gate/bench/tests/test_nets.py": (reader, reader.replace("gate.bench import", "gate.ci import"))},
        )
        b, a = targets(before, after, files_map(("gate/bench/nets.py", "gate/ci/nets.py")))
        self.assertEqual((b, a), (["", "gate/ci/nets.py"], ["", "gate/ci/nets.py"]))

    def test_move_to_another_directory_at_the_same_depth_is_equal(self) -> None:
        text = "import os\n" + DIRNAME_4
        before, after = sides("gate/canary/tests/test_workflow.py", text, "gate/ci/tests/test_workflow.py", text)
        rmap = files_map(("gate/canary/tests/test_workflow.py", "gate/ci/tests/test_workflow.py"))
        self.assertEqual(targets(before, after, rmap), ([""], [""]))

    def test_moved_files_own_path_names_its_new_self(self) -> None:
        text = "SELF = __file__\n"
        before, after = sides(RUN_GUARD, text, RUN_GUARD_MOVED, text)
        b, a = targets(before, after, files_map((RUN_GUARD, RUN_GUARD_MOVED)))
        self.assertEqual((b, a), ([RUN_GUARD_MOVED], [RUN_GUARD_MOVED]))

    def test_move_within_one_directory_keeps_the_old_rule(self) -> None:
        text = "import os\n" + DIRNAME_4
        moved = "gate/runner/tests/test_run_guard_proc.py"
        before, after = sides(RUN_GUARD, text, moved, text)
        self.assertEqual(targets(before, after, files_map((RUN_GUARD, moved))), ([], []))
        self.assertEqual(rename_paths.path_refusals(before, after, files_map((RUN_GUARD, moved))), [])

    def test_a_schema_1_map_moving_across_directories_keeps_its_verdict(self) -> None:
        text = "import os\n" + DIRNAME_4
        before, after = sides(RUN_GUARD, text, RUN_GUARD_MOVED, text)
        data = json.dumps(
            {"schema": 1, "commit": "test: a move", "files": [{"from": RUN_GUARD, "to": RUN_GUARD_MOVED}]}
        )
        rmap = rename_map.load_map("test", data.encode())
        self.assertEqual(rmap.schema, 1)
        self.assertEqual(targets(before, after, rmap), ([], []))
        self.assertEqual(rename_paths.path_refusals(before, after, rmap), [])


class PathRefusalsTest(unittest.TestCase):
    """The three refusals, each on a moved module."""

    def refusals(self, text: str) -> list[str]:
        before, after = sides(RUN_GUARD, text, RUN_GUARD_MOVED, text)
        return rename_paths.path_refusals(before, after, files_map((RUN_GUARD, RUN_GUARD_MOVED)))

    def test_file_used_in_a_form_the_proof_does_not_evaluate_is_refused(self) -> None:
        self.assertEqual(
            self.refusals('HERE = __file__.rsplit("/", 1)[0]\n'),
            [
                "files[0]: gate.runner.tests.test_run_guard:1: __file__ is used in a form the proof does not "
                "evaluate; a move across directories needs the plant proof",
                "files[0]: gate.tests.test_run_guard:1: __file__ is used in a form the proof does not evaluate; "
                "a move across directories needs the plant proof",
            ],
        )

    def test_another_location_source_in_a_moved_module_is_refused(self) -> None:
        for text, source in (
            ("import os\nHERE = os.path.dirname(__spec__.origin)\n", "__spec__"),
            ("import inspect\nimport sys\nHERE = inspect.getfile(sys.modules[__name__])\n", "inspect.getfile"),
            ("import sys\nHERE = sys.modules[__name__].__file__\n", "a computed module's __file__"),
            ("HERE = __loader__.path\n", "__loader__"),
        ):
            with self.subTest(source=source):
                line = text.count("\n")
                self.assertEqual(
                    self.refusals(text),
                    [
                        f"files[0]: {module}:{line}: {source} is a location the proof does not evaluate; a move "
                        "across directories needs the plant proof"
                        for module in ("gate.runner.tests.test_run_guard", "gate.tests.test_run_guard")
                    ],
                )

    def test_a_module_reading_no_location_is_not_refused(self) -> None:
        self.assertEqual(self.refusals("import sys\nNAMES = sorted(sys.modules)\n"), [])

    def test_path_name_bound_twice_in_a_moved_module_is_refused(self) -> None:
        text = "import os\n" + DIRNAME_4 + "REPO = os.path.dirname(os.path.abspath(__file__))\n"
        self.assertEqual(
            self.refusals(text),
            [
                "files[0]: gate.runner.tests.test_run_guard:2: REPO holds a path and is bound more than once; the "
                "proof cannot tell which value a read sees",
                "files[0]: gate.tests.test_run_guard:2: REPO holds a path and is bound more than once; the proof "
                "cannot tell which value a read sees",
            ],
        )

    def test_an_absolute_path_in_a_path_expression_is_refused(self) -> None:
        self.assertEqual(
            self.refusals('import os\nX = os.path.join(os.path.dirname(__file__), "/etc")\n'),
            [
                "files[0]: gate.runner.tests.test_run_guard:2: an absolute path in a path expression",
                "files[0]: gate.tests.test_run_guard:2: an absolute path in a path expression",
            ],
        )

    def test_evaluated_forms_are_not_refused(self) -> None:
        text = "import os\nimport pathlib\n" + DIRNAME_4 + 'DATA = pathlib.Path(REPO) / "gate"\n'
        self.assertEqual(self.refusals(text), [])

    def test_path_uses_lists_each_maximal_expression(self) -> None:
        text = "import os\n" + DIRNAME_4 + 'X = os.path.join(REPO, "gate")\n'
        module = rename_scopes.index_modules({RUN_GUARD: text})["gate.runner.tests.test_run_guard"]
        uses, refused = rename_paths.path_uses(module, RUN_GUARD, {})
        self.assertEqual(refused, [])
        self.assertEqual([(u.line, u.target) for u in uses], [(2, ""), (3, "gate")])


if __name__ == "__main__":
    unittest.main()
