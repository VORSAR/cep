"""The apidiff row over fixture modules: the verdict is read from the tool's report text, never its exit code; no
merge base is a stated pass, not a skip; an incompatible change is red only while api/exports.golden is unchanged
against the merge base; a compatible change passes with its report printed.

Each test owns a repository: one commit, `main` at it, then one change committed on another branch. The module is a
throwaway (`ex.com/m`) carrying the real go.mod's require and tool lines and the real go.sum, so the module's own
`go tool apidiff` builds from the module cache; its one package is `p`.
"""

import os
import sys

from gate.runner.tests import support

ROWS = os.path.join(support.GATE, "runner", "rows")
BASE = "package p\n\n// F is the base's one function.\nfunc F() {}\n"
INCOMPATIBLE = "package p\n\n// F gained a parameter.\nfunc F(extra int) {}\n"
COMPATIBLE = BASE + "\n// G is new.\nfunc G() {}\n"
GOLDEN = "api/exports.golden"
NO_MERGE_BASE = "apidiff: no merge base with main: nothing compared"
IDENTITY = ("-c", "user.name=t", "-c", "user.email=t@t.invalid", "-c", "commit.gpgsign=false")


def wrapper(*args):
    return (sys.executable, "-I", "-B", "-X", "utf8", os.path.join(ROWS, "apidiff.py"), *args)


def real(rel: str) -> str:
    with open(os.path.join(support.REPO, rel), encoding="utf-8") as f:
        return f.read()


def throwaway_module() -> str:
    text = real("go.mod")
    assert text.startswith("module github.com/vorsar/cep\n"), text
    return text.replace("module github.com/vorsar/cep\n", "module ex.com/m\n", 1)


class Apidiff(support.GateTest):
    def setUp(self):
        super().setUp()
        self.toolchain.dirs = [support.tool_bin("go")]

    def commit(self, message: str) -> None:
        self.git("add", "-A")
        self.git(*IDENTITY, "commit", "-q", "-m", message)

    def base(self) -> None:
        self.track("go.mod", throwaway_module())
        self.track("go.sum", real("go.sum"))
        # the apidiff tool lives in gate/proofs/go.mod: the row resolves it there
        self.track("gate/proofs/go.mod", real("gate/proofs/go.mod"))
        self.track("gate/proofs/go.sum", real("gate/proofs/go.sum"))
        self.track("p/p.go", BASE)
        self.track(GOLDEN, "p F func func F()\n")
        self.commit("base")

    def change(self, source: str, golden: str | None = None) -> None:
        self.git("checkout", "-q", "-b", "change")
        self.git("branch", "-f", "main", "HEAD")
        self.write("p/p.go", source)
        if golden is not None:
            self.write(GOLDEN, golden)
        self.commit("change")

    def apidiff(self) -> str:
        row = self.row(
            "apidiff",
            command=wrapper("./p"),
            expected_scope=("go", "./p"),
            scope=("prod",),
            timeout_s=300,
            exclusive=True,
        )
        self.run_rows([row])
        return self.reason("apidiff")

    def stdout(self) -> str:
        return self.row_file("lint", "apidiff", "stdout").decode("utf-8", errors="replace")

    def test_no_merge_base(self):
        # One commit, the branch named neither main nor tracking an origin: nothing to compare, and a stated pass.
        self.base()
        self.git("branch", "-M", "work")
        self.write("p/p.go", INCOMPATIBLE)
        self.commit("a change nothing is compared against")
        self.assertEqual(self.apidiff(), "covered 1")
        self.assertIn(NO_MERGE_BASE, self.stdout())
        self.assertNotIn("Incompatible", self.stdout())

    def test_incompatible_without_golden_is_red(self):
        self.base()
        self.change(INCOMPATIBLE)
        reason = self.apidiff()
        self.assertTrue(reason.startswith("exit 1: incompatible API change"), reason)
        self.assertIn(f"without {GOLDEN} changing", reason)
        self.assertIn("Incompatible changes:", reason)
        self.assertIn("F: changed from func() to func(int)", self.stdout())

    def test_incompatible_with_golden_passes(self):
        self.base()
        self.change(INCOMPATIBLE, golden="p F func func F(extra int)\n")
        self.assertEqual(self.apidiff(), "covered 1")
        self.assertIn("Incompatible changes:", self.stdout())
        self.assertIn("F: changed from func() to func(int)", self.stdout())

    def test_compatible_passes(self):
        self.base()
        self.change(COMPATIBLE)
        self.assertEqual(self.apidiff(), "covered 1")
        self.assertIn("Compatible changes:", self.stdout())
        self.assertIn("G: added", self.stdout())
        self.assertNotIn("Incompatible", self.stdout())

    def test_head_that_does_not_build_is_red(self):
        # A package that does not type-check at HEAD gives apidiff an empty report; the row reads the tool's exit code
        # there too, so it is red, never "(no change)".
        self.base()
        self.change("package p\n\nfunc F() { undefinedName() }\n")
        reason = self.apidiff()
        self.assertTrue(reason.startswith("exit 1:"), reason)
        self.assertIn("apidiff at HEAD failed", reason)

    def test_red_reason_names_the_changed_symbol(self):
        # The runner keeps a reason's first line only, so the report goes on it.
        self.base()
        self.change(INCOMPATIBLE)
        self.assertIn("F: changed from func() to func(int)", self.apidiff())


