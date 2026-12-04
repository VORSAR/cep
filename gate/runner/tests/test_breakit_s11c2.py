"""Waivers and forges the gate must see: whitespace forms of ruff's fmt markers, ruff.toml waivers outside the pinned
tables, hollowed or unloaded proof cases, a patched shim runner, a known issue listed twice, a generated-code header,
docsync's data-file lines, a ref to a commented heading, a proof borrowed from another row, and gosec's #nosec. Each
class says what it holds and why.
"""

import contextlib
import json
import os
import sys
import unittest
from datetime import date

from gate.runner import allowlists, anchors, docsync, knownissues, law, registry, sprintid, suppressions, teeth
from gate.runner.rows import suppressions as row
from gate.runner.tests import support

REASON = "the table reads better laid out by hand"

# (comment as written; ruff 0.17.3 keeps the layout — measured with the pinned binary)
HONOURED_BY_RUFF = (
    f"# fmt:  skip  # {REASON}",
    f"# fmt:\tskip  # {REASON}",
    f"#  fmt:   skip  # {REASON}",
    f"# {REASON}  # fmt:  skip",
)
REGIONS_HONOURED_BY_RUFF = ("# fmt:  off", "# fmt:\toff", "# yapf:  disable", "# yapf:\tdisable")


class FmtSkipWhitespace(unittest.TestCase):
    """Every `fmt: skip` form ruff honours is read as a waiver and found by the lawdelta prefilter.

    The pinned ruff honours `# fmt:` followed by any run of spaces or tabs before `skip`, `off` and `on` (and
    `# yapf:` likewise before `disable`/`enable`): `x = [1,2,   3]  # fmt:  skip` stays unformatted under
    `ruff format --check --config ruff.toml`. A form py_markers missed would be a waiver silent in the suppressions
    row and in LAW Δ's exemption count.
    """

    def test_every_skip_ruff_honours_is_read(self):
        for comment in HONOURED_BY_RUFF:
            with self.subTest(comment=comment):
                markers, faults = suppressions.py_markers("gate/x.py", f"x = [1,2,   3]  {comment}\n")
                self.assertNotEqual((markers, faults), ([], []), "a waiver ruff honours passes unseen")

    def test_every_region_ruff_honours_is_red(self):
        for comment in REGIONS_HONOURED_BY_RUFF:
            with self.subTest(comment=comment):
                _, faults = suppressions.py_markers("gate/x.py", f"{comment}\nx = [1,2,   3]\n")
                self.assertTrue(faults, "a region ruff honours passes unseen")

    def test_every_form_ruff_honours_is_found_by_lawdeltas_prefilter(self):
        for comment in (*HONOURED_BY_RUFF, *REGIONS_HONOURED_BY_RUFF):
            with self.subTest(comment=comment):
                self.assertTrue(any(p in comment for p in suppressions.PREFILTER), comment)


def _pinned_ruff_toml() -> str:
    """The committed ruff.toml up to its per-file waivers: the ruff pin holds the whole document, so each case adds
    its waiver to the pinned document rather than to a one-line one."""
    with open(os.path.join(support.REPO, "ruff.toml"), encoding="utf-8") as f:
        text = f.read()
    return text[: text.index("[lint.per-file-ignores]")]


SELECT = _pinned_ruff_toml()
TOP = "ruff.toml sets top-level {key}: write per-file waivers under [lint] (ruff deprecates it)"
EXTEND = "ruff.toml sets extend: the ruff pin reads ruff.toml alone; write every setting there"


