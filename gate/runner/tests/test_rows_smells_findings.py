"""The smells row, which findings it keeps: one finding per platform pair, the fmtprint and generated-target drops,
an unsafe import, the files no package claims, and a finding a directive silenced from the wrong line.

The row's world, its fake tools and the report builders are test_rows_smells.py's.
"""

import os
import unittest

from gate.runner import golangci
from gate.runner.tests.test_rows_smells import FMTPRINT, MODULE, PANIC, UNCLAIMED, World, clean, issue, package


class Merge(World):
    def test_a_finding_on_both_goos_counts_once(self):
        found = issue("internal/p/p.go", 3, "forbidigo", PANIC)
        self.lint = {"linux": clean(found), "darwin": clean(found)}
        _, lines, _ = self.run_row()
        self.assertEqual(self.faults(lines).count(f"internal/p/p.go:3:2: forbidigo: {PANIC}"), 1, lines)

    def test_a_linux_only_finding_is_kept(self):
        self.lint["linux"] = clean(issue("internal/p/p.go", 3, "forbidigo", PANIC))
        self.assert_fault(f"internal/p/p.go:3:2: forbidigo: {PANIC}")


class Drops(World):
    def with_package(self, pkg: dict, file: str) -> None:
        self.packages = {goos: [*pkgs, pkg] for goos, pkgs in self.packages.items()}
        self.tracked = sorted([*self.tracked, file])
        found = issue(file, 3, "forbidigo", FMTPRINT)
        self.lint = {"linux": clean(found), "darwin": clean(found)}

    def test_fmtprint_in_a_main_tool_is_dropped(self):
        self.with_package(package("tools/t", "main.go", name="main"), "tools/t/main.go")
        self.assert_green()

    def test_fmtprint_in_a_non_main_tools_package_is_red(self):
        self.with_package(package("tools/t", "t.go", name="t"), "tools/t/t.go")
        self.assert_fault(f"tools/t/t.go:3:2: forbidigo: {FMTPRINT}")

    def test_fmtprint_outside_tools_in_package_main_is_red(self):
        self.with_package(package("cmd/c", "main.go", name="main"), "cmd/c/main.go")
        self.assert_fault(f"cmd/c/main.go:3:2: forbidigo: {FMTPRINT}")

    def test_fmtprint_in_a_main_tools_xtest_is_red(self):
        pkg = package("tools/t", "main.go", name="main", XTestGoFiles=["x_test.go"])
        self.with_package(pkg, "tools/t/x_test.go")
        self.tracked = sorted([*self.tracked, "tools/t/main.go"])
        self.assert_fault(f"tools/t/x_test.go:3:2: forbidigo: {FMTPRINT}")

    def test_a_generated_json_target_is_dropped(self):
        found = issue("internal/p/p.go", 3, "lll", "The line is 130 characters long, which exceeds the maximum")
        self.lint = {"linux": clean(found), "darwin": clean(found)}
        self.assert_fault("internal/p/p.go:3:2: lll: The line is 130 characters long, which exceeds the maximum")
        self.generated = [
            {
                "target": "internal/p/p.go",
                "kind": "PERMANENT",
                "reason": "a generated file, listed",
                "sprint": "S1.1c-2",
            }
            | {"ref": "docs/sprints/decisions.md"}
        ]
        self.assert_green()

    def test_an_issue_at_a_file_no_package_claims_is_red(self):
        found = issue("tools/t/main.go", 3, "forbidigo", FMTPRINT)
        self.lint = {"linux": clean(found), "darwin": clean()}
        self.assert_fault(
            "tools/t/main.go:3: forbidigo: reported at a file no package claims under linux (a //line directive?): "
            + FMTPRINT
        )


class Unsafe(World):
    def test_imports_test_imports_and_xtest_imports_are_each_red(self):
        pkgs = [
            package("internal/a", "a.go", Imports=["unsafe"]),
            package("internal/b", "b.go", TestImports=["unsafe"]),
            package("internal/c", "c.go", XTestImports=["unsafe"]),
            package("internal/d", "d.go", Imports=["unsafe/x", "os"]),
        ]
        self.packages = {"linux": pkgs, "darwin": pkgs}
        self.tracked = ["internal/a/a.go", "internal/b/b.go", "internal/c/c.go", "internal/d/d.go"]
        _, lines, _ = self.run_row()
        want = [
            f"{MODULE}/internal/{x}: imports unsafe (banned everywhere, ADR-0015 §2 smells; //go:linkname needs it)"
            for x in "abc"
        ]
        self.assertEqual([f for f in self.faults(lines) if "imports unsafe" in f], want, lines)


class Covered(unittest.TestCase):
    """§2.4: golangci.go_files and golangci.covered, pure."""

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


def ignored(
    path: str, line: int, col: int, linter: str, first: int, last: int, expanded: bool, line_range: str = "<nil>"
) -> str:
    """One `GL_DEBUG=nolint_filter` line for an issue a //nolint silenced, as golangci-lint v2.15.0 writes it
    (recorded by hand from the pinned binary, pkg/result/processors/nolint_filter.go:128). `line_range` is the
    issue's LineRange pointer: <nil>, or 0x… for an issue that sets one (revive's, QA break-it BK-S1 plant (b))."""
    ptr = "0x6e04262e0b40" if expanded else "<nil>"
    return (
        f'level=debug msg="[nolint_filter] found ignored range for issue &{{{linter} use of `panic` forbidden because'
        f' \\"[panic]\\"  [] planted.example/internal/p {path}:{line}:{col} {line_range} 0 [] false  internal/p/p.go'
        f' internal/p/p.go}}: {{[{linter}] map[] {{{first} {last}}} 8 {ptr}}}"\n'
    )


