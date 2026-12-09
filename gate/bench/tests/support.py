"""Fakes and helpers the gate/bench tools' tests share: scripted `go test -bench` binaries for compare.py, every
invocation's argv logged; the git, fake go and tool runners; and the fixture of mutate.py's tests (test_mutate_*.py):
a Go module and Base, the committed repository of it each test owns."""

import contextlib
import faulthandler
import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest

from gate.bench import rename_lookups, rename_map, rename_scopes, renamecheck
from gate.bench.rename_map import RenameMap
from gate.bench.renamecheck import Verdict

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
PY = sys.executable

FAKE = """\
#!{python} -I
import json, sys
with open({conf!r}, encoding="utf-8") as f:
    conf = json.load(f)
argv = sys.argv[1:]
kind = "alloc" if "-test.benchmem" in argv else "time"
with open(conf["log"], "a", encoding="utf-8") as f:
    f.write(json.dumps([conf["side"], kind, argv]) + "\\n")
with open(conf["log"], encoding="utf-8") as f:
    k = sum(1 for line in f if json.loads(line)[:2] == [conf["side"], kind]) - 1
runs = conf[kind]
run = runs[k % len(runs)]
sys.stdout.write(run["out"])
sys.stderr.write(run.get("err", ""))
sys.exit(run.get("exit", 0))
"""

HEADER = "goos: darwin\ngoarch: arm64\npkg: example.com/b\n"


def output(benches: dict[str, tuple]) -> str:
    """go test -bench's text: name -> (ns,) or (ns, bytes, allocs); names never carry a suffix at cpu 1."""
    lines = [HEADER]
    for name, values in benches.items():
        line = f"{name}   \t    1000\t{values[0]:>10} ns/op"
        if len(values) == 3:
            line += f"\t{values[1]:>8} B/op\t{values[2]:>8} allocs/op"
        lines.append(line + "\n")
    lines.append("PASS\n")
    return "".join(lines)


def fake(directory: str, side: str, log: str, *, time: list[dict], alloc: list[dict]) -> str:
    """An executable fake binary; `time` and `alloc` are its runs ({"out", "err", "exit"}), taken in turn."""
    conf = os.path.join(directory, f"{side}.json")
    with open(conf, "w", encoding="utf-8") as f:
        json.dump({"side": side, "log": log, "time": time, "alloc": alloc}, f)
    path = os.path.join(directory, f"{side}.test")
    with open(path, "w", encoding="utf-8") as f:
        f.write(FAKE.format(python=PY, conf=conf))
    os.chmod(path, 0o755)
    return path


def read_log(log: str) -> list[list]:
    with open(log, encoding="utf-8") as f:
        return [json.loads(line) for line in f]


def compare(argv: list[str], cwd: str, env: dict[str, str] | None = None) -> tuple[int, str]:
    """Run compare.py as the coordinator does; its exit code and stdout."""
    script = os.path.join(REPO, "gate", "bench", "compare.py")
    with open(os.path.join(cwd, "compare.stdout"), "w+b") as out:
        code = subprocess.run(
            [PY, "-I", "-B", script, *argv], cwd=cwd, env=env, stdin=subprocess.DEVNULL, stdout=out, stderr=out
        ).returncode
        out.seek(0)
        return code, out.read().decode("utf-8", errors="replace")


GIT_ENV = {
    "GIT_CONFIG_GLOBAL": os.devnull,
    "GIT_CONFIG_NOSYSTEM": "1",
    "GIT_AUTHOR_NAME": "t",
    "GIT_AUTHOR_EMAIL": "t@example.com",
    "GIT_COMMITTER_NAME": "t",
    "GIT_COMMITTER_EMAIL": "t@example.com",
}


def git_env() -> dict[str, str]:
    """The environment a test's git commands run in: the inherited one without any GIT_ variable (GIT_DIR,
    GIT_INDEX_FILE or GIT_WORK_TREE from a hook, a rebase or a shell would point them at another repository), plus
    GIT_ENV's isolation and identity."""
    return {k: v for k, v in os.environ.items() if not k.startswith("GIT_")} | GIT_ENV


def git(repo: str, env: dict[str, str], *argv: str) -> str:
    done = subprocess.run(["git", *argv], cwd=repo, env=env, check=True, capture_output=True)
    return done.stdout.decode().strip()