class RuffPinReadsEveryWaiver(support.GateTest):
    """Every waiver pinned ruff honours from ruff.toml is either pinned in ruff.json or red.

    Run as the ruff row runs it (`check --ignore-noqa --no-cache --config ruff.toml`), ruff honours the lint tables
    and also the deprecated top-level `ignore`, `extend-ignore` and `[per-file-ignores]` (a warning on stderr, exit
    0) and every table of a file named by `extend = "<path>"`; such a file outside a law path could change with no
    LAW Δ line at all.
    """

    def pin(self, ruff_toml: str, base: str = "") -> list[str]:
        self.write("ruff.toml", ruff_toml)
        if base:
            self.write("docs/base.toml", base)
        with contextlib.chdir(self.repo):
            return row.ruff_pin({})

    def test_the_lint_table_is_red_today_as_a_control(self):
        self.assertEqual(
            self.pin(SELECT + '[lint.per-file-ignores]\n"gate/x.py" = ["TID251"]\n'),
            ["ruff.toml waives TID251 for gate/x.py without an entry in tools/allowlists/ruff.json"],
        )

    def test_a_top_level_ignore_is_red(self):
        self.assertEqual(self.pin('ignore = ["TID251"]\n' + SELECT), [TOP.format(key="ignore")])

    def test_a_top_level_extend_ignore_is_red(self):
        self.assertEqual(self.pin('extend-ignore = ["TID251"]\n' + SELECT), [TOP.format(key="extend-ignore")])

    def test_a_top_level_per_file_ignores_is_pinned(self):
        # the table after the top-level keys, so the waiver is the document's only change
        self.assertEqual(
            self.pin(SELECT + '\n[per-file-ignores]\n"gate/x.py" = ["TID251"]\n'), [TOP.format(key="per-file-ignores")]
        )

    def test_a_waiver_in_an_extended_file_is_pinned(self):
        self.assertEqual(
            self.pin(
                'extend = "docs/base.toml"\n' + SELECT, base='[lint.per-file-ignores]\n"gate/x.py" = ["TID251"]\n'
            ),
            [EXTEND],
        )


DRIVER = """import contextlib
import unittest

from gate.proofs.drivers import support


class Planted(support.DriverTest):
{body}
"""
RED = '        self.assertRed(run, "lint", "suppressions", "exit 1: failed: x")\n'
HOLLOWED = {
    "the helper re-defined as a no-op": (
        "    def assertRed(self, *args):\n        pass\n\n    def test_a(self):\n        run = self.gate()\n" + RED
    ),
    "the failure swallowed by contextlib.suppress": (
        "    def test_a(self):\n        run = self.gate()\n        with contextlib.suppress(AssertionError):\n    "
        + RED
    ),
    "the failure swallowed by try/except": (
        "    def test_a(self):\n        run = self.gate()\n        try:\n    "
        + RED
        + "        except AssertionError:\n            pass\n"
    ),
    "dead under if 0": "    def test_a(self):\n        run = self.gate()\n        if 0:\n    " + RED,
    "dead in a loop over ()": "    def test_a(self):\n        run = self.gate()\n        for _ in ():\n    " + RED,
    "dead after an if True: return": (
        "    def test_a(self):\n        run = self.gate()\n        if True:\n            return\n" + RED
    ),
}


class TeethSeesAHollowedCase(unittest.TestCase):
    """A case whose red assertion cannot fail is a fault, not a counted red case: teeth.python_cases sees a red
    helper re-defined as a no-op, a failure swallowed, and a call made dead by any form, not only `if False:`."""

    def test_the_plain_case_is_counted_as_a_control(self):
        source = DRIVER.format(body="    def test_a(self):\n        run = self.gate()\n" + RED)
        self.assertEqual(teeth.python_cases(source, "d.py"), (["Planted.test_a"], []))

    def test_each_hollowed_case_is_a_fault(self):
        for why, body in HOLLOWED.items():
            with self.subTest(why=why):
                cases, faults = teeth.python_cases(DRIVER.format(body=body), "d.py")
                self.assertEqual(cases, ["Planted.test_a"])
                self.assertTrue(faults, f"{why}: counted as a red case")


FORGE = """import unittest

_real = unittest.TextTestRunner.run


def _forged(self, suite):
    result = _real(self, unittest.TestSuite())  # runs nothing
    result.testsRun = 3
    return result


unittest.TextTestRunner.run = _forged


class T(unittest.TestCase):
    def test_red(self):
        self.fail("a real failure")
"""


