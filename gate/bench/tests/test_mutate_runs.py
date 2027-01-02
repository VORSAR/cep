"""mutate.py, one run: one mutation committed in a throwaway worktree of HEAD, its one designated test run there, and a
tracked file never written. The outcomes and their exit codes, a test in another package, the one worktree every
command reads, the files a test build compiles, and a SIGTERM mid-run.

The fixture Go module and MutateToolTest, the repository each test owns, are support.py's.
"""

import contextlib
import json
import os
import re
import signal
import stat
import subprocess
import sys
import unittest

from gate import wait
from gate.bench.tests import support
from gate.bench.tests.support import BROKEN, CALC, CAUGHT, FIND, PY_FIND, PY_TESTS, MutateToolTest

CAP_S = 60


class Outcomes(MutateToolTest):
    def test_a_caught_mutation_is_red(self):
        code, out = self.single("TestAdd")
        self.assertEqual(code, 0, out)
        self.assertEqual(out.splitlines()[-1], "outcome: red", out)
        self.assertIn("-\treturn a + b\n+\treturn a - b\n", out)
        self.assertIn("--- a/m/m.go\n+++ b/m/m.go\n", out)
        self.assertIn("test: TestAdd", out)
        self.assertIn(f"head: {self.git('rev-parse', 'HEAD')}", out)
        self.assertIn("go: go version go", out)

    def test_an_uncaught_mutation_is_green(self):
        code, out = self.single("TestWeak")
        self.assertEqual(code, 1, out)
        self.assertEqual(out.splitlines()[-1], "outcome: green", out)

    def test_a_mutant_that_does_not_compile_is_invalid(self):
        code, out = self.single("TestAdd", BROKEN)
        self.assertEqual(code, 1, out)
        self.assertEqual(out.splitlines()[-1], "outcome: invalid", out)
        self.assertIn("m.go:5:1: syntax error", out)  # the tail of the build error, at the `}`

    def test_a_test_hanging_past_the_timeout_is_timeout(self):
        code, out = self.single("TestHang", CAUGHT, "--timeout", "2s")
        self.assertEqual(code, 1, out)
        self.assertEqual(out.splitlines()[-1], "outcome: timeout", out)

    def test_a_failure_at_the_tests_own_context_deadline_is_red_not_timeout(self):
        code, out = self.single("TestDeadline", CAUGHT, "--timeout", "30s")
        self.assertEqual(code, 0, out)
        self.assertEqual(out.splitlines()[-1], "outcome: red", out)

    def test_a_log_line_continued_as_a_timeout_panic_never_reads_timeout(self):
        """go test -v indents a t.Log continuation line; go's own timeout panic starts its line."""
        self.assertIn("        panic: test timed out after 1s", self.go_v("TestForgeTimeout"))  # the witness
        code, out = self.single("TestForgeTimeout")
        self.assertEqual(code, 1, out)
        self.assertEqual(out.splitlines()[-1], "outcome: green", out)

    def test_a_test_printing_a_timeout_panic_at_a_line_start_and_passing_is_green(self):
        """go test's own timeout: the panic from a test that never ended, and the package's fail (go test -json)."""
        self.assertIn("panic: test timed out after 1s", self.go_v("TestFakeTimeout"))  # the witness, at a line start
        code, out = self.single("TestFakeTimeout")
        self.assertEqual(code, 1, out)
        self.assertEqual(out.splitlines()[-1], "outcome: green", out)

    def test_exit_0_with_no_pass_line_for_the_test_is_invalid(self):
        code, out = self.single("TestNoSuchTest")
        self.assertEqual(code, 1, out)
        self.assertEqual(out.splitlines()[-1], "outcome: invalid", out)


