"""The move proofs' proof: the Python rename proof, the test-list proof and the Go rename proof each pass a true commit
and refuse the same commit with one planted change more.

No row runs these three tools: a commit that renames or moves code runs them by hand, so a tool that stopped seeing a
change would pass every such commit unseen. Each case here builds a small git repository of its own, commits a before
side and an after side, and runs the tool from this repository's tree, as a rename commit runs it, under the pinned
python or as a binary built by the pinned go, with the small repository as its working directory:

- gate/bench/renamecheck.py: a function renamed with its map is equal (exit 0); the same rename with a test's
  expected value changed, which the map does not list, names that test's class (exit 1);
- gate/bench/testlist.py: a commit that changes product code only keeps every Go and Python test (exit 0); a commit
  that drops one Go test and one Python test names each (exit 1);
- tools/astequal -renames: a function renamed with its map is equal (exit 0); the same rename with its comparison
  changed names the function (exit 1).

Every expected line is the tool's documented text, counted by hand for these files.
"""

import json
import os

from gate.proofs.drivers import support

GO_ENV = {"GOTOOLCHAIN": "local", "GOENV": "off", "GOFLAGS": "", "GOWORK": "off", "CGO_ENABLED": "0"}
RENAMECHECK = os.path.join(support.REPO, "gate", "bench", "renamecheck.py")
TESTLIST = os.path.join(support.REPO, "gate", "bench", "testlist.py")
ASTEQUAL = "./tools/astequal"

# The Python rename: gate.x.work's first becomes third, and the test that calls it follows.
PY_MAP_PATH = "docs/sprints/s1-1c-12-renames/TP-1.json"
PY_MAP = {"schema": 1, "commit": "refactor: names", "py": [{"module": "gate.x.work", "object": "first", "to": "third"}]}
WORK = "gate/x/work.py"
WORK_TEST = "gate/x/tests/test_work.py"
WORK_TEXT = "def first():\n    return 1\n"
WORK_TEST_TEXT = (
    "import unittest\n\nfrom gate.x import work\n\n\nclass WorkTest(unittest.TestCase):\n"
    "    def test_value(self):\n        self.assertEqual(work.first(), 1)\n"
)
PY_PACKAGES = {"gate/__init__.py": "", "gate/x/__init__.py": "", "gate/x/tests/__init__.py": ""}

# The test lists: two Go tests in the root module, one in gate/proofs, two Python tests.
TL_MODULE = "module example.com/t\n\ngo 1.22\n"
TL_PROOFS = "module example.com/t/gate/proofs\n\ngo 1.22\n"
TL_A_TEST = 'package a\n\nimport "testing"\n\nfunc TestA(t *testing.T) {}\n\nfunc TestB(t *testing.T) {}\n'
TL_P_TEST = 'package p\n\nimport "testing"\n\nfunc TestP(t *testing.T) {}\n'
TL_PY_TEST = (
    "import unittest\n\n\nclass X(unittest.TestCase):\n    def test_one(self):\n        pass\n\n"
    "    def test_two(self):\n        pass\n"
)

# The Go rename: example.com/m/p's Old becomes New, and q's call follows.
GO_MAP_PATH = "docs/sprints/s1-1c-12-renames/TG-1.json"
GO_MAP = {
    "schema": 1,
    "commit": "refactor(p): Old -> New",
    "go": [{"pkg": "example.com/m/p", "object": "Old", "to": "New"}],
}
GO_MODULE = "module example.com/m\n\ngo 1.27\n"
GO_Q = 'package q\n\nimport "example.com/m/p"\n\nfunc Q() bool {{ return p.{name}(1, 2) }}\n'
GO_P = "package p\n\nfunc {name}(a, b int) bool {{ return a {op} b }}\n"


