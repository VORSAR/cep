"""What the move proof stands on: the reach rule (gate/runner/testreach.py) holds on both sides of a commit, so every
reader of a test or support module's name is in sight, and loading a test module does nothing but bind names.

The gate's testreach row judges only the commits it runs on, so the proof runs the rule itself, on each side, and
refuses on any finding. The lookups the rule allows are read from this proof's own tree, never from a side: a commit
cannot waive its own. A commit that changes a function holding one is refused, since what it looks up is not in sight.
"""

import ast
import os
from collections.abc import Collection, Mapping

from gate.bench import rename_map
from gate.runner import testreach

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
RELIES = "the proof relies on the testreach rule"
SIDES = ("before", "after")

LOOKUP = "{} finds a module or its names at run time; import what is read"
PROGRAM = "{!r} imports the test module {}; a moved name would break the program it holds"
BENCH, DRIVERS, RUNNER = "gate.bench.tests.support", "gate.proofs.drivers.support", "gate.runner.tests.support"
_FROM_BENCH = PROGRAM.format("from gate.bench.tests import support", BENCH)
_FROM_DRIVERS = PROGRAM.format("from gate.proofs.drivers import support", DRIVERS)
_FROM_RUNNER = PROGRAM.format("from gate.runner.tests import support", RUNNER)
_FROM_RUNNER_TOO = PROGRAM.format("from gate.runner.tests import support, test_y as ty", RUNNER)
# The findings of commits older than the rule, (path, the finding's text) -> the module whose readers it hides, "" for
# none. The sprint proves each of its commits again at its end, and those before the rule carry what was rewritten when
# it came. A commit that takes a name out of a hidden module on such a side is refused. The sprint's close-out deletes
# this table.
PAST_SITES: Mapping[tuple[str, str], str] = {
    ("gate/bench/tests/support.py", LOOKUP.format("sys.modules")): BENCH,
    ("gate/bench/tests/support.py", "__name__ is the module's own name; a moved test would read another"): "",
    ("gate/bench/tests/test_renamecheck.py", LOOKUP.format("importlib.import_module")): "",
    ("gate/bench/tests/test_testledger.py", _FROM_BENCH): BENCH,
    ("gate/runner/tests/test_breakit_s11c2.py", _FROM_DRIVERS): DRIVERS,
    ("gate/runner/tests/test_rows_testimports.py", _FROM_DRIVERS): DRIVERS,
    ("gate/runner/tests/test_rows_testimports.py", _FROM_RUNNER): RUNNER,
    ("gate/runner/tests/test_rows_testimports.py", _FROM_RUNNER_TOO): RUNNER,
    ("gate/runner/tests/test_stop_children.py", _FROM_DRIVERS): DRIVERS,
    ("gate/runner/tests/test_teeth.py", _FROM_DRIVERS): DRIVERS,
}


def module_of(path: str) -> str:
    return testreach.module_name(path)


class Ground:
    """Both sides of a commit read once: why the proof cannot stand on them, and who reads a name at the after side."""

    def __init__(self, before: Mapping[str, str], after: Mapping[str, str]) -> None:
        self.texts = (before, after)
        self.unparsed: list[str] = []
        self.code: list[testreach.Code | None] = []
        for name, texts in zip(SIDES, self.texts, strict=True):
            try:
                self.code.append(testreach.Code(texts))
            except SyntaxError as e:
                self.unparsed.append(f"{name}: {e.filename}:{e.lineno}: does not parse: {e.msg}")
                self.code.append(None)

    def refusals(self, rmap: rename_map.RenameMap, changed: Collection[str]) -> list[str]:
        if self.unparsed:
            return self.unparsed
        sites = _allowed_sites()
        refused = self._out_of_scope(rmap)
        hidden: dict[str, str] = {}
        for side, code in zip(SIDES, self.code, strict=True):
            live, _ = testreach.waived(code.findings(), sites)
            for finding in live:
                module = PAST_SITES.get((finding.path, finding.text))
                if module is None:
                    refused.append(f"{side}: {finding}; {RELIES}")
                elif module:
                    hidden.setdefault(module, f"{side}: {finding.path}:{finding.line}")
        for module in sorted(self._losing(rmap, changed) & hidden.keys()):
            refused.append(
                f"{hidden[module]} hides who reads {module}, and this commit takes names out of it; {RELIES}"
            )
        for site in sorted(sites):
            path, _, rest = site.partition("::")
            qualname = rest.rpartition(" ")[0]
            if self._text_of(0, path, qualname) != self._text_of(1, path, qualname):
                refused.append(f"{site} is an exception of testreach and changes")
        return refused

    def _out_of_scope(self, rmap: rename_map.RenameMap) -> list[str]:
        """The test modules the map names that the rule does not judge: who reads one of their names is not known."""
        named: list[tuple[str, str]] = []
        for i, move in enumerate(rmap.moves):
            named += [(f"moves[{i}]", move.from_), (f"moves[{i}]", move.to)]
        for key, entries in (("removed", rmap.removed), ("changed", rmap.changed)):
            for i, entry in enumerate(entries):
                named += [(f"{key}[{i}]", module) for module in self._module_in(entry.id.removeprefix("py:"))]
        outside = {(at, m) for at, m in named if not testreach.is_test_code(m.replace(".", "/") + ".py")}
        return [f"{at}: {m} is no test code the testreach rule judges; {RELIES}" for at, m in sorted(outside)]

    def _module_in(self, dotted: str) -> list[str]:
        """The module of either side a dotted test id starts with."""
        parts = dotted.split(".")
        for cut in range(len(parts), 0, -1):
            path = "/".join(parts[:cut]) + ".py"
            if any(path in texts for texts in self.texts):
                return [".".join(parts[:cut])]
        return []

    def _losing(self, rmap: rename_map.RenameMap, changed: Collection[str]) -> set[str]:
        """The modules a commit may take a name out of: a moved name's, and, in a removal or a body change, each one
        that changes."""
        if rmap.moves:
            return {move.from_ for move in rmap.moves if move.decls}
        return {module_of(path) for path in changed if path.endswith(".py")}

    def _text_of(self, side: int, path: str, qualname: str) -> str:
        node = self.code[side].function(path, qualname)
        return "" if node is None else ast.unparse(node)

    def reader(self, module: str, name: str) -> str:
        """`<path>:<line>` of the first read of a module's name at the after side, "" when nothing reads it there. A
        module the rule does not judge may be read in ways it does not list, so each of its names counts as read."""
        if not testreach.is_test_code(module.replace(".", "/") + ".py"):
            return f"code outside the rule's scope, which {module} is not in,"
        places = self.code[1].visible_reads().get((module, name), [])
        return "{}:{}".format(*places[0]) if places else ""


def _allowed_sites() -> list[str]:
    with open(os.path.join(REPO, *testreach.LIST.split("/")), encoding="utf-8") as f:
        return testreach.sites(f.read())
