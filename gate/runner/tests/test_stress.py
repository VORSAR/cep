"""gate/runner/stress.py, the stress harness, and the stress row's time budget."""

import contextlib
import io
import json
import os
import signal
import subprocess
import sys
import unittest
from unittest import mock

from gate import term, wait
from gate.runner import registry, stress
from gate.runner.tests import support

PLANTS = "gate.runner.testdata.stressplant"
STRESS = os.path.join(support.GATE, "runner", "stress.py")
ONCE = f"{PLANTS}.plant_once.Once"
# The stress row's slowest recorded CI time, in seconds: its record's duration_ms in the dispatched nightlies
# 46222786584, 46229102774 and 46230451356 on e501a248 (111.6, 138.1 and 139.1 s), and the confirming nightly
# 46232497662 on 9e9fdf3c (150.9 s, the slowest). It has no wall flag of its own: its row watchdog (timeout_s) must be
# at least 3 x this (StressBudget).
SLOWEST_CI_STRESS_S = 150.9


class Harness(support.GateTest):
    def harness(self, *modules, runs=50):
        out_dir = os.path.join(self.root, "out")
        argv = [sys.executable, "-I", "-B", "-X", "utf8", STRESS, "--no-hogs", "--runs", str(runs), "--parallel", "4",
                "--out", out_dir, *modules]  # fmt: skip  # argv grouped by flag
        code, out, err = support.run_tool(argv, support.REPO)
        self.assertEqual(err, b"", err.decode(errors="replace"))
        counts = {}
        for line in out.decode().splitlines():
            parts = line.split()
            if len(parts) == 2 and "/" in parts[0]:
                counts[parts[1]] = int(parts[0].split("/")[0])
        return code, counts, out.decode(), out_dir

    def test_an_order_and_a_hash_dependent_test_score_below_50_of_50(self):
        # An order-dependent and a hash-dependent test, with a clean control beside them. Each planted test must also
        # pass sometimes, or it would prove the harness broken rather than the test flaky.
        code, counts, out, _ = self.harness(f"{PLANTS}.plant_order", f"{PLANTS}.plant_hash", f"{PLANTS}.plant_clean")
        order = counts[f"{PLANTS}.plant_order.Order.test_needs_first"]
        hash_passes = counts[f"{PLANTS}.plant_hash.Hash.test_even"]
        self.assertTrue(0 < order < 50, order)
        self.assertTrue(0 < hash_passes < 50, hash_passes)
        self.assertEqual(counts[f"{PLANTS}.plant_order.Order.test_first"], 50)
        self.assertEqual(counts[f"{PLANTS}.plant_clean.Clean.test_one"], 50)
        self.assertEqual(counts[f"{PLANTS}.plant_clean.Clean.test_two"], 50)
        self.assertEqual(code, 1, out)
        self.assertEqual(out.splitlines()[-1], "stress: 5 tests, 2 below 50/50")

    def test_a_test_below_the_line_shows_why(self):
        # A count alone cannot be fixed at its root: each failing test's first failure is printed, and every
        # traceback is kept in the run's file.
        _, _, out, out_dir = self.harness(f"{PLANTS}.plant_order", runs=4)
        test = f"{PLANTS}.plant_order.Order.test_needs_first"
        lines = [line for line in out.splitlines() if line.startswith(f"why {test}: run ")]
        self.assertEqual(len(lines), 1, out)
        self.assertIn("AssertionError: [] is not true", lines[0])
        seed = int(lines[0].split(": run ")[1].split(":")[0])
        with open(os.path.join(out_dir, f"run-{seed}.json"), "rb") as f:
            self.assertIn("Traceback", json.loads(f.read())["failures"][test])

    def test_a_clean_module_exits_0(self):
        code, counts, out, _ = self.harness(f"{PLANTS}.plant_clean", runs=3)
        self.assertEqual(code, 0, out)
        self.assertEqual(sorted(counts.values()), [3, 3])
        self.assertEqual(out.splitlines()[-1], "stress: 2 tests, 0 below 3/3")

    def test_each_run_prints_its_seed(self):
        _, _, out, _ = self.harness(f"{PLANTS}.plant_clean", runs=2)
        self.assertIn("run 0: seed 0", out)
        self.assertIn("run 1: seed 1", out)

    def test_a_leak_a_skip_and_an_expected_failure_are_not_passes(self):
        _, counts, _, _ = self.harness(f"{PLANTS}.plant_vacuous", runs=2)
        self.assertEqual(sorted(counts.values()), [0, 0, 0])

    def test_a_run_that_dies_is_reported_and_fails(self):
        code, _, out, _ = self.harness(f"{PLANTS}.plant_crash", f"{PLANTS}.plant_clean", runs=2)
        self.assertEqual(code, 1, out)
        self.assertIn("run 0: died", out)

    def test_zero_tests_is_a_failure(self):
        code, _, out, _ = self.harness("gate.runner.testdata.stressplant", runs=2)
        self.assertEqual(code, 1, out)
        self.assertIn("zero is a failure", out)


