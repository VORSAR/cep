"""load.py: a go test run under CPU hogs, its per-test pass counts from -json, and hogs gone whatever happened."""

import contextlib
import faulthandler
import json
import os
import signal
import subprocess
import sys
import tempfile
import unittest

from gate import wait
from gate.bench.tests import support
from gate.runner import registry, timing
from gate.runner.tests.support import SIGNAL_HANDLER_WAIT_CODE, thread_taking_signal_code

# The load row's slowest recorded CI time, in seconds: its record's duration_ms in the dispatched nightlies
# 46222786584, 46229102774 and 46230451356 on e501a248 (92.0, 63.4 and 101.0 s), and the confirming nightly
# 46232497662 on 9e9fdf3c (68.9 s). Its --wall must be at least 3 x this (LoadBudget).
SLOWEST_CI_LOAD_S = 101.0
# Each gate/timing.json go entry's wall, in seconds, as load.py printed it (`<pkg> <test>: wall <w> s`) in the
# confirming nightly 46232497662 on 9e9fdf3c, the first CI run of the per-entry caps (timeout_s). Each entry's
# timeout_s must be at least 3 x its wall here (LoadBudget); a renamed or added entry must be measured in CI and
# added.
SLOWEST_CI_ENTRY_S: dict[tuple[str, str], float] = {
    ("internal/playback", "TestLiveEqualsReplay"): 33.1,
    ("internal/playback", "TestArrivalRecordingReplaysByteForByte"): 0.7,
    ("internal/playback", "TestArrivalStampsLiveEventsInArrivalOrder"): 0.7,
    ("internal/playback", "TestConcurrentPayloadSendsReplayToTheLiveOutputs"): 0.9,
    ("internal/playback", "TestTheDeepestAcceptedPayloadAndObjectRecordAndReplay"): 0.9,
    ("internal/playback", "TestDurationAndTimestampOverflowDropsTheEventForThatRuleOnly"): 0.7,
    ("internal/playback", "TestATextInvisiblesKeyPartReplaysAsLive"): 0.7,
    ("internal/playback", "TestAPayloadWhoseCleanedTextOutgrowsTheLineIsRejectedOrReplays"): 4.9,
    ("internal/playback", "TestRecordingStatsCountOneRecordPerWrittenLine"): 0.6,
    ("internal/playback", "TestSendOfABatchIDLongerThanARecordingLineIsRefusedOrRecorded"): 0.7,
    ("internal/playback", "TestTableWriteOfARowLongerThanARecordingLineIsRefusedOrRecorded"): 0.9,
    ("internal/playback", "TestATickPastTheYear9999NeverLeavesAnUnreadableRecording"): 0.8,
    ("internal/runtime", "TestEachErrorClassMovesOnlyItsOwnCounters"): 0.8,
    ("internal/playback", "TestIngestFlagDeclaredStream"): 0.8,
    ("internal/runtime", "TestInvisiblesFlagIsReadableOnEveryStream"): 0.7,
    ("internal/playback", "TestMultiPartKeysLiveEqualsReplay"): 5.8,
    ("internal/playback", "TestMultiPartKeysWorkedExamples"): 0.9,
    ("internal/playback", "TestOverflowDropsTheEventForThatRuleOnly"): 0.8,
    ("internal/playback", "TestRecorderCallOrder"): 0.8,
    # Its scenario ran inside TestRecorderCallOrder in that nightly, so that wall bounds its own.
    ("internal/playback", "TestAFailedRecorderIsNeverCalledAgain"): 0.8,
    ("internal/playback", "TestRecorderFailureLeavesDetectionRunning"): 1.1,
    ("internal/playback", "TestRecorderReplayGivesTheLiveRun"): 0.6,
    ("internal/playback", "TestRecordingStampsNeverFallBelowTheStart"): 0.7,
    ("internal/runtime", "TestSendPayloadRefusesAWrongTarget"): 0.7,
    ("internal/playback", "TestARecordingThatOverflowsStaysReadable"): 1.2,
    ("internal/runtime", "TestAnOverflowedRecordingWritesItsQueuedRecordsThenSettles"): 3.3,
    ("internal/runtime", "TestCloseStopsAnIdleRecorderItGaveUpOn"): 0.6,
    ("internal/runtime", "TestRecorderQueueFullEndsTheRecording"): 0.6,
    ("internal/playback", "TestARecordingThatFallsBehindStops"): 3.6,
}