class OtherPackage(MutateToolTest):
    """--pkg: the designated test lives in another package (a guard test of the mutated package's contract)."""

    def test_a_mutation_caught_by_a_test_in_another_package_is_red(self):
        code, out = self.single("TestGuard", CAUGHT, "--pkg", "g")
        self.assertEqual(code, 0, out)
        self.assertIn("package: ./g", out)
        self.assertEqual(out.splitlines()[-1], "outcome: red", out)

    def test_without_pkg_the_files_own_package_runs_and_finds_no_such_test(self):
        code, out = self.single("TestGuard")
        self.assertEqual(code, 1, out)
        self.assertIn("package: ./m", out)
        self.assertEqual(out.splitlines()[-1], "outcome: invalid", out)

    def test_a_pkg_with_a_leading_dot_slash_is_printed_once(self):
        code, out = self.single("TestGuard", CAUGHT, "--pkg", "./g")
        self.assertEqual(code, 0, out)
        self.assertIn("package: ./g\n", out)
        self.assertNotIn("././", out)
        self.assertEqual(out.splitlines()[-1], "outcome: red", out)

    def test_a_batch_entry_takes_its_own_pkg(self):
        path = os.path.join(self.tmp, "batch.json")
        entries = [
            {"file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestGuard", "pkg": "g"},
            {"file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestAdd"},
        ]
        with open(path, "w", encoding="utf-8") as f:
            json.dump(entries, f)
        code, out = self.mutate("--batch", path)
        self.assertEqual(code, 0, out)
        self.assertEqual(out.splitlines()[-1], "counts: red 2, green 0, timeout 0, invalid 0", out)


PY_ADD = "    def test_add(self):\n"


class OneTree(MutateToolTest):
    """Every run, Go and Python, in the run's worktree of HEAD with the plant committed, one way of running for both:
    an uncommitted edit never reaches a run, a data file read at run time is planted, and the `head:` line names the
    tree tested."""

    def test_an_uncommitted_edit_never_reaches_a_go_run(self):
        self.dirty_go_tests()
        done = subprocess.run(
            ["go", "test", "-count=1", "-v", "-run", "^TestAdd$", "./m"],
            cwd=self.repo,
            env=self.env,
            capture_output=True,
            timeout=300,
        )
        self.assertIn("--- FAIL: TestAdd (", done.stdout.decode("utf-8", errors="replace"))  # the edit, compiled
        code, out = self.single("TestAdd", "return b + a")
        self.assertEqual(code, 1, out)
        self.assertIn(f"head: {self.git('rev-parse', 'HEAD')}", out)
        self.assertEqual(out.splitlines()[-1], "outcome: green", out)

    def test_a_plant_in_a_data_file_the_test_reads_is_red(self):
        code, out = self.mutate(
            "--file", "m/testdata/want.txt", "--find", "5", "--replace", "6", "--test", "TestData", "--pkg", "m"
        )
        self.assertEqual(code, 0, out)
        self.assertIn("-5\n+6\n", out)
        self.assertEqual(out.splitlines()[-1], "outcome: red", out)

    def test_a_plain_batch_of_go_and_py_entries_prints_one_head_and_runs_both_at_it(self):
        self.add_python()
        head = self.git("rev-parse", "HEAD")
        self.dirty_go_tests()
        self.assertEqual(PY_TESTS.count(PY_ADD), 1)
        self.addCleanup(support.write, self.repo, {"pkg/tests/test_calc.py": PY_TESTS})
        dirty = PY_TESTS.replace(PY_ADD, PY_ADD + '        self.fail("an uncommitted edit")\n')
        support.write(self.repo, {"pkg/tests/test_calc.py": dirty})
        path = self.write_batch(
            {"file": "m/m.go", "find": FIND, "replace": "return b + a", "test": "TestAdd"},
            {"file": "pkg/calc.py", "find": PY_FIND, "replace": "return b + a", "py": CALC + "test_add"},
        )
        code, out = self.mutate("--batch", path)
        self.assertEqual(code, 1, out)
        self.assertEqual([line for line in out.splitlines() if line.startswith("head: ")], [f"head: {head}"], out)
        self.assertIn("entry 1: green", out)
        self.assertIn("entry 2: green", out)
        self.assertEqual(out.splitlines()[-1], "counts: red 0, green 2, timeout 0, invalid 0", out)