class MoveProofsPlanted(support.DriverTest):
    def head(self) -> str:
        """Everything so far committed, and the commit's hash."""
        self.world.commit()
        return self.world.git("rev-parse", "HEAD").strip()

    def side(self, files: dict[str, str]) -> str:
        for rel, text in files.items():
            self.world.track(rel, text)
        return self.head()

    def tool(self, name: str, argv: list[str]) -> tuple[int, str, str]:
        """A tool run in the world's repository, the pinned go first on PATH: its exit code, stdout and stderr."""
        env = {**self.world.env, **GO_ENV}
        env["PATH"] = os.pathsep.join([support.pinned_go_bin_dir(), env.get("PATH", "")])
        out, err = (os.path.join(self.world.root, f"{name}.{stream}") for stream in ("stdout", "stderr"))
        code = support.run_process(argv, cwd=self.world.repo, env=env, out=out, err=err, cap_s=support.RUN_CAP_S)
        return code, support.read_text(out), support.read_text(err)

    def python_tool(self, script: str, *args: str) -> tuple[int, str, str]:
        return self.tool(os.path.basename(script), [support.pinned_python(), "-I", "-B", "-X", "utf8", script, *args])

    def astequal(self, *args: str) -> tuple[int, str, str]:
        """tools/astequal built from this repository's tree by the pinned go, then run with args."""
        binary = os.path.join(self.world.root, "astequal")
        env = {**self.world.env, **GO_ENV}
        out, err = (os.path.join(self.world.root, f"build.{stream}") for stream in ("stdout", "stderr"))
        go = os.path.join(support.pinned_go_bin_dir(), "go")
        code = support.run_process(
            [go, "build", "-o", binary, ASTEQUAL], cwd=support.REPO, env=env, out=out, err=err, cap_s=support.RUN_CAP_S
        )
        self.assertEqual(code, 0, support.read_text(err))
        return self.tool("astequal", [binary, *args])

    # ------------------------------------------------------------------------------------------------ renamecheck

    def py_rename(self, test_text: str) -> tuple[int, str, str]:
        before = self.side({**PY_PACKAGES, WORK: WORK_TEXT, WORK_TEST: WORK_TEST_TEXT})
        after = self.side(
            {
                WORK: WORK_TEXT.replace("first", "third"),
                WORK_TEST: test_text.replace("work.first", "work.third"),
                PY_MAP_PATH: json.dumps(PY_MAP) + "\n",
            }
        )
        return self.python_tool(RENAMECHECK, PY_MAP_PATH, before, after)

    def test_renamecheck_passes_a_true_rename(self):
        # two modules compared, the work module's one statement and the test module's three, one object renamed
        want = (
            "renamecheck: distinctive: first\n"
            "renamecheck: 2 modules, 4 statements equal; 1 objects renamed (0 linked)\n"
        )
        self.assertEqual(self.py_rename(WORK_TEST_TEXT), (0, want, ""))

    def test_renamecheck_names_a_test_changed_beside_the_rename(self):
        changed = WORK_TEST_TEXT.replace("work.first(), 1)", "work.first(), 2)")
        self.assertEqual(self.py_rename(changed), (1, "renamecheck: gate.x.tests.test_work: WorkTest differs\n", ""))

    # ------------------------------------------------------------------------------------------------ testlist

    def listed_sides(self, a_test: str, py_test: str) -> tuple[int, str, str]:
        files = {"go.mod": TL_MODULE, "a/a.go": "package a\n", "a/a_test.go": TL_A_TEST}
        files |= {"gate/proofs/go.mod": TL_PROOFS, "gate/proofs/p/p_test.go": TL_P_TEST}
        files |= {**PY_PACKAGES, "gate/x/tests/test_x.py": TL_PY_TEST}
        before = self.side(files)
        after = self.side(
            {
                "a/a.go": "package a\n\nfunc A() int { return 1 }\n",
                "a/a_test.go": a_test,
                "gate/x/tests/test_x.py": py_test,
            }
        )
        return self.python_tool(TESTLIST, before, after)

    def test_testlist_passes_a_commit_that_keeps_every_test(self):
        self.assertEqual(self.listed_sides(TL_A_TEST, TL_PY_TEST), (0, "testlist: 3 Go and 2 Python tests equal\n", ""))

    def test_testlist_names_each_test_a_commit_drops(self):
        a_test = TL_A_TEST.replace("\n\nfunc TestB(t *testing.T) {}\n", "\n")
        py_test = TL_PY_TEST.replace("\n\n    def test_two(self):\n        pass\n", "\n")
        want = "testlist: - go:example.com/t/a.TestB\ntestlist: - py:gate.x.tests.test_x.X.test_two\n"
        self.assertEqual(self.listed_sides(a_test, py_test), (1, want, ""))

    # ------------------------------------------------------------------------------------------------ astequal

    def go_rename(self, op: str) -> tuple[int, str, str]:
        before = self.side(
            {"go.mod": GO_MODULE, "p/a.go": GO_P.format(name="Old", op="<"), "q/q.go": GO_Q.format(name="Old")}
        )
        after = self.side(
            {
                "p/a.go": GO_P.format(name="New", op=op),
                "q/q.go": GO_Q.format(name="New"),
                GO_MAP_PATH: json.dumps(GO_MAP) + "\n",
            }
        )
        return self.astequal("-renames", GO_MAP_PATH, before, after)

    def test_astequal_passes_a_true_rename(self):
        # the compared files p/a.go and q/q.go; the declarations func New, q's import of p and func Q; the after side's
        # identifiers with an object, New a b int bool a b in p/a.go and Q bool p New in q/q.go; one object renamed
        want = (
            "astequal: distinctive: Old\n"
            "astequal: 2 files, 3 declarations, 11 identifiers equal; 1 objects renamed (0 linked)\n"
        )
        self.assertEqual(self.go_rename("<"), (0, want, ""))

    def test_astequal_names_a_statement_changed_beside_the_rename(self):
        self.assertEqual(self.go_rename("<="), (1, "astequal: p: func example.com/m/p.New differs\n", ""))