class Timing(support.GateTest):
    def timing(self, py, *extra, env=None):
        path = os.path.join(self.root, "timing.json")
        with open(path, "w", encoding="utf-8") as f:
            json.dump({"schema": 1, "go": [], "py": [{"id": i, "runs": r} for i, r in py]}, f)
        argv = [sys.executable, "-I", "-B", "-X", "utf8", STRESS, "--no-hogs", "--out",
                os.path.join(self.root, "out"), "--timing", path, *extra]  # fmt: skip  # argv grouped by flag
        code, out, err = support.run_tool(argv, support.REPO, env)
        return code, out.decode(), err.decode(errors="replace")

    def test_a_timing_list_runs_each_id_its_runs_and_covers_it(self):
        clean, first = f"{PLANTS}.plant_clean", f"{PLANTS}.plant_order.Order.test_first"
        code, out, err = self.timing([(clean, 3), (first, 2)])
        self.assertEqual((code, err), (0, ""), out)
        self.assertIn(f"3/3 {clean}.Clean.test_one", out)
        self.assertIn(f"3/3 {clean}.Clean.test_two", out)
        self.assertIn(f"2/2 {first}", out)
        self.assertEqual(out.splitlines()[-1], "GATE_COVERED 1")  # the one timing list judged

    def test_a_listed_id_that_selects_nothing_is_red_naming_it(self):
        # unittest's loader turns the missing id into a failing _FailedTest, which matches no listed id.
        clean, missing = f"{PLANTS}.plant_clean", f"{PLANTS}.plant_missing"
        code, out, err = self.timing([(clean, 2), (missing, 2)])
        self.assertEqual((code, err), (1, ""), out)
        self.assertIn("unittest.loader._FailedTest.plant_missing", out)
        self.assertIn(f"2/2 {clean}.Clean.test_one", out)
        self.assertIn("GATE_COVERED 1", out)
        failed = [line for line in out.splitlines() if line.startswith("failed: ")]
        self.assertEqual(failed, [f"failed: {missing}: selects no test"])

    def test_a_test_failing_once_in_n_is_red_with_its_count(self):
        env = support.base_env()
        env["TMPDIR"] = self.root
        code, out, err = self.timing([(ONCE, 5)], env=env)
        self.assertEqual((code, err), (1, ""), out)
        with open(os.path.join(self.root, "once-counter"), encoding="utf-8") as f:
            self.assertEqual(f.read(), "xxxxx")  # the witness: five runs reached the test
        test = f"{ONCE}.test_third_run_fails"
        self.assertIn(f"why {test}: run 2: AssertionError: 3 == 3 : the planted 3rd run", out)
        self.assertIn("GATE_COVERED 1", out)
        self.assertEqual([line for line in out.splitlines() if line.startswith("failed: ")], [f"failed: {test}: 4/5"])

    def test_a_listed_test_that_skips_is_red_naming_it_skipped(self):
        test = f"{PLANTS}.plant_skip.Skip.test_skips"
        code, out, err = self.timing([(test, 2)])
        self.assertEqual((code, err), (1, ""), out)
        self.assertIn(f"0/2 {test}", out)  # the witness: both runs reached the test and saw it skip
        self.assertIn("GATE_COVERED 1", out)
        failed = [line for line in out.splitlines() if line.startswith("failed: ")]
        self.assertEqual(failed, [f"failed: {test}: skipped in 2 of 2 runs"])

    def test_an_empty_py_list_judges_nothing_and_covers_zero(self):
        code, out, err = self.timing([])
        self.assertEqual((code, err), (0, ""), out)
        self.assertEqual(out.splitlines()[-1], "GATE_COVERED 0")
        self.assertEqual([line for line in out.splitlines() if line.startswith("failed: ")], [], out)

    def test_timing_and_modules_together_are_a_usage_error(self):
        code, out, err = self.timing([(f"{PLANTS}.plant_clean", 1)], f"{PLANTS}.plant_clean")
        self.assertEqual((code, out), (2, ""), err)
        self.assertIn("usage:", err)

    def test_neither_timing_nor_modules_is_a_usage_error(self):
        code, out, err = support.run_tool([sys.executable, "-I", "-B", "-X", "utf8", STRESS, "--no-hogs"], support.REPO)
        self.assertEqual((code, out), (2, b""), err)
        self.assertIn(b"usage:", err)

    def test_a_refused_timing_list_is_exit_2_naming_it(self):
        code, out, err = self.timing([(f"{PLANTS}.plant_clean", 0)])
        self.assertEqual((code, err), (2, ""), out)
        self.assertEqual(out, "error: timing.json: py entry 0: runs must be a positive integer\n")

    def test_a_missing_timing_file_is_exit_2_naming_it(self):
        missing = os.path.join(self.root, "absent.json")
        argv = [sys.executable, "-I", "-B", "-X", "utf8", STRESS, "--no-hogs", "--out", os.path.join(self.root, "out"),
                "--timing", missing]  # fmt: skip  # argv grouped by flag
        code, out, err = support.run_tool(argv, support.REPO)
        self.assertEqual((code, err), (2, b""), out)
        self.assertEqual(out.decode(), f"error: timing.json: cannot read {missing}: No such file or directory\n")


