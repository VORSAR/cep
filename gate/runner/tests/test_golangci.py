"""The smells row's config pin and report reader.

The expected document (DESIGN_TOML) is the pinned golangci-lint configuration, the `_test.go` `[fmtprint]` exclusion
included, copied here by hand, never produced by the code under test. Every expected difference line has one of three
forms: "<name>: <path>: <got!r> ≠ pinned <want!r>", "<name>: <path>: not pinned (remove it)", "<name>: <path>:
missing (pinned <want!r>)".
"""

import copy
import json
import os
import tempfile
import tomllib
import unittest

from gate.runner import golangci
from gate.runner.tests.support_rows import DESIGN_TOML
from gate.runner.tests.support_rows_smells import MODULE, UNCLAIMED, package

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
TESTDATA = os.path.join(REPO, "gate", "runner", "testdata", "golangci")


NAME = ".golangci.toml"


def design() -> dict:
    return tomllib.loads(DESIGN_TOML)


def at(doc: dict, *keys: str) -> dict:
    for key in keys:
        doc = doc[key]
    return doc


def edits() -> list[tuple[str, object, str]]:
    """(subTest name, edit(doc) -> None, an expected line or a "<prefix>…" path prefix)."""

    def put(*path, value):
        def edit(doc):
            at(doc, *path[:-1])[path[-1]] = value

        return edit

    def drop(*path):
        def edit(doc):
            del at(doc, *path[:-1])[path[-1]]

        return edit

    def add_exclusion_rule(doc):
        doc["linters"]["exclusions"]["rules"].append({"path": "x", "linters": ["lll"]})

    def less_errcheck(doc):
        doc["linters"]["settings"]["errcheck"]["exclude-functions"].remove("(hash.Hash).Write")

    def less_revive(doc):
        doc["linters"]["enable"].remove("revive")

    def formats(doc):
        doc["output"]["formats"] = {"json": {"path": "x.json"}}

    return [
        (
            "issues.new-from-rev",
            put("issues", "new-from-rev", value="HEAD"),
            "issues.new-from-rev: not pinned (remove it)",
        ),
        (
            "issues.new-from-patch",
            put("issues", "new-from-patch", value="x.patch"),
            "issues.new-from-patch: not pinned (remove it)",
        ),
        ("issues.whole-files", put("issues", "whole-files", value=True), "issues.whole-files: not pinned (remove it)"),
        ("run.tests=false", put("run", "tests", value=False), "run.tests: False ≠ pinned True"),
        (
            "max-issues-per-linter removed",
            drop("issues", "max-issues-per-linter"),
            "issues.max-issues-per-linter: missing (pinned 0)",
        ),
        ("max-same-issues removed", drop("issues", "max-same-issues"), "issues.max-same-issues: missing (pinned 0)"),
        ("uniq-by-line=true", put("issues", "uniq-by-line", value=True), "issues.uniq-by-line: True ≠ pinned False"),
        (
            'generated="lax"',
            put("linters", "exclusions", "generated", value="lax"),
            "linters.exclusions.generated: 'lax' ≠ pinned 'disable'",
        ),
        (
            "funlen.statements=-1",
            put("linters", "settings", "funlen", "statements", value=-1),
            "linters.settings.funlen.statements: -1 ≠ pinned 100000",
        ),
        (
            "exclude-godoc-examples removed",
            drop("linters", "settings", "forbidigo", "exclude-godoc-examples"),
            "linters.settings.forbidigo.exclude-godoc-examples: missing (pinned False)",
        ),
        ('exclusions.paths=["x"]', put("linters", "exclusions", "paths", value=["x"]), "linters.exclusions.paths…"),
        ("one exclusions.rules entry added", add_exclusion_rule, "linters.exclusions.rules…"),
        ('run.build-tags=["x"]', put("run", "build-tags", value=["x"]), "run.build-tags…"),
        ("output.formats.json.path", formats, "output.formats…"),
        (
            'severity.default="warning"',
            put("severity", "default", value="warning"),
            "severity.default: 'warning' ≠ pinned 'error'",
        ),
        (
            "errcheck.disable-default-exclusions removed",
            drop("linters", "settings", "errcheck", "disable-default-exclusions"),
            "linters.settings.errcheck.disable-default-exclusions: missing (pinned True)",
        ),
        ("one exclude-functions entry removed", less_errcheck, "linters.settings.errcheck.exclude-functions…"),
        ("enable minus revive", less_revive, "linters.enable…"),
    ]