def write(directory: str, files: dict[str, str]) -> None:
    for name, text in files.items():
        path = os.path.join(directory, name)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)


def fake_go(directory: str, body: str) -> str:
    """A directory holding an executable `go` (Python under this interpreter) running `body`; put it first on PATH."""
    bin_dir = os.path.join(directory, "fakebin")
    os.makedirs(bin_dir, exist_ok=True)
    path = os.path.join(bin_dir, "go")
    with open(path, "w", encoding="utf-8") as f:
        f.write(f"#!{PY} -I\n{body}")
    os.chmod(path, 0o755)
    return bin_dir


def logging_go(directory: str, env: dict[str, str]) -> tuple[str, dict[str, str]]:
    """A fake go that appends its argv to a log, and its subcommand with its CGO_ENABLED to `<log>.env`, and runs
    nothing, except `go list`, which it hands to the real go on `env`'s PATH (mutate.py lists the files a test build
    compiles): the log's path, and `env` with the fake first on PATH."""
    log = os.path.join(directory, "go.log")
    real = shutil.which("go", path=env["PATH"])
    body = (
        "import os, sys\n"
        f"with open({log!r}, 'a', encoding='utf-8') as f:\n    f.write(' '.join(sys.argv) + '\\n')\n"
        f"with open({log + '.env'!r}, 'a', encoding='utf-8') as f:\n"
        "    f.write(sys.argv[1] + ' CGO_ENABLED=' + os.environ.get('CGO_ENABLED', '') + '\\n')\n"
        f"if sys.argv[1:2] == ['list']:\n    os.execv({real!r}, [{real!r}, *sys.argv[1:]])\n"
    )
    return log, {**env, "PATH": fake_go(directory, body) + os.pathsep + env["PATH"]}


def stamp(path: str) -> tuple[bytes, int]:
    """A file's bytes and mtime: equal before and after means it was never written."""
    with open(path, "rb") as f:
        return f.read(), os.stat(path).st_mtime_ns


def tool(name: str, argv: list[str], cwd: str, env: dict[str, str], out_path: str) -> tuple[int, str]:
    """Run gate/bench/<name>.py in its own process with -I -B; its exit code and combined output."""
    script = os.path.join(REPO, "gate", "bench", f"{name}.py")
    with open(out_path, "w+b") as out:
        code = subprocess.run(
            [PY, "-I", "-B", script, *argv], cwd=cwd, env=env, stdin=subprocess.DEVNULL, stdout=out, stderr=out
        ).returncode
        out.seek(0)
        return code, out.read().decode("utf-8", errors="replace")


def pids_line(out: str, prefix: str) -> list[int]:
    """The pids a tool printed on its `<prefix> ... pids a b c` line."""
    for line in out.splitlines():
        if line.startswith(prefix) and "pids " in line:
            return [int(p) for p in line.split("pids ", 1)[1].split()]
    raise AssertionError(f"no {prefix!r} line with pids in:\n{out}")


def alive(pid: int) -> bool:
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return False
    return True


# mutate.py's fixture: a Go module with one package under test, and Base, the committed repository of it that each
# test owns. Base and its callers reach this module's helpers as `support.<name>`, the name the test modules import it
# under.
support = sys.modules[__name__]

MODULE = "module example.com/m\n\ngo 1.27\n"

SOURCE = """\
package m

func Add(a, b int) int {
\treturn a + b
}
"""