CAP_S = 60
MODULE = "module example.com/l\n\ngo 1.27\n"
SOURCE = "package l\n\nfunc One() int { return 1 }\n"
TESTS = """\
package l

import "testing"

func TestOK(t *testing.T) {
\tif One() != 1 {
\t\tt.Fatal("One() != 1")
\t}
}
"""


def event(action: str, test: str | None = None, output: str | None = None) -> str:
    record = {"Action": action, "Package": "example.com/l"}
    if test is not None:
        record["Test"] = test
    if output is not None:
        record["Output"] = output
    return json.dumps(record) + "\n"


def died_in_a_test() -> str:
    """TestOK passes; the binary dies under TestSlow (go test's -timeout panic): test2json gives TestSlow a run action
    and no result, a fail for the package only, and the panic as output events, followed by more goroutine lines
    than the tail holds."""
    lines = [event("run", "TestOK"), event("output", "TestOK", "=== RUN   TestOK\n")]
    lines += [event("output", "TestOK", "--- PASS: TestOK (0.00s)\n"), event("pass", "TestOK")]
    lines += [event("run", "TestSlow"), event("output", "TestSlow", "=== RUN   TestSlow\n")]
    lines += [event("output", None, "panic: test timed out after 3s\n"), event("output", None, "\trunning tests:\n")]
    lines += [event("output", None, "\t\tTestSlow (3s)\n")]
    lines += [event("output", None, f"goroutine {i} [sleep]:\n") for i in range(30)]
    lines += [event("output", None, "FAIL\texample.com/l\t3.012s\n"), event("fail")]
    return "".join(lines)


def three_runs_one_flaky() -> str:
    """-count=3 over TestOK (passes every run) and TestFlaky (fails its second run), with a subtest of TestOK."""
    lines = []
    for run in (1, 2, 3):
        lines += [event("run", "TestOK"), event("run", "TestOK/sub"), event("pass", "TestOK/sub")]
        lines += [event("pass", "TestOK"), event("run", "TestFlaky")]
        lines.append(event("fail" if run == 2 else "pass", "TestFlaky"))
    lines += ["FAIL\n", event("fail")]
    return "".join(lines)


