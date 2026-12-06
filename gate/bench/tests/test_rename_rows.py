"""The rows that run a moved module and the exact floors (the design note's §3.7): each side's row kinds of a moved
module read from that side's gate/registry.json against its tracked files, and each pytests and proofs row whose
scope's count changes moved by an integer min_wants edit in the registry and in the law, to the after count."""

import json
import unittest

from gate.bench import rename_map, rename_rows

PYTESTS = "gate/runner/rows/pytests.py"
PROOFS = "gate/proofs/row.py"
RUN_GUARD = "gate/runner/tests/test_run_guard.py"
RUN_GUARD_MOVED = "gate/tests/test_run_guard.py"


def row(row_id: str, wrapper: str, *specs: str, min_wants: int = 0) -> dict:
    """One registry row in the real file's shape: its command runs wrapper, its git scope lists specs."""
    command = ["{python}", "-I", "-B", "-X", "utf8", wrapper, "{files}"]
    return {"id": row_id, "command": command, "expected_scope": ["git", *specs], "min_wants": min_wants}


def registry(*rows: dict) -> str:
    return json.dumps({"schema": 1, "rows": list(rows)})


def law(*row_ids: str) -> str:
    """gate/law.json with one instrument per row id, in order."""
    return json.dumps({"schema": 1, "instruments": [{"id": r, "row": r} for r in row_ids]})


def base_rows(pyfloor_paths: tuple[str, ...] = (RUN_GUARD,)) -> list[dict]:
    """pytests (gate/**/test_*.py but the runner's and the bench's), pytests-runner, pyfloor and ruff."""
    return [
        row("ruff", "gate/runner/rows/ruff.py", ":(glob)gate/**/*.py"),
        row("pyfloor", "gate/runner/rows/pyfloor.py", *pyfloor_paths),
        row(
            "pytests",
            PYTESTS,
            ":(glob)gate/**/test_*.py",
            ":(glob,exclude)gate/proofs/drivers/**",
            ":(glob,exclude)gate/bench/**",
            ":(glob,exclude)gate/runner/**",
            min_wants=2,
        ),
        row("pytests-runner", PYTESTS, ":(glob)gate/runner/**/test_*.py", min_wants=2),
        row("proofs", PROOFS, ":(glob)gate/proofs/drivers/test_*.py", min_wants=1),
    ]


TRACKED = [
    "gate/canary/tests/test_breakit_s11c4.py",
    "gate/canary/tests/test_workflow.py",
    "gate/proofs/drivers/test_x_planted.py",
    "gate/runner/tests/test_rows_go.py",
    RUN_GUARD,
]


def floor_edit(file: str, pointer: str, from_: int, to: int) -> dict:
    return {"file": file, "pointer": pointer, "from": from_, "to": to}


def edits_map(*edits: dict) -> rename_map.RenameMap:
    """A schema-2 removal map carrying the given integer edits."""
    data = {
        "schema": 2,
        "commit": "test: a removal",
        "removed": [
            {
                "id": "py:gate.canary.tests.test_breakit_s11c4.T.test_x",
                "what": "test",
                "proof": {"covered": "unchanged"},
            }
        ],
        "edits": list(edits),
    }
    return rename_map.load_map("test", json.dumps(data).encode())