TESTS = """\
package m

import (
\t"context"
\t"fmt"
\t"os"
\t"syscall"
\t"testing"
\t"time"
)

func TestAdd(t *testing.T) {
\tif Add(2, 3) != 5 {
\t\tt.Fatal("Add(2, 3) != 5")
\t}
}

func TestWeak(t *testing.T) {
\tif Add(0, 0) != 0 {
\t\tt.Fatal("Add(0, 0) != 0")
\t}
}

func TestHang(t *testing.T) {
\tif Add(1, 1) != 2 {
\t\t<-make(chan struct{})
\t}
}

func TestDeadline(t *testing.T) {
\tctx, cancel := context.WithTimeout(context.Background(), time.Second)
\tdefer cancel()
\tdone := make(chan struct{})
\tgo func() {
\t\tif Add(2, 2) == 4 {
\t\t\tclose(done)
\t\t}
\t}()
\tselect {
\tcase <-done:
\tcase <-ctx.Done():
\t\tt.Fatal("no sum before the context deadline")
\t}
}

func TestHold(t *testing.T) {
\tfifo := os.Getenv("HOLD_FIFO")
\tif fifo == "" {
\t\tt.Skip("held only under the SIGTERM test")
\t}
\tif err := os.WriteFile(os.Getenv("HOLD_PGID"), []byte(fmt.Sprint(syscall.Getpgrp())), 0o644); err != nil {
\t\tt.Fatal(err)
\t}
\tf, err := os.OpenFile(fifo, os.O_WRONLY, 0)
\tif err != nil {
\t\tt.Fatal(err)
\t}
\tif _, err := f.Write([]byte("s")); err != nil {
\t\tt.Fatal(err)
\t}
\t<-make(chan struct{})
}

func TestTable(t *testing.T) {
\tcases := []struct {
\t\tname       string
\t\ta, b, want int
\t}{
\t\t{"F3", 2, 3, 5},
\t\t{"F30", 0, 0, 0},
\t\t{"E-SYN-001/not a participle error", 1, 2, 3},
\t\t{"x+y (meta)", 0, 0, 0},
\t\t{"dup", 0, 0, 0},
\t\t{"dup", 0, 0, 0},
\t\t{"case", 2, 3, 5},
\t\t{"case#1", 0, 0, 0},
\t}
\tfor _, c := range cases {
\t\tt.Run(c.name, func(t *testing.T) {
\t\t\tif Add(c.a, c.b) != c.want {
\t\t\t\tt.Fatalf("Add(%d, %d) != %d", c.a, c.b, c.want)
\t\t\t}
\t\t})
\t}
}

func TestSetup(t *testing.T) {
\tif Add(1, 1) != 2 {
\t\tt.Fatal("setup: Add(1, 1) != 2")
\t}
\tt.Run("after setup", func(t *testing.T) {})
}

func TestSkips(t *testing.T) {
\tt.Run("skipped", func(t *testing.T) {
\t\tif Add(2, 3) == 5 {
\t\t\tt.Skip("skipped while Add(2, 3) == 5")
\t\t}
\t})
}

func TestSpaces(t *testing.T) {
\tfor _, name := range []string{"nb\\u00a0sp", "em\\u2003sp"} {
\t\tt.Run(name, func(t *testing.T) {
\t\t\tif Add(2, 3) != 5 {
\t\t\t\tt.Fatal("Add(2, 3) != 5")
\t\t\t}
\t\t})
\t}
}

func TestData(t *testing.T) {
\tdata, err := os.ReadFile("testdata/want.txt")
\tif err != nil {
\t\tt.Fatal(err)
\t}
\tif got := fmt.Sprintln(Add(2, 3)); got != string(data) {
\t\tt.Fatalf("Add(2, 3) = %q, testdata/want.txt holds %q", got, data)
\t}
}

func TestGoData(t *testing.T) {
\tfor _, name := range []string{"testdata/want.go", "_data/want.go"} {
\t\tdata, err := os.ReadFile(name)
\t\tif err != nil {
\t\t\tt.Fatal(err)
\t\t}
\t\tif want := fmt.Sprintf("package want\\n\\nconst Sum = %d\\n", Add(2, 3)); string(data) != want {
\t\t\tt.Fatalf("%s holds %q, want %q", name, data, want)
\t\t}
\t}
}

func TestForge(t *testing.T) {
\tt.Run("sub", func(t *testing.T) {
\t\tt.Log("a note\\n--- FAIL: TestForge/sub (0.00s)")
\t\tif Add(0, 0) != 0 {
\t\t\tt.Fatal("forged: Add(0, 0) != 0")
\t\t}
\t})
}

func TestForgeTimeout(t *testing.T) {
\tt.Log("a note\\npanic: test timed out after 1s")
\tif Add(0, 0) != 0 {
\t\tt.Fatal("forged: Add(0, 0) != 0")
\t}
}

func TestForge2(t *testing.T) {
\tt.Run("outer", func(t *testing.T) {
\t\tt.Run("inner", func(t *testing.T) {
\t\t\tt.Log("a note\\n--- FAIL: TestForge2/outer/inner (0.00s)")
\t\t\tif Add(0, 0) != 0 {
\t\t\t\tt.Fatal("forged: Add(0, 0) != 0")
\t\t\t}
\t\t})
\t})
}

func TestForge3(t *testing.T) {
\tt.Run("outer", func(t *testing.T) {
\t\tt.Run("inner", func(t *testing.T) {
\t\t\tt.Log("a note\\n--- PASS: TestForge3/outer/inner (0.00s)")
\t\t\tif Add(2, 3) != 5 {
\t\t\t\tt.Fatal("forged: Add(2, 3) != 5")
\t\t\t}
\t\t})
\t})
}

func TestFakeTimeout(t *testing.T) {
\tfmt.Println("panic: test timed out after 1s")
\tif Add(0, 0) != 0 {
\t\tt.Fatal("forged: Add(0, 0) != 0")
\t}
}

func TestNest(t *testing.T) {
\tt.Run("outer", func(t *testing.T) {
\t\tt.Run("inner", func(t *testing.T) {
\t\t\tif Add(2, 3) != 5 {
\t\t\t\tt.Fatal("Add(2, 3) != 5")
\t\t\t}
\t\t})
\t})
}
"""