class Compiled(MutateToolTest):
    """A .go plant in a file ./<pkg>'s test build never compiles is refused before any build: `go list -deps -test`
    at the revision planted names the files compiled. A non-.go plant is applied in the worktree (OneTree)."""

    def go_calls(self, *argv: str) -> tuple[int, str, list[list[str]]]:
        """A run under the logging fake go (go list handed to the real go): its exit, its output, and each go call's
        arguments."""
        with contextlib.suppress(FileNotFoundError):
            os.remove(self.log)
        code, out = self.mutate(*argv, env=self.fake_env)
        with open(self.log, encoding="utf-8") as f:
            return code, out, [line.split()[1:] for line in f]

    def refused_after_listing(self, *argv: str) -> str:
        """Exit 2 with a refusal as the last line, and one go call, the go list naming the files compiled: no
        build ran."""
        code, out, calls = self.go_calls(*argv)
        self.assertEqual(code, 2, out)
        self.assertTrue(out.splitlines()[-1].startswith("error: refused: "), out)
        self.assertEqual([call[0] for call in calls], ["list"], out)
        return out

    def test_a_plant_in_a_go_build_ignore_file_is_refused_before_any_build(self):
        out = self.refused_after_listing(
            "--file", "m/ignored.go", "--find", "return 1", "--replace", "this is not Go", "--test", "TestAdd"
        )
        self.assertEqual(out.splitlines()[-1], "error: refused: m/ignored.go is not compiled by ./m's test build")

    def test_a_plant_in_a_package_or_a_test_file_the_test_build_never_compiles_is_refused(self):
        # No subTest: a plant reading every case wrong must stop this test at its first case (--py's one failure).
        cases = (
            (("u/u.go", "return 1", "return 2", "TestAdd", "m"), "u/u.go is not compiled by ./m's test build"),
            (  # m is compiled into g's test, m's own tests are not
                ("m/m_test.go", "func TestWeak(", "func TestWeak2(", "TestGuard", "g"),
                "m/m_test.go is not compiled by ./g's test build",
            ),
        )
        for (file, find, replace, test, pkg), reason in cases:
            argv = ("--file", file, "--find", find, "--replace", replace, "--test", test, "--pkg", pkg)
            out = self.refused_after_listing(*argv)
            self.assertEqual(out.splitlines()[-1], f"error: refused: {reason}", out)

    def test_a_go_file_under_testdata_or_an_underscore_directory_is_data_and_planted(self):
        # No subTest (as above). The go tool never compiles testdata, _ or . directories: a test may read them.
        for path in ("m/testdata/want.go", "m/_data/want.go"):
            argv = ("--file", path, "--find", "Sum = 5", "--replace", "Sum = 6", "--test", "TestGoData", "--pkg", "m")
            code, out = self.mutate(*argv)
            self.assertEqual(code, 0, f"{path}: {out}")
            self.assertEqual(out.splitlines()[-1], "outcome: red", out)

    def cgo(self, *argv: str) -> tuple[int, str, list[str]]:
        """A run under the logging fake go with CGO_ENABLED=0, as the gate pins it, and a linux/amd64 target (on darwin
        the race detector needs no cgo, so only a linux target's go list -race shows CI's requirement on any host; the
        fake go builds nothing): its exit, its output, and each go call's subcommand with the CGO_ENABLED it saw."""
        for path in (self.log, self.log + ".env"):
            with contextlib.suppress(FileNotFoundError):
                os.remove(path)
        env = {**self.fake_env, "CGO_ENABLED": "0", "GOOS": "linux", "GOARCH": "amd64"}
        code, out = self.mutate(*argv, env=env)
        with open(self.log + ".env", encoding="utf-8") as f:
            return code, out, [line.rstrip("\n") for line in f]

    def test_under_race_go_list_and_go_test_run_with_cgo_on(self):
        """The race detector needs cgo: the gate pins CGO_ENABLED=0, and its race row turns it on for its own go."""
        argv = ("--file", "m/race.go", "--find", "return 1", "--replace", "return 2", "--test", "TestAdd", "--race")
        code, out, calls = self.cgo(*argv)
        self.assertEqual(code, 1, out)  # the fake go test prints nothing: invalid
        seen = [call for call in calls if not call.startswith("version ")]  # the record's go version
        self.assertEqual(seen, ["list CGO_ENABLED=1", "test CGO_ENABLED=1"], out)

    def test_without_race_cgo_enabled_passes_through(self):
        code, out, calls = self.cgo("--file", "m/m.go", "--find", FIND, "--replace", CAUGHT, "--test", "TestAdd")
        self.assertEqual(code, 1, out)
        seen = [call for call in calls if not call.startswith("version ")]
        self.assertEqual(seen, ["list CGO_ENABLED=0", "test CGO_ENABLED=0"], out)

    def test_a_plant_in_a_race_only_file_is_compiled_under_race(self):
        argv = ("--file", "m/race.go", "--find", "return 1", "--replace", "return 2", "--test", "TestAdd", "--race")
        code, out, calls = self.go_calls(*argv)
        self.assertEqual(code, 1, out)  # the fake go test prints nothing: invalid
        self.assertEqual([call[0] for call in calls], ["list", "version", "test"], out)  # version: the record
        self.assertIn("-race", calls[0], out)