class Child(support.GateTest):
    def child(self, seed, *modules):
        out = os.path.join(self.root, f"out-{seed}-{self.counter}.json")
        self.counter += 1
        env = stress.scrubbed(support.base_env(), seed)
        argv = [*stress.child_argv(sys.executable, STRESS), str(seed), out, support.REPO, *modules]
        with open(os.devnull, "wb") as null:
            subprocess.run(argv, env=env, cwd=self.root, stdin=subprocess.DEVNULL, stdout=null, stderr=null, check=True)
        with open(out, "rb") as f:
            return json.loads(f.read())

    def test_the_same_seed_gives_the_same_hash(self):
        # Under -I the seed is ignored and this differs.
        module = f"{PLANTS}.plant_clean"
        self.assertEqual(self.child(7, module)["hash_probe"], self.child(7, module)["hash_probe"])

    def test_different_seeds_give_different_hashes(self):
        module = f"{PLANTS}.plant_clean"
        self.assertGreater(len({self.child(seed, module)["hash_probe"] for seed in range(4)}), 1)

    def test_the_child_runs_with_the_pinned_interpreter_flags(self):
        flags = self.child(0, f"{PLANTS}.plant_clean")["flags"]
        self.assertEqual(flags, {"isolated": 0, "ignore_environment": 0, "no_user_site": 1, "safe_path": True,
                                 "dont_write_bytecode": 1, "dev_mode": True,
                                 "warn_error": True})  # fmt: skip  # a dict as a table

    def test_the_shuffle_is_seeded_and_crosses_modules(self):
        modules = (f"{PLANTS}.plant_clean", f"{PLANTS}.plant_order")
        orders = {seed: self.child(seed, *modules)["order"] for seed in range(8)}
        self.assertEqual(orders[0], self.child(0, *modules)["order"])
        self.assertGreater(len({tuple(o) for o in orders.values()}), 1)
        names = sorted(orders[0])
        self.assertEqual(sorted(orders[1]), names)

        def crossings(order):
            kinds = [name.split(".")[4] for name in order]
            return sum(1 for a, b in zip(kinds, kinds[1:], strict=False) if a != b)

        self.assertGreater(max(crossings(o) for o in orders.values()), 1)


class StopRequested(support.GateTest):
    def test_a_run_dequeued_after_the_stop_does_not_start(self):
        # A worker can take the next run before the stop's shutdown cancels it (seen under T4's load):
        # a run that starts after the stop returns at once, running nothing.
        stress.stop_requested.set()
        self.addCleanup(stress.stop_requested.clear)
        out_dir = os.path.join(self.root, "out")
        os.mkdir(out_dir)
        self.assertIsNone(stress._one_run(0, STRESS, support.REPO, [PLANTS], out_dir))
        self.assertEqual(os.listdir(out_dir), [])


class Environment(support.GateTest):
    def test_scrubbed_keeps_only_the_allow_list_and_sets_the_seed(self):
        base = {"PATH": "/p", "HOME": "/h", "PYTHONPATH": "/evil", "PYTHONHOME": "/evil", "GOFLAGS": "-x", "X": "1",
                "VORSAR_CEP_TOOLS_CACHE": "/c", "GOCACHE": "/g"}  # fmt: skip  # a dict as a table
        self.assertEqual(stress.scrubbed(base, 7), {"PATH": "/p", "HOME": "/h", "VORSAR_CEP_TOOLS_CACHE": "/c",
                                                    "GOCACHE": "/g",
                                                    "PYTHONHASHSEED": "7"})  # fmt: skip  # a dict as a table

    def test_the_child_argv_is_pinned_and_never_isolated(self):
        argv = stress.child_argv("py", "s.py")
        self.assertEqual(argv, ["py", "-s", "-B", "-P", "-X", "dev", "-W", "error", "s.py", "--child"])