class ApidiffPackageRemovalAndModuleRename(support.GateTest):
    def setUp(self):
        super().setUp()
        self.toolchain.dirs = [support.tool_bin("go")]

    def commit(self, message: str) -> None:
        self.git("add", "-A")
        self.git(*IDENTITY, "commit", "-q", "-m", message)

    def base(self, *, with_q: bool = False) -> None:
        self.track("go.mod", throwaway_module())
        self.track("go.sum", real("go.sum"))
        # the apidiff tool lives in gate/proofs/go.mod: the row resolves it there
        self.track("gate/proofs/go.mod", real("gate/proofs/go.mod"))
        self.track("gate/proofs/go.sum", real("gate/proofs/go.sum"))
        self.track("p/p.go", BASE)
        golden = "p F func func F()\n"
        if with_q:
            self.track("q/q.go", "package q\n\n// H is q's one function.\nfunc H() {}\n")
            golden += "q H func func H()\n"
        self.track(GOLDEN, golden)
        self.commit("base")
        self.git("checkout", "-q", "-b", "change")
        self.git("branch", "-f", "main", "HEAD")

    def apidiff_of(self, *pkgs: str) -> str:
        row = self.row(
            "apidiff",
            command=wrapper(*pkgs),
            expected_scope=("go", *pkgs),
            scope=("prod",),
            timeout_s=300,
            exclusive=True,
        )
        self.run_rows([row])
        return self.reason("apidiff")

    def stdout(self) -> str:
        return self.row_file("lint", "apidiff", "stdout").decode("utf-8", errors="replace")

    def test_removed_package_with_golden_changed_passes(self):
        # A removed package with its golden file changed is compared and passes: the removal is incompatible, and the
        # law (api/exports.golden) changed with it, as for an incompatible signature change with the golden changed.
        # It is never "apidiff at HEAD failed" because the HEAD side cannot load the package.
        self.base(with_q=True)
        self.git("rm", "-q", "q/q.go")
        self.write(GOLDEN, "p F func func F()\n")
        self.commit("remove q")
        reason = self.apidiff_of("./p", "./q")
        # the runner requires covered to equal the row's live scope, which counts the packages present at HEAD — one,
        # the removed package being gone
        self.assertEqual(reason, "covered 1", f"{reason}\n--- stdout:\n{self.stdout()}")

    def test_removed_package_without_golden_names_the_removal(self):
        # The same removal with the golden unchanged is red, and its reason says the package was removed, not that a
        # tool failed.
        self.base(with_q=True)
        self.git("rm", "-q", "q/q.go")
        self.commit("remove q")
        reason = self.apidiff_of("./p", "./q")
        self.assertTrue(reason.startswith("exit 1:"), reason)
        self.assertNotIn("failed with exit", reason)
        self.assertIn("removed", reason)

    def test_renamed_module_is_compared_not_a_tool_failure(self):
        # The module line renamed (every import path changes; the golden, which names packages, does not): the row
        # states a verdict on the rename (each import path removed and added: incompatible), never a tool failure
        # such as "apidiff -w at the merge base failed" from comparing HEAD's import path against the base module.
        self.base()
        self.write("go.mod", throwaway_module().replace("module ex.com/m\n", "module ex.com/n\n", 1))
        self.commit("rename the module")
        reason = self.apidiff_of("./p")
        self.assertEqual(
            reason,
            "exit 1: module renamed from ex.com/m to ex.com/n: every public import path changed (incompatible)",
            f"{reason}\n--- stdout:\n{self.stdout()}",
        )