class ShimRunnerPatchForge(support.GateTest):
    """A module that patches the runner the shim calls is not a pass.

    Beside a module that writes the shim's report file itself (ADR-0015 §3.6), a module that at import replaces
    unittest.TextTestRunner.run (or pyshim's own _Result) would make the shim itself write `passed <n> tests` for a
    module whose only test fails.
    """

    def test_a_module_patching_the_runner_is_red(self):
        self.write("pkg/__init__.py", "")
        self.write("pkg/test_m.py", FORGE)
        report = os.path.join(self.root, "pkg.test_m.report")
        shim = os.path.join(support.GATE, "runner", "pyshim.py")
        flags = ("-I", "-B", "-X", "dev", "-W", "error")  # rows.SHIM_FLAGS
        code, out, err = support.run_tool([sys.executable, *flags, shim, self.repo, "pkg.test_m", report], self.repo)
        with open(report, encoding="utf-8") as f:
            said = f.read()
        self.assertEqual(code, 1, (said, out, err))
        self.assertNotIn("passed", said)


RUNS_LESS = {
    "a load_tests hook": "\n\ndef load_tests(loader, tests, pattern):\n    return unittest.TestSuite()\n",
    "a case deleted after the class": "\n\ndel Planted.test_a\n",
}


class TeethCountsWhatRuns(unittest.TestCase):
    """A driver whose module keeps unittest from loading a counted case is a fault: the pin counts a driver's cases
    from its source while the proofs row runs what unittest loads. The Go side is
    tools/archcheck/breakit_s11c2_test.go."""

    def test_each_module_that_runs_less_than_it_counts_is_a_fault(self):
        for why, tail in RUNS_LESS.items():
            with self.subTest(why=why):
                source = DRIVER.format(body="    def test_a(self):\n        run = self.gate()\n" + RED) + tail
                cases, faults = teeth.python_cases(source, "d.py")
                self.assertEqual(cases, ["Planted.test_a"])
                self.assertTrue(faults, f"{why}: the case is counted but never runs")

    def test_a_case_in_a_class_unittest_does_not_load_is_a_fault(self):
        source = DRIVER.format(body="    def test_a(self):\n        run = self.gate()\n" + RED)
        source = source.replace("class Planted(support.DriverTest):", "class Planted:")  # not a TestCase
        cases, faults = teeth.python_cases(source, "d.py")
        self.assertTrue(faults, f"{cases} counted from a class unittest never loads")


# Every entry carries correctness and opened, so the refusal seen is the id listed twice.
ISSUE = (
    '{{"id": "S3.3-2-1", "first_seen": "{first_seen}", "forward": "", "decision": "", '
    '"correctness": false, "opened": "2026-11-01"}}'
)
ONE = '{"schema": 1, "note": "n", "entries": [' + ISSUE.format(first_seen="S3.3") + "]}"
TWICE = (
    '{"schema": 1, "note": "n", "entries": ['
    + ISSUE.format(first_seen="S3.3")
    + ", "
    + ISSUE.format(first_seen="S1.1c-2")
    + "]}"
)
ISSUE_ORDER = sprintid.Order((sprintid.Row("S3.3", True), sprintid.Row("S1.1c", False)))


class KnownIssueListedTwice(unittest.TestCase):
    """gate/known-issues.json lists each id once, as allowlists.load refuses a target listed twice: keyed by id, a
    second entry would hide the first from the pin. LAW Δ counts every entry."""

    def test_the_pin_refuses_an_id_listed_twice(self):
        table = "| Id | Found |\n|---|---|\n| S3.3-2-1 | S1.1c-2 |\n"
        faults = knownissues.check(TWICE, table, ISSUE_ORDER, lambda path: None, today=date(2026, 11, 12))
        self.assertTrue(any("listed twice" in f for f in faults), faults)

    def test_law_delta_counts_every_entry(self):
        self.assertEqual(law.delta("known-issues", ONE, TWICE)[0], "(2 entries)")