class ReaderGone(io.StringIO):
    """A stdout whose reader has closed its end of the pipe."""

    def write(self, text: str) -> int:
        raise BrokenPipeError(32, "Broken pipe")


class Hogs(support.GateTest):
    def test_hogs_run_inside_the_block_and_are_gone_after_it(self):
        with stress.hogs(2, sys.executable) as procs:
            self.assertEqual(len(procs), 2)
            self.assertEqual([p.poll() for p in procs], [None, None])
        self.assertEqual([p.returncode for p in procs], [-9, -9])

    def is_zombie(self, pid: int) -> bool:
        """Whether ps lists the process as exited and not reaped, asked without reaping it."""
        _, out, _ = support.run_tool(["ps", "-o", "stat=", "-p", str(pid)], self.root)
        return out.strip().startswith(b"Z")

    def with_the_middle_hog_dead(
        self, *, reaped: bool, raising: Exception | None = None, stdout: io.StringIO | None = None
    ):
        """(the error out of a block of three hogs whose second died inside it, that hog's pid, each hog's exit status
        as the block left it, what was printed). The dead hog is a zombie, or already reaped; raising ends the block.
        Its pid, which may be another process's once it is reaped, gets no signal; the two others get theirs."""
        procs: list[subprocess.Popen[bytes]] = []
        error: Exception | None = None
        out = stdout or io.StringIO()
        with (
            contextlib.redirect_stdout(out),
            mock.patch.object(stress.os, "killpg", wraps=os.killpg) as killpg,
        ):
            try:
                with stress.hogs(3, sys.executable) as procs:
                    for p in procs:
                        self.addCleanup(p.wait)
                        self.addCleanup(p.kill)  # a hog the block leaves running ends with the test
                    procs[1].kill()
                    wait.until("the killed hog to be a zombie", lambda: self.is_zombie(procs[1].pid), cap_s=60)
                    if reaped:
                        procs[1].wait()
                    if raising is not None:
                        raise raising
            except (OSError, RuntimeError, ValueError) as e:
                error = e
        signalled = [call.args[0] for call in killpg.call_args_list]
        self.assertEqual(signalled, [procs[0].pid, procs[2].pid], f"the dead hog is pid {procs[1].pid}")
        return error, procs[1].pid, [p.returncode for p in procs], "" if out.closed else out.getvalue()

    def test_a_hog_that_died_early_fails_the_block_once_every_hog_is_gone(self):
        for reaped in (False, True):  # killpg's answers for it: EPERM on macOS for a zombie, ESRCH once reaped
            with self.subTest(reaped=reaped):
                error, pid, exits, printed = self.with_the_middle_hog_dead(reaped=reaped)
                self.assertEqual(exits, [-9, -9, -9], f"a hog outlived the block: {error!r}")
                self.assertIsInstance(error, RuntimeError)
                self.assertEqual(str(error), f"1 of 3 hogs died before the block ended: pid {pid} (exit -9)")
                self.assertEqual(printed, "")

    def test_the_blocks_own_error_wins_over_a_hog_that_died_early(self):
        for reaped in (False, True):
            with self.subTest(reaped=reaped):
                own = ValueError("the block's own")
                error, pid, exits, printed = self.with_the_middle_hog_dead(reaped=reaped, raising=own)
                self.assertIs(error, own)
                self.assertEqual(exits, [-9, -9, -9], "a hog outlived the block")
                self.assertEqual(printed, f"error: 1 of 3 hogs died before the block ended: pid {pid} (exit -9)\n")

    def test_a_stdout_that_cannot_be_written_hides_no_error_of_the_block(self):
        closed = io.StringIO()
        closed.close()
        for stdout in (ReaderGone(), closed):
            with self.subTest(stdout=type(stdout).__name__):
                own = ValueError("the block's own")
                error, _, exits, _ = self.with_the_middle_hog_dead(reaped=False, raising=own, stdout=stdout)
                self.assertIs(error, own)
                self.assertEqual(exits, [-9, -9, -9], "a hog outlived the block")

    def exits_when_the_middle_kill_answers(self, answer: OSError) -> list[int | None]:
        """Each hog's exit status after a block of three healthy hogs, killpg killing the second and raising answer."""
        real, procs = os.killpg, []

        def killpg(pgid: int, sig: int) -> None:
            real(pgid, sig)
            if pgid == procs[1].pid:
                raise answer

        with mock.patch.object(stress.os, "killpg", killpg), stress.hogs(3, sys.executable) as started:
            procs += started
            for p in procs:
                self.addCleanup(p.wait)
                self.addCleanup(p.kill)
        return [p.returncode for p in procs]

    def test_a_hog_that_exits_as_it_is_killed_fails_nothing_and_stops_no_other_kill(self):
        # It ended between the last look at it and its kill, after the block: the block had its whole load.
        for answer in (ProcessLookupError(), PermissionError()):
            with self.subTest(answer=type(answer).__name__):
                self.assertEqual(self.exits_when_the_middle_kill_answers(answer), [-9, -9, -9])

    def test_any_other_error_of_a_kill_is_loud(self):
        with self.assertRaisesRegex(OSError, "Invalid argument"):
            self.exits_when_the_middle_kill_answers(OSError(22, "Invalid argument"))

    def stopped_in_the_cleanup(
        self, stop: signal.Signals, *, at: str, raising: Exception | None
    ) -> BaseException | None:
        """What a block of three hogs raised when stop arrived in its cleanup: as the signals are being held, or after
        the first kill. Every hog must be gone and reaped, and the caller's signal mask back."""
        mask = signal.pthread_sigmask(signal.SIG_BLOCK, ())
        self.addCleanup(signal.pthread_sigmask, signal.SIG_SETMASK, mask)
        self.addCleanup(signal.signal, signal.SIGTERM, signal.getsignal(signal.SIGTERM))
        term.install()
        # a program started with SIGINT ignored, as a shell's background job is, has no handler of its own
        self.addCleanup(signal.signal, signal.SIGINT, signal.signal(signal.SIGINT, signal.default_int_handler))
        real, sent = {"killpg": os.killpg, "pthread_sigmask": signal.pthread_sigmask}[at], []

        def with_the_stop(*args):
            if sent or args[1:] == ((),):  # sent once, and not by the call that only reads the mask
                return real(*args)
            sent.append(stop)
            if at == "pthread_sigmask":
                signal.raise_signal(stop)
            answer = real(*args)
            if at == "killpg":
                signal.raise_signal(stop)
            return answer

        wrapped = (
            mock.patch.object(stress.os, "killpg", with_the_stop)
            if at == "killpg"
            else mock.patch.object(stress.signal, "pthread_sigmask", with_the_stop)
        )
        procs: list[subprocess.Popen[bytes]] = []
        error: BaseException | None = None
        try:
            with wrapped, stress.hogs(3, sys.executable) as procs:
                for p in procs:
                    self.addCleanup(p.wait)
                    self.addCleanup(p.kill)
                if raising is not None:
                    raise raising
        except (term.Terminated, KeyboardInterrupt, ValueError) as e:
            error = e
        self.assertEqual(sent, [stop], "the stop was never sent")
        self.assertEqual([p.returncode for p in procs], [-9, -9, -9], "a hog outlived the block")
        self.assertEqual(signal.pthread_sigmask(signal.SIG_BLOCK, ()), mask)
        return error

    def test_a_stop_in_the_cleanup_is_raised_once_every_hog_is_gone(self):
        for stop, want in ((signal.SIGTERM, term.Terminated), (signal.SIGINT, KeyboardInterrupt)):
            for at in ("killpg", "pthread_sigmask"):
                for raising in (None, ValueError("the block's own")):
                    with self.subTest(stop=stop.name, at=at, raising=raising):
                        error = self.stopped_in_the_cleanup(stop, at=at, raising=raising)
                        self.assertIsInstance(error, want)
                        self.assertIs(error.__context__, raising)  # the block's own error is not lost

    def test_the_default_is_twice_the_cores_or_2_when_unknown(self):
        self.assertEqual(stress.hog_count(lambda: 6), 12)
        self.assertEqual(stress.hog_count(lambda: None), 2)


class StressBudget(unittest.TestCase):
    def test_the_stress_rows_timeout_s_is_at_least_3_x_its_slowest_ci_run(self):
        rows = [row for row in registry.load(os.path.join(support.REPO, "gate", "registry.json")) if row.id == "stress"]
        self.assertEqual(len(rows), 1, "'stress' not found in gate/registry.json")
        timeout_s = rows[0].timeout_s
        floor = 3 * SLOWEST_CI_STRESS_S
        why = f"timeout_s {timeout_s:g} < 3 x the slowest CI run {SLOWEST_CI_STRESS_S:g} s"
        self.assertGreaterEqual(timeout_s, floor, why)