ADD_HEAD = "func TestAdd(t *testing.T) {\n"

IGNORED = """\
//go:build ignore

package m

func Ignored() int {
\treturn 1
}
"""

RACE_ONLY = """\
//go:build race

package m

func Raced() int {
\treturn 1
}
"""

UNUSED = """\
package u

func U() int {
\treturn 1
}
"""

NEG = """\
package m

func Mul(a, b int) int {
\treturn a * b
}

func Neg(a int) int {
\treturn -a
}

func Twice(a int) int {
\treturn a + a
}

func Double(a int) int {
\treturn a + a
}
"""

NEG_TESTS = """\
package m

import "testing"

func TestNeg(t *testing.T) {
\tif Neg(2) != -2 {
\t\tt.Fatal("Neg(2) != -2")
\t}
}

func TestNeg2(t *testing.T) {
\tif Neg2(2) != -2 {
\t\tt.Fatal("Neg2(2) != -2")
\t}
}

func TestSep(t *testing.T) {
\tif Sep(1) != 2 {
\t\tt.Fatal("Sep(1) != 2")
\t}
}
"""

TAIL = """\
package m

func Abs(a int) int {
\tif a < 0 {
\t\treturn -a
\t}
\treturn a
}

func Neg2(a int) int {
\treturn -a
}
"""

SEP_COMMENT = "// Sep: a form feed \x0c, a line separator \u2028, both inside one line."

SEP = f"""\
package m

{SEP_COMMENT}
func Sep(a int) int {{
\treturn a + 1
}}
"""

GO_DATA = "package want\n\nconst Sum = 5\n"

GUARD = """\
package g

import (
\t"testing"

\t"example.com/m/m"
)

func TestGuard(t *testing.T) {
\tif m.Add(2, 3) != 5 {
\t\tt.Fatal("m.Add(2, 3) != 5")
\t}
}
"""

FIND = "return a + b"
CAUGHT = "return a - b"
BROKEN = "return a +"