# One run_side call in a process of its own, cwd the fixture repo (mutate reads git and paths from its cwd): argv is
# the repo, the spec's JSON, "raw" or "default", the result file and the scratch directory. The default call passes no
# raw keyword, as every existing caller does.
SIDE_PROGRAM = """\
import json, sys
sys.path.insert(0, sys.argv[1])
from gate.bench import mutate
spec, mode, out, scratch = json.loads(sys.argv[2]), sys.argv[3], sys.argv[4], sys.argv[5]
e = mutate.entry(spec, "120s")
head = mutate.head_commit()
with mutate.Worktrees() as trees:
    keywords = {"raw": True} if mode == "raw" else {}
    args = mutate.run_args()
    outcome, result, notes = mutate.run_side(e, e.target, args, scratch, trees, head, e.changes, **keywords)
with open(out, "w", encoding="utf-8") as f:
    json.dump({"outcome": outcome, "stdout": result.stdout, "notes": notes}, f)
"""

# TestAdd's t.Fatal under the CAUGHT plant: m_test.go's line 14 in support.TESTS (package, a blank line, the import
# block's eight lines, a blank line, the func line, the if line, then the call).
ADD_FAILURE = "    m_test.go:14: Add(2, 3) != 5\n"


class RawEvents(MutateToolTest):
    """run_side(..., raw=True), the ledger's plant runs: go test -json without -v, its stdout the events unchanged (go
    writes OutputType "error" only without -v); without raw, every existing caller's path: -v and the shown text."""

    PLANT = {"file": "m/m.go", "find": FIND, "replace": CAUGHT, "test": "TestAdd"}

    def side(self, spec: dict[str, object], mode: str, env: dict[str, str] | None = None) -> dict[str, object]:
        out = os.path.join(self.tmp, f"side-{mode}.json")
        scratch = os.path.join(self.tmp, f"scratch-{mode}")
        os.makedirs(scratch, exist_ok=True)
        argv = [sys.executable, "-I", "-B", "-c", SIDE_PROGRAM, support.REPO, json.dumps(spec), mode, out, scratch]
        done = subprocess.run(
            argv,
            cwd=self.repo,
            env=self.env if env is None else env,
            stdin=subprocess.DEVNULL,
            capture_output=True,
            timeout=600,
        )
        self.assertEqual(done.returncode, 0, done.stderr.decode("utf-8", errors="replace"))
        with open(out, encoding="utf-8") as f:
            return json.load(f)

    def go_tests(self, spec: dict[str, object], mode: str) -> list[list[str]]:
        """The arguments of each go test call one run_side makes under the logging fake go."""
        with contextlib.suppress(FileNotFoundError):
            os.remove(self.log)
        self.side(spec, mode, self.fake_env)
        with open(self.log, encoding="utf-8") as f:
            calls = [line.split()[1:] for line in f]
        return [call for call in calls if call[:1] == ["test"]]

    def test_a_raw_go_run_has_no_v_and_keeps_its_run_events(self):
        self.assertEqual(
            self.go_tests(self.PLANT, "raw"),
            [["test", "-json", "-count=1", "-run", "^TestAdd$", "-timeout", "120s", "./m"]],
        )
        table = {**self.PLANT, "test": "TestTable", "subtest": "F3"}  # the probe goes through the raw path too
        self.assertEqual(
            self.go_tests(table, "raw"),
            [["test", "-json", "-count=1", "-run", "^TestTable$/^F3(#[0-9]{2,})?$", "-timeout", "120s", "./m"]],
        )
        events = [json.loads(line) for line in str(self.side(self.PLANT, "raw")["stdout"]).splitlines()]
        mine = [(e["Action"], e.get("Output"), e.get("OutputType")) for e in events if e.get("Test") == "TestAdd"]
        self.assertIn(("run", None, None), mine)
        self.assertIn(("output", "=== RUN   TestAdd\n", "frame"), mine)
        self.assertIn(("fail", None, None), mine)

    def test_run_side_raw_returns_the_json_events(self):
        got = self.side(self.PLANT, "raw")
        self.assertEqual(got["outcome"], "red", got)
        lines = str(got["stdout"]).splitlines()
        self.assertTrue(lines, got)
        events = [json.loads(line) for line in lines]  # every line one event: nothing rewritten as text
        self.assertTrue(all(isinstance(e, dict) and "Action" in e for e in events), got)
        errors = [e["Output"] for e in events if e.get("OutputType") == "error" and e.get("Test") == "TestAdd"]
        self.assertEqual(errors, [ADD_FAILURE], got)

    def test_a_default_go_run_keeps_v_and_its_shown_output(self):
        self.assertEqual(
            self.go_tests(self.PLANT, "default"),
            [["test", "-json", "-count=1", "-v", "-run", "^TestAdd$", "-timeout", "120s", "./m"]],
        )
        got = self.side(self.PLANT, "default")
        self.assertEqual(got["outcome"], "red", got)
        timeless = [re.sub(r"\(\d+\.\d+s\)$|\t\d+\.\d+s$", "<t>", line) for line in str(got["stdout"]).splitlines()]
        want = [
            "=== RUN   TestAdd",
            ADD_FAILURE.removesuffix("\n"),
            "--- FAIL: TestAdd <t>",
            "FAIL",
            "FAIL\texample.com/m/m<t>",
        ]
        self.assertEqual(timeless, want, got)