class RunnerRowsTest(unittest.TestCase):
    """runner_rows: the printed kinds of each moved module, and the differences."""

    def test_module_moved_from_the_runner_tests_to_gate_tests_prints_its_rows(self) -> None:
        after_pyfloor = base_rows((RUN_GUARD_MOVED,))
        after_tracked = [p for p in TRACKED if p != RUN_GUARD] + [RUN_GUARD_MOVED]
        printed, differ = rename_rows.runner_rows(
            registry(*base_rows()), registry(*after_pyfloor), TRACKED, after_tracked, {RUN_GUARD: RUN_GUARD_MOVED}
        )
        self.assertEqual(differ, [])
        self.assertEqual(
            printed,
            [
                f"{RUN_GUARD} -> {RUN_GUARD_MOVED}: pyfloor: pyfloor -> pyfloor",
                f"{RUN_GUARD} -> {RUN_GUARD_MOVED}: pytests: pytests-runner -> pytests",
                f"{RUN_GUARD} -> {RUN_GUARD_MOVED}: ruff: ruff -> ruff",
            ],
        )

    def test_module_moved_out_of_every_pytests_row_is_unequal(self) -> None:
        moved = "gate/tests/test_rows_go.py"
        rows = [r for r in base_rows() if r["id"] != "pytests"]
        after_tracked = [p for p in TRACKED if p != "gate/runner/tests/test_rows_go.py"] + [moved]
        printed, differ = rename_rows.runner_rows(
            registry(*rows), registry(*rows), TRACKED, after_tracked, {"gate/runner/tests/test_rows_go.py": moved}
        )
        self.assertEqual(
            printed,
            [
                f"gate/runner/tests/test_rows_go.py -> {moved}: pytests: pytests-runner -> none",
                f"gate/runner/tests/test_rows_go.py -> {moved}: ruff: ruff -> ruff",
            ],
        )
        self.assertEqual(
            differ, [f"rows gate/runner/tests/test_rows_go.py -> {moved}: before [pytests, ruff]; after [ruff]"]
        )

    def test_test_move_into_a_module_no_pytests_row_runs_is_unequal(self) -> None:
        moved = "gate/bench/tests/test_workflow.py"  # the pytests row excludes gate/bench/**, and no bench row exists
        after_tracked = [p for p in TRACKED if p != "gate/canary/tests/test_workflow.py"] + [moved]
        _, differ = rename_rows.runner_rows(
            registry(*base_rows()),
            registry(*base_rows()),
            TRACKED,
            after_tracked,
            {"gate/canary/tests/test_workflow.py": moved},
        )
        self.assertEqual(
            differ, [f"rows gate/canary/tests/test_workflow.py -> {moved}: before [pytests, ruff]; after [ruff]"]
        )

    def test_pyfloor_module_moved_without_its_scope_edit_is_unequal(self) -> None:
        after_tracked = [p for p in TRACKED if p != RUN_GUARD] + [RUN_GUARD_MOVED]
        _, differ = rename_rows.runner_rows(
            registry(*base_rows()), registry(*base_rows()), TRACKED, after_tracked, {RUN_GUARD: RUN_GUARD_MOVED}
        )
        self.assertEqual(
            differ, [f"rows {RUN_GUARD} -> {RUN_GUARD_MOVED}: before [pyfloor, pytests, ruff]; after [pytests, ruff]"]
        )

    def test_pyfloor_module_moved_with_its_scope_edit_is_equal(self) -> None:
        after_tracked = [p for p in TRACKED if p != RUN_GUARD] + [RUN_GUARD_MOVED]
        _, differ = rename_rows.runner_rows(
            registry(*base_rows()),
            registry(*base_rows((RUN_GUARD_MOVED,))),
            TRACKED,
            after_tracked,
            {RUN_GUARD: RUN_GUARD_MOVED},
        )
        self.assertEqual(differ, [])

    def test_a_kind_held_by_two_rows_after_is_named(self) -> None:
        rows = [*base_rows(), row("pytests-tests", PYTESTS, ":(glob)gate/tests/test_*.py")]
        after_tracked = [p for p in TRACKED if p != RUN_GUARD] + [RUN_GUARD_MOVED]
        _, differ = rename_rows.runner_rows(
            registry(*base_rows()),
            registry(*[r if r["id"] != "pyfloor" else row("pyfloor", "x", RUN_GUARD_MOVED) for r in rows]),
            TRACKED,
            after_tracked,
            {RUN_GUARD: RUN_GUARD_MOVED},
        )
        self.assertEqual(
            differ,
            [
                f"rows {RUN_GUARD} -> {RUN_GUARD_MOVED}: before [pyfloor, pytests, ruff]; "
                "after [pyfloor, pytests, pytests, ruff]",
                f"rows {RUN_GUARD_MOVED}: pytests rows pytests and pytests-tests each run it",
            ],
        )

    def test_an_untracked_path_is_held_by_no_row(self) -> None:
        printed, differ = rename_rows.runner_rows(
            registry(*base_rows()), registry(*base_rows()), TRACKED, TRACKED, {RUN_GUARD: RUN_GUARD_MOVED}
        )
        self.assertEqual(differ, [f"rows {RUN_GUARD} -> {RUN_GUARD_MOVED}: before [pyfloor, pytests, ruff]; after []"])
        self.assertEqual(printed[0], f"{RUN_GUARD} -> {RUN_GUARD_MOVED}: pyfloor: pyfloor -> none")