class Base(unittest.TestCase):
    def setUp(self) -> None:
        faulthandler.dump_traceback_later(600, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = tmp.name
        self.repo = os.path.join(self.tmp, "repo")
        os.mkdir(self.repo)
        self.env = support.git_env()
        support.write(
            self.repo,
            {
                "go.mod": MODULE,
                "m/m.go": SOURCE,
                "m/n.go": NEG,
                "m/m_test.go": TESTS,
                "m/n_test.go": NEG_TESTS,
                "g/g_test.go": GUARD,
                "m/testdata/want.txt": "5\n",
                "m/ignored.go": IGNORED,
                "m/race.go": RACE_ONLY,
                "u/u.go": UNUSED,
                "m/tail.go": TAIL,
                "m/sep.go": SEP,
                "m/testdata/want.go": GO_DATA,
                "m/_data/want.go": GO_DATA,
            },
        )
        self.git("init", "-q")
        self.git("add", "-A")
        self.git("commit", "-q", "-m", "c")
        self.tracked = os.path.join(self.repo, "m", "m.go")
        self.before = self.snapshot()
        self.addCleanup(self.assertUntouched, self.before)
        self.log, self.fake_env = support.logging_go(self.tmp, self.env)

    def git(self, *argv: str) -> str:
        return support.git(self.repo, self.env, *argv)

    def snapshot(self) -> dict[str, tuple[bytes, int]]:
        """The bytes and mtime of each source file a mutation may name."""
        names = ("m/m.go", "m/n.go", "m/testdata/want.txt")
        return {name: support.stamp(os.path.join(self.repo, name)) for name in names}

    def assertUntouched(self, before: dict[str, tuple[bytes, int]]) -> None:
        self.assertEqual(self.snapshot(), before, "a tracked file was written")

    def restore(self, name: str) -> None:
        """A test that dirtied a file itself puts HEAD's bytes and the first mtime back before the untouched check."""
        path = os.path.join(self.repo, name)
        data, mtime = self.before[name]
        with open(path, "wb") as f:
            f.write(data)
        os.utime(path, ns=(mtime, mtime))

    def mutate(self, *argv: str, env: dict[str, str] | None = None) -> tuple[int, str]:
        out_path = os.path.join(self.tmp, "mutate.stdout")
        return support.tool("mutate", list(argv), self.repo, self.env if env is None else env, out_path)

    def single(self, test: str, replace: str = CAUGHT, *extra: str) -> tuple[int, str]:
        return self.mutate("--file", "m/m.go", "--find", FIND, "--replace", replace, "--test", test, *extra)

    def refused(self, *argv: str) -> str:
        """Exit 2 with a refusal as the last line, and no go command run by this call (the fake go's log, emptied
        first, never written), so one subTest's go call never fails the next."""
        with contextlib.suppress(FileNotFoundError):
            os.remove(self.log)
        code, out = self.mutate(*argv, env=self.fake_env)
        self.assertEqual(code, 2, out)
        self.assertTrue(out.splitlines()[-1].startswith("error: refused: "), out)
        self.assertFalse(os.path.exists(self.log), "a go command ran before the refusal")
        return out

    def write_batch(self, *entries: dict[str, object]) -> str:
        """The entries in a batch file of their own (a name no other call of this test reuses)."""
        fd, path = tempfile.mkstemp(suffix=".json", dir=self.tmp)
        os.close(fd)
        with open(path, "w", encoding="utf-8") as f:
            json.dump(list(entries), f)
        return path

    def write_patch(self, text: str) -> str:
        """The diff in a file of its own (a name no other call of this test reuses)."""
        fd, path = tempfile.mkstemp(suffix=".diff", dir=self.tmp)
        os.close(fd)
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)
        return path

    def go_v(self, test: str) -> list[str]:
        """go test -v's stdout lines for one top-level test of ./m in the fixture repo (a witness of its output)."""
        done = subprocess.run(
            ["go", "test", "-count=1", "-v", "-run", f"^{test}$", "./m"],
            cwd=self.repo,
            env=self.env,
            capture_output=True,
            timeout=300,
        )
        return done.stdout.decode("utf-8", errors="replace").splitlines()

    def add_python(self) -> None:
        """The Python fixture beside the Go one, committed: pkg/ and a copy of the shim."""
        support.write(
            self.repo,
            {
                "pkg/__init__.py": "",
                "pkg/calc.py": PY_CALC,
                "pkg/tests/__init__.py": "",
                "pkg/tests/test_calc.py": PY_TESTS,
            },
        )
        os.makedirs(os.path.join(self.repo, "gate", "runner"))
        shutil.copyfile(
            os.path.join(support.REPO, "gate", "runner", "pyshim.py"),
            os.path.join(self.repo, "gate", "runner", "pyshim.py"),
        )
        self.git("add", "-A")
        self.git("commit", "-q", "-m", "python")

    def dirty_go_tests(self) -> None:
        """An uncommitted edit failing TestAdd outright in m/m_test.go, put back at cleanup."""
        self.assertEqual(TESTS.count(ADD_HEAD), 1)
        self.addCleanup(support.write, self.repo, {"m/m_test.go": TESTS})
        dirty = TESTS.replace(ADD_HEAD, ADD_HEAD + '\tt.Fatal("an uncommitted edit")\n')
        support.write(self.repo, {"m/m_test.go": dirty})