class Silenced(World):
    """Coordinator, during S1.1c-5's W1 (acceptance line 2): a waiver on the wrong line is red. golangci-lint widens a
    trailing //nolint to the next line's node when that node starts at the comment's column; the row reads the
    nolint filter's own record of each silenced issue and requires the issue's line to be the directive's line."""

    def test_an_issue_silenced_from_the_line_above_is_red(self):
        path = os.path.join(self.repo, "internal", "p", "p.go")
        self.lint["linux"] = clean() | {"stderr": ignored(path, 9, 2, "forbidigo", 9, 9, False)}
        self.assert_green()  # witness: an issue silenced by the //nolint on its own line is green
        self.lint["linux"] = clean() | {"stderr": ignored(path, 5, 2, "forbidigo", 4, 5, True)}
        self.assert_fault(
            "internal/p/p.go:5:2: forbidigo: silenced by the //nolint on line 4; a //nolint waives only its own line"
        )

    def test_a_silenced_nolintlint_report_is_not_judged(self):
        path = os.path.join(self.repo, "internal", "p", "p.go")
        self.lint["linux"] = clean() | {"stderr": ignored(path, 4, 8, "nolintlint", 3, 3, False)}
        self.assert_green()

    # CA-S2 / BK-S1 / BK-L1: the check fails closed.

    def test_a_wrong_line_revive_waiver_is_red(self):
        path = os.path.join(self.repo, "internal", "p", "p.go")
        rng = "0x53efba923460"
        self.lint["linux"] = clean() | {"stderr": ignored(path, 6, 1, "revive", 6, 6, False, rng)}
        self.assert_green()  # witness: the revive form read, on its own line
        self.lint["linux"] = clean() | {"stderr": ignored(path, 6, 1, "revive", 5, 6, True, rng)}
        self.assert_fault(
            "internal/p/p.go:6:1: revive: silenced by the //nolint on line 5; a //nolint waives only its own line"
        )

    def test_an_unparseable_silenced_line_is_a_fault(self):
        path = os.path.join(self.repo, "internal", "p", "p.go")
        good = ignored(path, 9, 2, "forbidigo", 9, 9, False)
        self.lint["linux"] = clean() | {"stderr": "level=info msg=start\n" + good}
        self.assert_green()  # witness: a readable marker line among others
        bad = good.replace(f"{path}:9:2 <nil> 0 ", f"{path}:9:2 [0 0] 0 ")
        self.lint["linux"] = clean() | {"stderr": "level=info msg=start\n" + bad}
        self.assert_fault(
            "unreadable nolint_filter line 2 of smells-linux.stderr: the pinned golangci-lint's debug format changed?"
        )

    def write_go(self, rel: str, text: str) -> str:
        path = os.path.join(self.repo, rel)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)
        return path

    def test_the_message_names_the_directives_own_line(self):
        # BK-L1: the range starts at the comment group's first line (8, a doc comment); the directive is line 9.
        source = (
            "package p\n" + "\n" * 6 + "// F is planted.\n//nolint:revive // planted\nfunc F(a, b, c, d, e, f int) {}\n"
        )
        path = self.write_go("internal/p/p.go", source)
        self.lint["linux"] = clean() | {"stderr": ignored(path, 10, 1, "revive", 8, 10, True, "0x53efba923460")}
        self.assert_fault(
            "internal/p/p.go:10:1: revive: silenced by the //nolint on line 9; a //nolint waives only its own line"
        )

    def test_a_tree_with_a_nolint_and_no_marker_line_is_red(self):
        path = self.write_go("internal/p/p.go", 'package p\n\nfunc F() { panic("x") } //nolint:forbidigo // planted\n')
        self.lint["linux"] = clean() | {"stderr": ignored(path, 3, 12, "forbidigo", 3, 3, False)}
        self.assert_green()  # witness: the directive's marker line is there
        self.lint["linux"] = clean()
        self.assert_fault(
            "1 in-code //nolint directives and no nolint_filter line from golangci-lint under linux or darwin:"
            " the pinned golangci-lint's debug key changed?"
        )
        code, lines, _ = self.run_row(tier="T0", files=["internal/p/p.go"])
        self.assertEqual((code, self.faults(lines)), (0, []), lines)  # a staged run lints part of the tree


class SilencedUnderASpace(World):
    """BK-S1 plant (a): the same check with the repository under a path that holds a space."""

    REPO_DIR = "sp ace/repo"

    def test_a_wrong_line_waiver_under_a_root_with_a_space_is_red(self):
        self.assertIn(" ", self.repo)
        path = os.path.join(self.repo, "internal", "p", "p.go")
        self.lint["linux"] = clean() | {"stderr": ignored(path, 5, 2, "forbidigo", 4, 5, True)}
        self.assert_fault(
            "internal/p/p.go:5:2: forbidigo: silenced by the //nolint on line 4; a //nolint waives only its own line"
        )


if __name__ == "__main__":
    unittest.main()
