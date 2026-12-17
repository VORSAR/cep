"""The deps register's graph-only guard and its entries' `sprint` and `ref` fields, on fixtures.

`deps.compare(modules, graph, entries, gomods, read, ctx)`: a graph node selected by neither build list is red;
every entry carries `sprint` and `ref`, checked by `allowlists.sprint_fault` and `allowlists.ref_fault` with an
injected `allowlists.EntryContext`, each fault `deps: <module>: <why>`.

These tests build Entry by keyword with `sprint` and `ref` named, so they do not depend on its field order. A
graph-only node with no entry gets both lines: the guard's, beside its allowlist check's.
"""

import json
import unittest
from datetime import date

from gate.runner import allowlists, deps, sprintid
from gate.runner.tests.support_deps import REF

ORDER = sprintid.Order(tuple(sprintid.Row(id, closed) for id, closed in (("S1.1a-1", True), ("S1.1c", False))))


def resolve(ref: str) -> str:
    return "" if ref == REF else f"{ref.split('#')[0]} has no heading #{ref.split('#')[-1]}"


SPRINT_AND_REF_CTX = allowlists.EntryContext(
    today=date(2026, 11, 12),
    tier="T2",
    order=ORDER,
    current=sprintid.parse("S1.1c-2"),
    issues=frozenset(),
    resolve=resolve,
)


def approved_entry(module: str, sprint: str = "S1.1c-1", ref: str = REF) -> deps.Entry:
    return deps.Entry(
        module=module,
        version="v1.0.0",
        scope="runtime",
        license="MIT",
        approved="2026-11-11",
        why="a fixture",
        sprint=sprint,
        ref=ref,
    )


def register_faults(modules, graph, entries):
    return deps.compare(modules, frozenset(graph), entries, list(deps.GOMODS), lambda d: None, SPRINT_AND_REF_CTX)


def entry_json(**over: str) -> dict:
    e = {
        "module": "example.com/a",
        "version": "v1.0.0",
        "scope": "runtime",
        "license": "MIT",
        "approved": "2026-11-11",
        "why": "a fixture",
        "sprint": "S1.1c-1",
        "ref": REF,
    }
    e.update(over)
    return e


class RegisterSprintAndRef(unittest.TestCase):
    def test_a_good_entry_passes(self):
        self.assertEqual(
            register_faults(
                [deps.Module("example.com/a", "v1.0.0", "", False)],
                ["example.com/a"],
                [approved_entry("example.com/a")],
            ),
            [],
        )

    def test_a_graph_node_selected_by_neither_build_list_is_red(self):
        self.assertEqual(
            register_faults([], ["example.com/g"], [approved_entry("example.com/g")]),
            ["deps: example.com/g is in the module graph and selected by neither module's build list"],
        )

    def test_a_sprint_after_the_marker_is_red(self):
        self.assertEqual(
            register_faults(
                [deps.Module("example.com/a", "v1.0.0", "", False)],
                ["example.com/a"],
                [approved_entry("example.com/a", sprint="S1.1c-9")],
            ),
            ["deps: example.com/a: sprint S1.1c-9 is after the current sprint S1.1c-2"],
        )

    def test_an_unresolved_ref_is_red(self):
        bad = "docs/sprints/decisions.md#gone"
        self.assertEqual(
            register_faults(
                [deps.Module("example.com/a", "v1.0.0", "", False)],
                ["example.com/a"],
                [approved_entry("example.com/a", ref=bad)],
            ),
            ["deps: example.com/a: docs/sprints/decisions.md has no heading #gone"],
        )

    def test_the_loader_reads_sprint_and_ref(self):
        text = json.dumps({"schema": 1, "note": "n", "modules": [entry_json()]})
        self.assertEqual(deps.load_allowlist(text), (approved_entry("example.com/a"),))

    def test_an_entry_missing_sprint_or_ref_is_refused(self):
        for key in ("sprint", "ref"):
            with self.subTest(key=key):
                e = entry_json()
                del e[key]
                with self.assertRaises(ValueError) as cm:
                    deps.load_allowlist(json.dumps({"schema": 1, "note": "n", "modules": [e]}))
                self.assertIn(f"missing ['{key}']", str(cm.exception))


if __name__ == "__main__":
    unittest.main()