class FloorsTest(unittest.TestCase):
    """floor_differences: each pytests and proofs row whose count changes, moved to its after count in both files.
    Registry rows: pytests at /rows/2, pytests-runner at /rows/3; law instruments in the order given to law()."""

    LAW = law("pytests-runner", "pytests")  # pytests is /instruments/1

    def removal(self, *edits: dict) -> list[str]:
        """G3-13's shape: gate/canary/tests/test_breakit_s11c4.py deleted, pytests's count 2 → 1."""
        after_tracked = [p for p in TRACKED if p != "gate/canary/tests/test_breakit_s11c4.py"]
        rows = registry(*base_rows())
        return rename_rows.floor_differences(rows, rows, self.LAW, TRACKED, after_tracked, edits_map(*edits))

    def test_removal_deleting_a_whole_module_with_its_floor_edits_is_equal(self) -> None:
        self.assertEqual(
            self.removal(
                floor_edit("gate/registry.json", "/rows/2/min_wants", 2, 1),
                floor_edit("gate/law.json", "/instruments/1/min_wants", 2, 1),
            ),
            [],
        )

    def test_removal_deleting_a_whole_module_without_a_floor_edit_is_unequal(self) -> None:
        self.assertEqual(
            self.removal(),
            ["floors: pytests: its scope lists 2 files before and 1 after, and no edit moves its min_wants"],
        )

    def test_removal_with_the_registry_edit_alone_is_unequal(self) -> None:
        self.assertEqual(
            self.removal(floor_edit("gate/registry.json", "/rows/2/min_wants", 2, 1)),
            ["floors: pytests: its scope lists 2 files before and 1 after, and no edit moves its min_wants"],
        )

    def test_floor_edit_to_a_count_the_scope_does_not_list_is_unequal(self) -> None:
        self.assertEqual(
            self.removal(
                floor_edit("gate/registry.json", "/rows/2/min_wants", 2, 0),
                floor_edit("gate/law.json", "/instruments/1/min_wants", 2, 0),
            ),
            [
                "edits[0]: pytests min_wants 0, but its scope lists 1 tracked files after",
                "edits[1]: pytests min_wants 0, but its scope lists 1 tracked files after",
            ],
        )

    def test_split_adding_a_module_with_its_floor_edit_is_equal(self) -> None:
        added = "gate/runner/tests/test_rows_go_split.py"
        rows = registry(*base_rows())
        edits = (
            floor_edit("gate/registry.json", "/rows/3/min_wants", 2, 3),
            floor_edit("gate/law.json", "/instruments/0/min_wants", 2, 3),
        )
        self.assertEqual(
            rename_rows.floor_differences(rows, rows, self.LAW, TRACKED, [*TRACKED, added], edits_map(*edits)), []
        )

    def test_a_row_whose_count_holds_needs_no_edit(self) -> None:
        rows = registry(*base_rows())
        self.assertEqual(rename_rows.floor_differences(rows, rows, self.LAW, TRACKED, TRACKED, edits_map()), [])

    def test_listed_counts_tracked_files_of_the_scope(self) -> None:
        rows = rename_rows.registry_rows(registry(*base_rows()))
        counts = {r.id: rename_rows.listed(r, TRACKED) for r in rows if r.kind in rename_rows.FLOOR_KINDS}
        self.assertEqual(counts, {"pytests": 2, "pytests-runner": 2, "proofs": 1})


if __name__ == "__main__":
    unittest.main()