class PinnedDocument(unittest.TestCase):
    def assert_named(self, lines: list[str], expected: str) -> None:
        self.assertTrue(lines, "an edit gave no difference")
        for line in lines:
            self.assertTrue(line.startswith(f"{NAME}: "), line)
        if expected.endswith("…"):
            prefix = f"{NAME}: {expected.removesuffix('…')}"
            self.assertTrue(any(line.startswith(prefix) for line in lines), (prefix, lines))
        else:
            self.assertIn(f"{NAME}: {expected}", lines)

    def test_the_committed_config_equals_pinned(self):
        with open(os.path.join(REPO, golangci.CONFIG), "rb") as f:
            doc = golangci.load(f.read().decode("utf-8"))
        self.assertEqual(golangci.differences(doc), [])
        self.assertEqual(doc, design())  # the committed file is DESIGN_TOML's document

    def test_each_hiding_edit_is_named(self):
        self.assertEqual(golangci.differences(design()), [])  # witness: the unedited document has no difference
        for name, edit, expected in edits():
            with self.subTest(name):
                doc = design()
                edit(doc)
                self.assertNotEqual(doc, design())
                self.assert_named(golangci.differences(doc), expected)

    def test_a_type_change_is_a_difference(self):
        cases = [
            (
                "arguments=[5.0]",
                ("linters", "settings", "revive", "rules", 1, "arguments", 0),
                5.0,
                "linters.settings.revive.rules[1].arguments[0]: 5.0 ≠ pinned 5",
            ),
            (
                "max=500.0",
                ("linters", "settings", "revive", "rules", 0, "arguments", 0, "max"),
                500.0,
                "linters.settings.revive.rules[0].arguments[0].max: 500.0 ≠ pinned 500",
            ),
            ("run.tests=1", ("run", "tests"), 1, "run.tests: 1 ≠ pinned True"),
            (
                "funlen.lines=60.0",
                ("linters", "settings", "funlen", "lines"),
                60.0,
                "linters.settings.funlen.lines: 60.0 ≠ pinned 60",
            ),
        ]
        for name, path, value, expected in cases:
            with self.subTest(name):
                doc = copy.deepcopy(design())
                at(doc, *path[:-1])[path[-1]] = value
                self.assertEqual(doc, design())  # Python's == calls the two equal
                self.assertIn(f"{NAME}: {expected}", golangci.differences(doc))

    def test_a_duplicate_key_is_a_config_error(self):
        with self.assertRaises(golangci.ConfigError) as caught:
            golangci.load(DESIGN_TOML + '\n[severity]\ndefault = "warning"\n')
        self.assertTrue(str(caught.exception).startswith(f"{NAME}: "), str(caught.exception))
        with self.assertRaises(golangci.ConfigError):
            golangci.load("[run]\ntests = true\ntests = false\n")

    def test_an_upper_case_twin_key_is_not_pinned(self):
        doc = golangci.load(DESIGN_TOML + '\n[LINTERS]\ndefault = "all"\n')
        self.assertIn(f"{NAME}: LINTERS: not pinned (remove it)", golangci.differences(doc))