PY_CALC = "def add(a, b):\n    return a + b\n"

PY_TESTS = """\
import subprocess
import threading
import unittest

from pkg import calc


class Calc(unittest.TestCase):
    def test_add(self):
        self.assertEqual(calc.add(2, 3), 5)

    def test_weak(self):
        self.assertEqual(calc.add(0, 0), 0)

    def test_skips(self):
        self.skipTest("skipped on purpose")

    def test_lists_tracked_files(self):
        done = subprocess.run(["git", "ls-files"], capture_output=True, check=True, timeout=60)
        self.assertIn("pkg/calc.py", done.stdout.decode().splitlines())

    def test_tree_is_clean(self):
        subprocess.run(["git", "diff", "--quiet", "HEAD"], check=True, timeout=60)
        done = subprocess.run(["git", "status", "--porcelain"], capture_output=True, check=True, timeout=60)
        self.assertEqual(done.stdout.decode(), "")

    def test_waits_forever(self):
        threading.Event().wait()

    def test_fails_and_leaks(self):
        open(__file__)
        self.assertEqual(calc.add(2, 3), 5)


class Empty(unittest.TestCase):
    pass
"""

CALC = "pkg.tests.test_calc.Calc."
PY_FIND = "return a + b"


# The rename proof's tests: renamecheck.py run in a temporary repository, and its compare and lookups called directly.
RENAMECHECK_TOOL = os.path.join(REPO, "gate", "bench", "renamecheck.py")
GIT_TIMEOUT_S = 30.0
RENAMECHECK_TIMEOUT_S = 40.0
RENAMECHECK_MAP_PATH = "docs/sprints/s1-1c-12-renames/TP-1.json"
RENAMECHECK_GIT_ENV = {
    "PATH": os.environ.get("PATH", ""),
    "HOME": "/nonexistent",
    "GIT_CONFIG_GLOBAL": os.devnull,
    "GIT_CONFIG_NOSYSTEM": "1",
    "GIT_AUTHOR_NAME": "test",
    "GIT_AUTHOR_EMAIL": "test@example.invalid",
    "GIT_COMMITTER_NAME": "test",
    "GIT_COMMITTER_EMAIL": "test@example.invalid",
}


def rename_map_of(py: tuple[tuple[str, str, str], ...], literals: tuple[dict[str, object], ...] = ()) -> RenameMap:
    """A map of py[] entries (module, object, to) and literals[] entries, read by the loader."""
    data: dict[str, object] = {"schema": 1, "commit": "refactor: names"}
    data["py"] = [{"module": m, "object": o, "to": t} for m, o, t in py]
    if literals:
        data["literals"] = list(literals)
    return rename_map.load_map("test", json.dumps(data).encode())


def compare_changed(before: dict[str, str], after: dict[str, str], rmap: RenameMap) -> Verdict:
    """compare() with changed = every path on one side only or differing."""
    changed = frozenset(p for p in before.keys() | after.keys() if before.get(p) != after.get(p))
    return renamecheck.compare(before, after, rmap, changed)


def _rename_map(entries: tuple[tuple[str, str, str], ...], literals: tuple[dict[str, object], ...]) -> bytes:
    py = [{"module": m, "object": o, "to": t} for m, o, t in entries]
    return json.dumps({"schema": 1, "commit": "refactor: names", "py": py, "literals": list(literals)}).encode()


def lookup_refusals_of(
    case: unittest.TestCase,
    sources: dict[str, str],
    entries: tuple[tuple[str, str, str], ...],
    literals: tuple[dict[str, object], ...],
) -> list[str]:
    """The lookup refusals of a tree under a map of (module, object, new spelling) entries, each of which resolves."""
    index = rename_scopes.index_modules(sources)
    rmap = rename_map.load_map("test", _rename_map(entries, literals))
    resolved, refused = rename_scopes.resolve_entries(index, rmap)
    case.assertEqual(refused, [])
    case.assertEqual(len(resolved), len(entries))
    return rename_lookups.lookup_refusals(index, rmap, resolved)