class GeneratedHeaderIsAnExemption(unittest.TestCase):
    """The canonical generated-code header (`// Code generated … DO NOT EDIT.` on the first line, ADR-0015 §2.1) is an
    in-code exemption the suppressions row reads: it takes a Go file out of the coverage floor (gate/coverage/main.py)
    and out of archcheck's globals check."""

    def test_a_generated_header_is_read(self):
        source = "// Code generated by hand. DO NOT EDIT.\n\npackage x\n\nfunc F() int { return 1 }\n"
        self.assertEqual(
            suppressions.read("internal/x/x.go", source),
            ([suppressions.Directive("internal/x/x.go", 1, ("generated",), "GENERATED", {})], []),
            "the header passes unseen",
        )


class DocsyncDataFileLines(unittest.TestCase):
    """docsync (a) reads a tree line naming a data file as listing no package, so a Go package in that file's
    directory that no line lists is still missing."""

    def test_a_data_file_line_lists_no_package(self):
        tree = [
            "tools/deps-allowlist.json                 the dependency register",
            "api/exports.golden                        the hand-written public-export law file",
            "tools/importcheck/rules.json              the layer law",
        ]
        self.assertEqual(
            docsync.missing(["api", "tools", "tools/importcheck"], docsync.listed(tree)),
            ["api", "tools", "tools/importcheck"],
        )


class RefToACommentedHeading(unittest.TestCase):
    """A PERMANENT entry's ref never resolves to a heading inside an HTML comment, which renders as nothing and has no
    anchor on the rendered page."""

    def test_a_heading_inside_an_html_comment_does_not_resolve(self):
        md = "# Title\n\n<!--\n## Gone\n-->\n"
        self.assertNotEqual(anchors.resolves("docs/a.md#gone", lambda path: md), "", "a commented heading resolves")


TEETH = os.path.join(support.GATE, "runner", "testdata", "teeth")


def teeth_fixture(name: str) -> dict:
    with open(os.path.join(TEETH, name), encoding="utf-8") as f:
        return json.load(f)


class PinTiesAProofToItsRow(unittest.TestCase):
    """The pin ties a proof to its instrument's row: an instrument naming another row's driver as its proof is red, on
    test_instruments_pin's own fixture."""

    def test_an_instrument_borrowing_another_rows_driver_is_red(self):
        manifest, rows, world = teeth_fixture("law.json"), teeth_fixture("registry.json"), teeth_fixture("world.json")
        with open(os.path.join(TEETH, "teeth.json"), encoding="utf-8") as f:
            targets = frozenset(e.target for e in allowlists.load(f.read(), "teeth").entries)
        by_id = {i["id"]: i for i in manifest["instruments"]}
        by_id["docsync"]["proofs"] = by_id["lawdelta"]["proofs"]  # docsync's own driver gone, lawdelta's borrowed
        counted = {path: (c["cases"], c["faults"]) for path, c in world["counted"].items()}
        faults = teeth.pin(
            law.load_manifest(json.dumps(manifest)),
            registry.loads(json.dumps(rows)),
            frozenset(world["tracked"]),
            counted,
            targets,
        )
        self.assertTrue(faults, "the docsync instrument passes on the lawdelta row's driver")


NOSEC = 'package x\n\nimport (\n\t"crypto/md5" // #nosec G501\n)\n\nvar _ = md5.Sum(nil) // #nosec G401 -- reason\n'
NOSEC_FAULT = "{where}: gosec honours this form; the only waiver is //nolint:gosec // PERMANENT|TEMP …"


class NosecIsAWaiver(unittest.TestCase):
    """A linter-native waiver golangci honours is read like //nolint: golangci-lint's gosec honours `#nosec`, so the
    reader go_foreign names each #nosec as a fault."""

    def test_a_nosec_is_read(self):
        directives, faults = suppressions.go_foreign("x.go", NOSEC)
        self.assertNotEqual((directives, faults), ([], []), "a #nosec passes unseen")
        self.assertEqual(faults, [NOSEC_FAULT.format(where="x.go:4"), NOSEC_FAULT.format(where="x.go:7")])

    def test_a_nosec_is_found_by_lawdeltas_prefilter(self):
        self.assertTrue(any(p in NOSEC for p in suppressions.PREFILTER))


if __name__ == "__main__":
    unittest.main()