class ReadReport(unittest.TestCase):
    def write(self, text: str) -> str:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        path = os.path.join(tmp.name, "smells-linux.json")
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)
        return path

    def test_issues_error_and_warnings_are_read(self):
        path = os.path.join(TESTDATA, "report-error-warning.json")  # a recorded report
        report = golangci.read_report(path)
        self.assertEqual(
            report.issues,
            (
                golangci.Issue(
                    linter="forbidigo",
                    rule="forbidigo",
                    text='use of `fmt.Println` forbidden because "[fmtprint]"',
                    file="gen/tools/t/main.go",
                    line=3,
                    column=0,
                ),
            ),
        )
        self.assertEqual(
            report.error,
            'setup revive: cannot configure rule: "argument-limit": invalid value passed as argument number to the'
            ' "argument-limit" rule',
        )
        self.assertEqual(len(report.warnings), 1)
        self.assertTrue(report.warnings[0].startswith("Failed to get line 3 for file /work/m1/gen/tools/t/main.go"))
        self.assertEqual(report.enabled, frozenset(golangci.LINTERS) | {"typecheck"})

    def test_null_issues_is_empty(self):
        for doc in ({"Issues": None, "Report": {"Linters": []}}, {"Report": {"Linters": []}}):
            with self.subTest(doc=doc):
                report = golangci.read_report(self.write(json.dumps(doc)))
                self.assertEqual(report.issues, ())
                self.assertEqual(report.error, "")
                self.assertEqual(report.warnings, ())

    def test_a_truncated_document_is_a_report_error(self):
        with open(os.path.join(TESTDATA, "report-error-warning.json"), encoding="utf-8") as f:
            whole = f.read()
        path = self.write(whole[: len(whole) // 2])
        with self.assertRaises(golangci.ReportError) as caught:
            golangci.read_report(path)
        self.assertIn(path, str(caught.exception))


class RuleOf(unittest.TestCase):
    def test_revives_two_size_rules_are_read_by_prefix(self):
        texts = {
            "argument-limit": "argument-limit: maximum number of arguments per function exceeded; max 5 but got 6",
            "file-length-limit": "file-length-limit: file length is 501 lines, which exceeds the limit of 500",
        }
        for rule, text in texts.items():
            with self.subTest(rule):
                self.assertEqual(golangci.rule_of({"FromLinter": "revive", "Text": text}), rule)
        for linter in ("funlen", "gocyclo", "errcheck", "forbidigo", "gocritic", "lll", "nolintlint", "typecheck"):
            with self.subTest(linter):
                self.assertEqual(golangci.rule_of({"FromLinter": linter, "Text": "argument-limit: x"}), linter)

    def test_another_revive_prefix_is_revive(self):
        for text in ("unused-parameter: parameter 'x' seems to be unused", "no prefix at all", ""):
            with self.subTest(text):
                self.assertEqual(golangci.rule_of({"FromLinter": "revive", "Text": text}), "revive")


class GoFilesCovered(unittest.TestCase):
    """golangci.go_files and golangci.covered, pure."""

    ROOT = "/w/repo"

    def files(self, *pkgs: dict) -> tuple[dict, list[str]]:
        listing = [p | {"Dir": os.path.join(self.ROOT, p["Dir"])} for p in pkgs]
        return golangci.go_files(listing, self.ROOT)

    def test_an_unclaimed_file_is_red(self):
        linux, _ = self.files(package("a", "a.go"))
        got = golangci.covered(["a/a.go", "_x/x.go"], linux, linux, frozenset(), ["go.mod"])
        self.assertEqual(
            got[2],
            [f"_x/x.go: {UNCLAIMED}"],
        )

    def test_ignored_under_both_goos_is_red(self):
        linux, _ = self.files(package("a", "a.go"))
        got = golangci.covered(["a/a.go", "a/i.go"], linux, linux, frozenset({"a/i.go"}), ["go.mod"])
        self.assertIn("a/i.go: excluded by build constraints under linux and darwin", got[2])

    def test_a_nested_go_mod_is_red(self):
        linux, _ = self.files(package("a", "a.go"))
        mods = ["gate/proofs/go.mod", "go.mod", "x/go.mod"]
        self.assertEqual(
            golangci.covered(["a/a.go"], linux, linux, frozenset(), mods)[2],
            ["x/go.mod: a nested module is never linted"],
        )

    def test_a_linux_only_file_counts_once(self):
        linux, _ = self.files(package("a", "a.go", "a_linux.go"))
        darwin, _ = self.files(package("a", "a.go", "a_darwin.go"))
        got = golangci.covered(["a/a.go", "a/a_darwin.go", "a/a_linux.go"], linux, darwin, frozenset(), ["go.mod"])
        self.assertEqual(got, (3, 0, []))

    def test_a_testdata_file_is_counted_as_data(self):
        linux, _ = self.files(package("a", "a.go"))
        got = golangci.covered(["a/a.go", "a/testdata/x/x.go"], linux, linux, frozenset(), ["go.mod"])
        self.assertEqual(got, (2, 1, []))

    def test_a_testdata_segment_must_be_whole(self):
        linux, _ = self.files(package("a", "a.go"))
        got = golangci.covered(["a/a.go", "mytestdata/x.go", "a/testdata.go"], linux, linux, frozenset(), ["go.mod"])
        self.assertEqual(got[1], 0)
        self.assertEqual(len(got[2]), 2, got)

    def test_a_file_claimed_twice_is_red(self):
        _, faults = self.files(package("a", "a.go"), package("a", "a.go", name="b"))
        self.assertTrue([f for f in faults if "a/a.go" in f], faults)

    def test_a_package_error_is_red(self):
        broken = package("a", "a.go", Error={"Err": "a.go:1:1: expected 'package', found x\nmore"})
        _, faults = self.files(broken)
        self.assertIn(f"{MODULE}/a: a.go:1:1: expected 'package', found x", faults)

    def test_covered_equals_tracked_when_all_accounted(self):
        linux, faults = self.files(
            package(".", "main.go"), package("a", "a.go", "a_test.go", XTestGoFiles=["x_test.go"])
        )
        self.assertEqual(faults, [])
        self.assertEqual(linux["a/x_test.go"], golangci.GoFile(f"{MODULE}/a", "a_test"))
        self.assertEqual(linux["main.go"], golangci.GoFile(MODULE, "cep"))
        tracked = ["a/a.go", "a/a_test.go", "a/testdata/t.go", "a/x_test.go", "main.go"]
        self.assertEqual(
            golangci.covered(tracked, linux, linux, frozenset(), ["gate/proofs/go.mod", "go.mod"]), (5, 1, [])
        )


if __name__ == "__main__":
    unittest.main()