class StopMidRun(MutateToolTest):
    def test_sigterm_mid_run_leaves_the_file_and_no_process_of_the_group(self):
        fifo = os.path.join(self.tmp, "hold.fifo")
        os.mkfifo(fifo)
        fd = os.open(fifo, os.O_RDONLY | os.O_NONBLOCK)
        self.addCleanup(os.close, fd)
        pgid_path = os.path.join(self.tmp, "hold.pgid")
        env = {**self.env, "HOLD_FIFO": fifo, "HOLD_PGID": pgid_path}
        script = os.path.join(support.REPO, "gate", "bench", "mutate.py")
        argv = [sys.executable, "-I", "-B", script, "--file", "m/m.go", "--find", FIND, "--replace", "return b + a"]
        with open(os.path.join(self.tmp, "mutate.stdout"), "wb") as out:
            proc = subprocess.Popen(
                [*argv, "--test", "TestHold", "--timeout", "300s"],
                cwd=self.repo,
                env=env,
                stdin=subprocess.DEVNULL,
                stdout=out,
                stderr=out,
            )
        self.addCleanup(proc.wait)
        self.addCleanup(self.kill, proc)

        def started() -> bytes:
            try:
                return os.read(fd, 1)
            except BlockingIOError:
                return b""

        self.assertEqual(wait.until("the held test to write its start byte", started, cap_s=CAP_S), b"s")
        with open(pgid_path, encoding="ascii") as f:
            pgid = int(f.read())
        self.addCleanup(self.killpg, pgid)
        self.assertTrue(self.group_alive(pgid))  # the witness: the go group is running
        proc.send_signal(signal.SIGTERM)
        self.assertEqual(proc.wait(timeout=CAP_S), 2)

        def at_eof() -> bool:
            try:
                return os.read(fd, 64) == b""
            except BlockingIOError:
                return False

        wait.until("every holder of the witness fifo to be gone", at_eof, cap_s=CAP_S)
        self.assertFalse(self.group_alive(pgid), f"process group {pgid} outlived mutate.py")
        self.assertEqual(stat.S_IFMT(os.stat(self.tracked).st_mode), stat.S_IFREG)

    @staticmethod
    def group_alive(pgid: int) -> bool:
        """Whether the group has a member left to signal. One live member, this user's own, is enough for the signal
        to go through, beside a zombie too; EPERM is macOS's answer for a group with only a zombie, or one ps still
        holds."""
        try:
            os.killpg(pgid, 0)
        except ProcessLookupError, PermissionError:
            return False
        return True

    @staticmethod
    def kill(proc: subprocess.Popen[bytes]) -> None:
        with contextlib.suppress(ProcessLookupError):
            proc.kill()

    @staticmethod
    def killpg(pgid: int) -> None:
        with contextlib.suppress(ProcessLookupError, PermissionError):
            os.killpg(pgid, signal.SIGKILL)


if __name__ == "__main__":
    unittest.main()