class LoadToolTest(unittest.TestCase):
    def setUp(self) -> None:
        faulthandler.dump_traceback_later(600, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = tmp.name
        self.log = os.path.join(self.tmp, "go.log")

    def fake(
        self, stdout: str, exit_code: int = 0, *, hang: bool = False, log: bool = True, first: str = ""
    ) -> dict[str, str]:
        """A fake go that runs the code `first`, logs its pid and argv, prints `stdout`, then exits or blocks until
        stopped. With log=False it blocks before logging: a go the wall clock stops before its first line, as on a
        loaded machine."""
        body = (
            f"import os, signal, sys\n{first}"
            f"while not {log!r}:\n"
            "    signal.pause()\n"
            f"with open({self.log!r}, 'a', encoding='utf-8') as f:\n"
            "    f.write(str(os.getpid()) + ' ' + ' '.join(sys.argv[1:]) + '\\n')\n"
            f"sys.stdout.write({stdout!r})\n"
            "sys.stdout.flush()\n"
            f"while {hang!r}:\n"
            "    signal.pause()\n"
            f"sys.exit({exit_code})\n"
        )
        return {**os.environ, "PATH": support.fake_go(self.tmp, body) + os.pathsep + os.environ["PATH"]}

    def load(self, argv: list[str], env: dict[str, str], cwd: str | None = None) -> tuple[int, str]:
        return support.tool("load", argv, cwd or self.tmp, env, os.path.join(self.tmp, "load.stdout"))

    def assertHogsGone(self, out: str) -> None:
        pids = support.pids_line(out, "hogs:")
        self.assertEqual(len(pids), 2, out)  # the witness: the hogs ran
        self.assertEqual([p for p in pids if support.alive(p)], [], out)

    def logged(self) -> list[str]:
        with open(self.log, encoding="utf-8") as f:
            return f.read().splitlines()

    def has_logged(self) -> bool:
        """The fake wrote its line (the file exists from its open, before the write)."""
        return os.path.exists(self.log) and bool(self.logged())

    def running_fakes(self) -> list[str]:
        """The processes still running this test's fake go, found by its path: covers one stopped before it logged."""
        fake = os.path.join(self.tmp, "fakebin", "go")
        ps = subprocess.run(["ps", "-axww", "-o", "pid=,command="], capture_output=True, text=True, check=True)
        return [line.strip() for line in ps.stdout.splitlines() if fake in line]


class Fake(LoadToolTest):
    def test_a_passing_run_stops_the_hogs(self):
        code, out = self.load(["--hogs", "2", "--", "-count=2", "./..."], self.fake(event("pass", "TestOK") * 2))
        self.assertEqual(code, 0, out)
        self.assertIn("TestOK: 2/2 under load (hogs 2)", out)
        self.assertHogsGone(out)
        self.assertEqual(self.logged()[0].split(" ", 1)[1], "test -json -count=2 ./...")

    def test_pass_counts_are_parsed_per_top_level_test_and_a_failing_run_stops_the_hogs(self):
        code, out = self.load(["--hogs", "2", "--", "-count=3", "./..."], self.fake(three_runs_one_flaky(), 1))
        self.assertEqual(code, 1, out)
        self.assertIn("TestFlaky: 2/3 under load (hogs 2)", out)
        self.assertIn("TestOK: 3/3 under load (hogs 2)", out)
        self.assertNotIn("TestOK/sub", out)
        self.assertLess(out.index("TestFlaky:"), out.index("TestOK:"))  # sorted
        self.assertHogsGone(out)

    def test_a_run_killed_by_the_wall_clock_is_exit_2_and_stops_the_hogs(self):
        code, out = self.load(["--hogs", "2", "--wall", "2", "--", "./..."], self.fake("", hang=True))
        self.assertEqual(code, 2, out)
        self.assertIn("killed", out)
        self.assertHogsGone(out)
        self.assertEqual(self.running_fakes(), [], out)
        # on a loaded machine the wall clock may stop the fake before it logs (the next test): its pid, when logged
        if self.has_logged():
            self.assertFalse(support.alive(int(self.logged()[0].split()[0])), out)

    def test_a_go_stopped_by_the_wall_clock_before_it_logs_is_exit_2_and_leaves_no_go(self):
        code, out = self.load(["--hogs", "2", "--wall", "2", "--", "./..."], self.fake("", log=False))
        self.assertEqual(code, 2, out)
        self.assertIn("killed", out)
        self.assertHogsGone(out)
        self.assertEqual(self.running_fakes(), [], out)
        self.assertFalse(os.path.exists(self.log), out)  # the witness: stopped before its first line

    def test_a_test_the_binary_died_under_counts_as_failed_and_the_panic_is_shown(self):
        # A run action with no result is a failed run of that test, and a red run's tail
        # comes from the output events, where -json puts the binary's panic: the panic: and FAIL lines, the panic
        # line kept although 30 goroutine lines follow it. Go test's stderr is empty here, as under -json.
        code, out = self.load(["--hogs", "2", "--", "-count=1", "./..."], self.fake(died_in_a_test(), 1))
        self.assertEqual(code, 1, out)
        self.assertIn("TestOK: 1/1 under load (hogs 2)\n", out)
        self.assertIn("TestSlow: 0/1 under load (hogs 2)\n", out)
        self.assertIn("\n  panic: test timed out after 3s\n  FAIL\texample.com/l\t3.012s\nverdict: ", out)
        self.assertTrue(out.endswith("verdict: below N/N: TestSlow; go test exit 1\n"), out)
        self.assertNotIn("goroutine", out)
        self.assertHogsGone(out)

    def test_help_prints_the_usage_and_exits_0_before_any_go_command(self):
        code, out = self.load(["--help"], self.fake(""))
        self.assertEqual(code, 0, out)
        self.assertTrue(out.startswith("usage: gate/bench/load.py "), out)
        self.assertNotIn("error:", out)
        self.assertFalse(os.path.exists(self.log), "a go command ran")

    def test_no_test_ran_is_exit_2(self):
        code, out = self.load(["--hogs", "2", "--", "./..."], self.fake(event("pass")))
        self.assertEqual(code, 2, out)
        self.assertHogsGone(out)

    def with_a_hog_dead(self, stdout: str, exit_code: int, stderr: str = "") -> list[str]:
        """The lines load.py prints after its hogs line when go kills one of its two hogs and then ends so; load.py
        exits 2 naming that hog, its last line."""
        kill_one = (
            "import subprocess\n"
            f"with open({os.path.join(self.tmp, 'load.stdout')!r}, encoding='utf-8') as f:\n"
            "    hog = f.read().split()[-1]  # the last pid of the hogs line\n"
            "os.kill(int(hog), signal.SIGKILL)\n"
            "while not subprocess.run(['ps', '-o', 'stat=', '-p', hog], capture_output=True).stdout.startswith(b'Z'):\n"
            "    pass  # until it has exited; --wall bounds this\n"
            f"sys.stderr.write({stderr!r})\n"
        )
        env = self.fake(stdout, exit_code, first=kill_one)
        code, out = self.load(["--hogs", "2", "--wall", "60", "--", "-race", "./..."], env)
        self.assertEqual(code, 2, out)
        self.assertHogsGone(out)
        hogs, *lines, error = out.splitlines()
        said = f"1 of 2 hogs died before the block ended: pid {hogs.split()[-1]} (exit -9)"
        self.assertEqual(error, f"error: internal error: RuntimeError: {said}")
        return lines

    def test_a_red_run_that_lost_a_hog_still_says_why_it_is_red(self):
        failed = event("run", "TestRace") + event("output", "TestRace", "--- FAIL: TestRace (0.01s)\n")
        self.assertEqual(
            self.with_a_hog_dead(
                event("pass", "TestOK") + failed + event("fail", "TestRace"), 1, "WARNING: DATA RACE\n"
            ),
            [
                "TestOK: 1/1 under load (hogs 2)",
                "TestRace: 0/1 under load (hogs 2)",
                "  --- FAIL: TestRace (0.01s)",
                "  WARNING: DATA RACE",
            ],
        )

    def test_a_green_run_that_lost_a_hog_shows_its_counts_and_claims_no_verdict(self):
        self.assertEqual(self.with_a_hog_dead(event("pass", "TestOK"), 0), ["TestOK: 1/1 under load (hogs 2)"])

    def test_a_sigterm_leaves_no_hog_and_no_go(self):
        env = self.fake("", hang=True)
        script = os.path.join(support.REPO, "gate", "bench", "load.py")
        out_path = os.path.join(self.tmp, "load.stdout")
        with open(out_path, "wb") as out:
            proc = subprocess.Popen(
                [sys.executable, "-I", "-B", script, "--hogs", "2", "--", "./..."],
                cwd=self.tmp,
                env=env,
                stdin=subprocess.DEVNULL,
                stdout=out,
                stderr=out,
            )
        self.addCleanup(proc.wait)
        self.addCleanup(self.kill, proc)
        wait.until("the fake go to log its start", self.has_logged, cap_s=CAP_S)
        go_pid = int(self.logged()[0].split()[0])
        self.assertTrue(support.alive(go_pid))  # the witness
        self.assertNotEqual(self.running_fakes(), [])  # running_fakes sees a live fake
        proc.send_signal(signal.SIGTERM)
        self.assertEqual(proc.wait(timeout=CAP_S), 2)
        with open(out_path, encoding="utf-8") as f:
            text = f.read()
        self.assertHogsGone(text)
        self.assertFalse(support.alive(go_pid), text)

    @staticmethod
    def kill(proc: subprocess.Popen[bytes]) -> None:
        with contextlib.suppress(ProcessLookupError):
            proc.kill()


class Real(LoadToolTest):
    def setUp(self) -> None:
        super().setUp()
        self.module = os.path.join(self.tmp, "mod")
        support.write(self.module, {"go.mod": MODULE, "l.go": SOURCE, "l_test.go": TESTS})

    def test_count_5_is_5_of_5_under_load(self):
        code, out = self.load(["--hogs", "2", "--", "-count=5", "-run", "^TestOK$", "."], os.environ, self.module)
        self.assertEqual(code, 0, out)
        self.assertIn("TestOK: 5/5 under load (hogs 2)", out)
        self.assertHogsGone(out)

    def test_the_coverprofile_is_kept(self):
        profile = os.path.join(self.tmp, "cover.prof")
        argv = ["--hogs", "2", "--coverprofile", profile, "--", "-count=1", "-run", "^TestOK$", "."]
        code, out = self.load(argv, os.environ, self.module)
        self.assertEqual(code, 0, out)
        with open(profile, encoding="utf-8") as f:
            self.assertTrue(f.read().startswith("mode: "))
        self.assertIn(f"coverprofile: {profile}", out)


# TestOK passes; TestSlow outlives go test's -timeout, so the binary panics ("panic: test timed out after …") while
# TestSlow runs: the package fails, and the panic text reaches go test -json's stdout as output events.
TIMEOUT_TESTS = """\
package l

import (
\t"testing"
\t"time"
)

func TestOK(t *testing.T) {
\tif One() != 1 {
\t\tt.Fatal("One() != 1")
\t}
}

func TestSlow(t *testing.T) {
\ttime.Sleep(time.Minute)
}
"""


class DiedOutsideATest(LoadToolTest):
    """load.py's verdict on a test binary that dies outside a test's own result names the test that was running and
    the panic's line."""

    def setUp(self) -> None:
        super().setUp()
        self.module = os.path.join(self.tmp, "mod")
        support.write(self.module, {"go.mod": MODULE, "l.go": SOURCE, "l_test.go": TIMEOUT_TESTS})

    def test_a_binary_that_times_out_names_the_test_or_the_cause(self):
        # The verdict must say why the run is red: the test that was running (below N/N) and the panic's line, taken
        # from the output events, since go test's stderr is empty under -json.
        code, out = self.load(["--hogs", "1", "--", "-count=1", "-timeout=3s", "."], os.environ, self.module)
        self.assertEqual(code, 1, out)
        self.assertIn("TestSlow: 0/1 under load (hogs 1)\n", out)
        self.assertIn("\n  panic: test timed out after 3s\n", out)
        self.assertTrue(out.endswith("verdict: below N/N: TestSlow; go test exit 1\n"), out)


ONCE_TESTS = """\
package once

import (
\t"os"
\t"testing"
)

func TestOnce(t *testing.T) {
\tpath := os.Getenv("LOAD_ONCE_COUNTER")
\tdone, _ := os.ReadFile(path)
\tif err := os.WriteFile(path, append(done, 'x'), 0o644); err != nil {
\t\tt.Fatal(err)
\t}
\tif len(done)+1 == 3 {
\t\tt.Fatal("the planted 3rd run")
\t}
}
"""


def passes(test: str, n: int) -> str:
    return "".join(event("run", test) + event("pass", test) for _ in range(n))


class Timing(LoadToolTest):
    """load.py --timing: each listed go test under one hog set, its count from the timing list."""

    def timing_file(self, entries: list[tuple[str, str, int]], timeout_s: dict[str, int] | None = None) -> str:
        """A timing list of the (pkg, test, count) entries, each with its timeout_s from `timeout_s` (default 300)."""
        caps = timeout_s or {}
        path = os.path.join(self.tmp, "timing.json")
        go = [
            {"pkg": pkg, "test": test, "count": count, "timeout_s": caps.get(test, 300)} for pkg, test, count in entries
        ]
        with open(path, "w", encoding="utf-8") as f:
            json.dump({"schema": 1, "go": go, "py": []}, f)
        return path

    def fake_per_test(
        self,
        outputs: dict[str, str],
        *,
        hang: tuple[str, ...] = (),
        go_timeout: tuple[str, ...] = (),
        exit_code: int = 0,
        slow_start_s: float = 0,
        alarm_taken_by_a_thread: bool = False,
    ) -> dict[str, str]:
        """A fake go that logs its argv, then prints the -json text for the test its `-run ^<Test>$` names; a test in
        `hang` blocks until stopped; a test in `go_timeout` blocks until its -timeout, then panics as go test does.
        With slow_start_s it first spends that long starting, as a go on a loaded machine does. With
        alarm_taken_by_a_thread a thread of the fake takes its -timeout alarm, never its main thread."""
        panics = {
            test: event("run", test) + event("output", None, "panic: test timed out\n") + event("fail")
            for test in go_timeout
        }
        body = (
            (thread_taking_signal_code("SIGALRM") if alarm_taken_by_a_thread else "")
            + SIGNAL_HANDLER_WAIT_CODE
            + "import os, signal, sys, time\n"
            f"time.sleep({slow_start_s!r})\n"
            "args = sys.argv[1:]\n"
            "test = args[args.index('-run') + 1].strip('^$')\n"
            f"with open({self.log!r}, 'a', encoding='utf-8') as f:\n"
            "    f.write(str(os.getpid()) + ' ' + ' '.join(args) + '\\n')\n"
            f"sys.stdout.write({outputs!r}.get(test, ''))\n"
            "sys.stdout.flush()\n"
            f"if test in {panics!r}:\n"
            f"    out = {panics!r}[test]\n"
            "    signal.signal(signal.SIGALRM, lambda *_: (sys.stdout.write(out), sys.stdout.flush(), os._exit(1)))\n"
            "    signal.alarm(int(args[args.index('-timeout') + 1].rstrip('s')))\n"
            "    wait_for_signal_handlers()  # the alarm's handler ends it; pause() could sleep through the alarm\n"
            f"while test in {hang!r}:\n"
            "    signal.pause()\n"
            f"sys.exit({exit_code})\n"
        )
        return {**os.environ, "PATH": support.fake_go(self.tmp, body) + os.pathsep + os.environ["PATH"]}

    def failed(self, out: str) -> list[str]:
        return [line for line in out.splitlines() if line.startswith("failed: ")]

    def test_a_timing_list_runs_each_test_its_count_and_covers_it(self):
        path = self.timing_file([("p", "TestA", 3), ("p", "TestB", 2)])
        env = self.fake_per_test({"TestA": passes("TestA", 3), "TestB": passes("TestB", 2)})
        code, out = self.load(["--hogs", "0", "--timing", path], env)
        self.assertEqual(code, 0, out)
        self.assertIn("p TestA: 3/3 under load (hogs 0)\n", out)
        self.assertIn("p TestB: 2/2 under load (hogs 0)\n", out)
        self.assertIn("GATE_COVERED 1\n", out)  # the one timing list judged, as gate/timing.json's scope expects
        self.assertEqual(self.failed(out), [], out)
        first, second = self.logged()
        self.assertIn(" test -json -count=3 -run ^TestA$ -timeout ", first)
        self.assertTrue(first.endswith("s ./p"), first)
        self.assertIn(" test -json -count=2 -run ^TestB$ -timeout ", second)

    def test_a_listed_test_that_selects_nothing_is_red_naming_it(self):
        path = self.timing_file([("p", "TestA", 2), ("p", "TestGone", 2)])
        code, out = self.load(["--hogs", "0", "--timing", path], self.fake_per_test({"TestA": passes("TestA", 2)}))
        self.assertEqual(code, 1, out)
        self.assertIn("p TestA: 2/2 under load (hogs 0)\n", out)
        self.assertIn("GATE_COVERED 1\n", out)
        self.assertEqual(self.failed(out), ["failed: p TestGone: selects no test"], out)

    def test_a_test_failing_once_in_n_is_red_with_its_count(self):
        module = os.path.join(self.tmp, "mod")
        support.write(module, {"go.mod": MODULE, "once/once_test.go": ONCE_TESTS})
        counter = os.path.join(self.tmp, "once-counter")
        path = self.timing_file([("once", "TestOnce", 5)])
        code, out = self.load(["--hogs", "0", "--timing", path], {**os.environ, "LOAD_ONCE_COUNTER": counter}, module)
        self.assertEqual(code, 1, out)
        with open(counter, encoding="utf-8") as f:
            self.assertEqual(f.read(), "xxxxx", out)  # the witness: five runs reached the test
        self.assertIn("once TestOnce: 4/5 under load (hogs 0)\n", out)
        self.assertEqual(self.failed(out), ["failed: once TestOnce: 4/5 under load"], out)

    def test_a_test_that_panics_mid_count_is_red_ran_fewer(self):
        died = passes("TestA", 2) + event("run", "TestA") + event("output", None, "panic: boom\n") + event("fail")
        path = self.timing_file([("p", "TestA", 5)])
        code, out = self.load(["--hogs", "0", "--timing", path], self.fake_per_test({"TestA": died}, exit_code=1))
        self.assertEqual(code, 1, out)
        self.assertIn("p TestA: 2/3 under load (hogs 0)\n", out)
        self.assertIn("\n  panic: boom\n", out)
        self.assertEqual(self.failed(out), ["failed: p TestA: ran 3 times, fewer than its count 5"], out)

    def test_the_wall_clock_running_out_names_the_rest_not_run(self):
        path = self.timing_file([("p", "TestA", 1), ("p", "TestB", 1)])
        env = self.fake_per_test({"TestB": passes("TestB", 1)}, hang=("TestA",))
        code, out = self.load(["--hogs", "2", "--wall", "2", "--timing", path], env)
        self.assertEqual(code, 1, out)
        first, second = self.failed(out)
        self.assertRegex(first, r"^failed: p TestA: killed by the wall clock after [0-9.]+ s$")
        self.assertEqual(second, "failed: p TestB: not run: the wall clock ran out")
        self.assertIn("GATE_COVERED 0\n", out)
        self.assertHogsGone(out)
        self.assertEqual(self.running_fakes(), [], out)

    def test_a_hung_first_entry_spends_only_its_cap_and_the_next_still_runs(self):
        # Each fake go starts 3 s late, as one on a loaded machine does: the cap must decide whatever the machine's
        # speed, so nothing here bounds the time taken (testing.md rule 2); --wall 70 only breaks a hang (rule 1).
        path = self.timing_file([("p", "TestA", 1), ("p", "TestB", 1)], {"TestA": 2})
        env = self.fake_per_test({"TestB": passes("TestB", 1)}, go_timeout=("TestA",), slow_start_s=3)
        # --wall 70: the time left less the 60 s margin (10 s) is above TestA's cap, so the cap is what decides.
        code, out = self.load(["--hogs", "0", "--wall", "70", "--timing", path], env)
        self.assertEqual(code, 1, out)
        first = self.logged()[0]
        self.assertIn(" -run ^TestA$ -timeout 2s ", first)  # min(timeout_s 2, left - 60 = 10): the cap was passed
        # TestA's wall clock is the time left (min(70, 2 + 60 + 60)), and the fake ends at its own -timeout, so the
        # failure is go's own and never "killed by the wall clock" (which would also leave TestB not run).
        self.assertEqual(self.failed(out), ["failed: p TestA: 0/1 under load"], out)
        lines = out.splitlines()
        at = lines.index("p TestA: 0/1 under load (hogs 0)")
        self.assertEqual(lines[at + 2], "  panic: test timed out", out)  # go's own panic came first in TestA's tail
        self.assertIn("p TestB: 1/1 under load (hogs 0)\n", out)  # the witness: the entry after the hang ran
        self.assertEqual(self.running_fakes(), [], out)

    def test_a_go_timeout_alarm_a_thread_takes_still_panics(self):
        # The fake's -timeout panic is its SIGALRM handler's; a wait in pause() sleeps through an alarm the C-level
        # handler takes just before pause(), and the fake then hangs until the wall clock kills it. Forced, not left
        # to timing: a thread of the fake takes the alarm. --wall 70 as above: the 2 s cap decides, not the wall.
        path = self.timing_file([("p", "TestA", 1)], {"TestA": 2})
        env = self.fake_per_test({}, go_timeout=("TestA",), alarm_taken_by_a_thread=True)
        code, out = self.load(["--hogs", "0", "--wall", "70", "--timing", path], env)
        self.assertEqual(code, 1, out)
        self.assertIn(" -run ^TestA$ -timeout 2s ", self.logged()[0])
        self.assertEqual(self.failed(out), ["failed: p TestA: 0/1 under load"], out)
        lines = out.splitlines()
        at = lines.index("p TestA: 0/1 under load (hogs 0)")
        self.assertEqual(lines[at + 2], "  panic: test timed out", out)  # the witness: the alarm's handler ran
        self.assertEqual(self.running_fakes(), [], out)

    def test_each_entry_prints_its_wall(self):
        path = self.timing_file([("p", "TestA", 1), ("p", "TestB", 2)])
        env = self.fake_per_test({"TestA": passes("TestA", 1), "TestB": passes("TestB", 2)})
        code, out = self.load(["--hogs", "0", "--timing", path], env)
        self.assertEqual(code, 0, out)
        lines = out.splitlines()
        for name, count in (("p TestA", "1/1"), ("p TestB", "2/2")):
            at = lines.index(f"{name}: {count} under load (hogs 0)")
            self.assertRegex(lines[at + 1], rf"^{name}: wall [0-9]+\.[0-9] s$", out)

    def test_an_empty_go_list_judges_nothing_and_covers_zero(self):
        path = self.timing_file([])
        code, out = self.load(["--hogs", "0", "--timing", path], self.fake_per_test({}))
        self.assertEqual(code, 0, out)
        self.assertIn("hogs: 0", out)  # the witness: the timing mode ran
        self.assertIn("GATE_COVERED 0\n", out)
        self.assertEqual(self.failed(out), [], out)

    def test_timing_with_go_args_is_a_usage_error(self):
        path = self.timing_file([("p", "TestA", 1)])
        env = self.fake_per_test({"TestA": passes("TestA", 1)})
        for argv in (["--timing", path, "--", "./..."], ["--coverprofile", "c.prof", "--timing", path], []):
            with self.subTest(argv=argv):
                code, out = self.load(["--hogs", "0", *argv], env)
                self.assertEqual(code, 2, out)
                self.assertTrue(out.startswith("error: usage: "), out)
        self.assertFalse(os.path.exists(self.log))  # no go ran

    def test_a_refused_timing_list_is_exit_2_before_any_hog(self):
        path = self.timing_file([("p", "TestA", 0)])
        code, out = self.load(["--hogs", "2", "--timing", path], self.fake_per_test({}))
        self.assertEqual((code, out), (2, "error: timing.json: go entry 0: count must be a positive integer\n"))
        missing = os.path.join(self.tmp, "absent.json")
        code, out = self.load(["--hogs", "2", "--timing", missing], self.fake_per_test({}))
        self.assertEqual((code, out), (2, f"error: timing.json: cannot read {missing}: No such file or directory\n"))
        self.assertFalse(os.path.exists(self.log))  # no go ran


class LoadBudget(unittest.TestCase):
    """The real load row's --wall plus 120 s of headroom fits its timeout_s."""

    def test_the_load_rows_wall_and_its_headroom_fit_its_timeout_s(self):
        rows = [row for row in registry.load(os.path.join(support.REPO, "gate", "registry.json")) if row.id == "load"]
        self.assertEqual(len(rows), 1, "'load' not found in gate/registry.json")
        command = list(rows[0].command)
        self.assertIn("gate/bench/load.py", command)
        wall = float(command[command.index("--wall") + 1])
        self.assertLessEqual(wall + 120, rows[0].timeout_s, f"--wall {wall:g} + 120 s headroom > timeout_s")

    def test_the_load_rows_wall_is_at_least_3_x_its_slowest_ci_run(self):
        rows = [row for row in registry.load(os.path.join(support.REPO, "gate", "registry.json")) if row.id == "load"]
        self.assertEqual(len(rows), 1, "'load' not found in gate/registry.json")
        command = list(rows[0].command)
        wall = float(command[command.index("--wall") + 1])
        floor = 3 * SLOWEST_CI_LOAD_S
        self.assertGreaterEqual(wall, floor, f"--wall {wall:g} < 3 x the slowest CI run {SLOWEST_CI_LOAD_S:g} s")

    def test_each_timing_entry_cap_is_at_least_3_x_its_slowest_ci_run(self):
        entries = timing.load(os.path.join(support.REPO, "gate", "timing.json")).go
        self.assertTrue(entries, "gate/timing.json lists no go entry")  # the witness: the loop below has entries
        missing = sorted(f"{e.pkg} {e.test}" for e in entries if (e.pkg, e.test) not in SLOWEST_CI_ENTRY_S)
        self.assertEqual(
            missing, [], f"timing entries with no CI wall in SLOWEST_CI_ENTRY_S (measure, then add): {missing}"
        )
        for e in entries:
            wall = SLOWEST_CI_ENTRY_S[(e.pkg, e.test)]
            with self.subTest(pkg=e.pkg, test=e.test):
                self.assertGreaterEqual(
                    e.timeout_s, 3 * wall, f"{e.pkg} {e.test}: timeout_s {e.timeout_s} < 3 x its CI wall {wall:g} s"
                )


class HogRows(unittest.TestCase):
    """The rows that start CPU hogs run with nothing beside them, so a local --tier nightly cannot skew nets."""

    def test_the_rows_that_start_hogs_run_alone(self):
        rows = registry.load(os.path.join(support.REPO, "gate", "registry.json"))
        exclusive = {row.id: row.exclusive for row in rows if row.id in ("load", "stress")}
        self.assertEqual(exclusive, {"load": True, "stress": True})


if __name__ == "__main__":
    unittest.main()
