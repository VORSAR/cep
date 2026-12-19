"""A stopped gate program stops what it started in sessions of its own.

Each case runs a real program in its own process that starts a child in a new session, holds it, and is then sent
SIGTERM alone, as the runner's watchdog would send it. The child holds a witness FIFO open, so its end shows as
end-of-file; it writes its pid first, so a child that outlived the stop is killed here whatever the verdict.
"""

import contextlib
import os
import signal
import subprocess
import sys

from gate import wait
from gate.runner.tests import support

CAP_S = 20  # a stopped child is gone within milliseconds
DRIVER = "gate.runner.tests.support_stop_children.StoppedDriver"


class StopTest(support.GateTest):
    def setUp(self):
        super().setUp()
        self.pidfile = os.path.join(self.root, "child.pid")
        self.addCleanup(self.kill_child)

    def program(self, body: str) -> subprocess.Popen[bytes]:
        """Start `body` (with REPO and ROOT defined) in its own process."""
        head = f"import os, signal, sys\nREPO, ROOT = {support.REPO!r}, {self.root!r}\nsys.path.insert(0, REPO)\n"
        path = os.path.join(self.root, "program.py")
        with open(path, "w", encoding="utf-8") as f:
            f.write(head + body)
        return self.start([sys.executable, "-I", "-B", path], support.base_env())

    def driver(self, name: str, child: str) -> subprocess.Popen[bytes]:
        """Start the stopped driver `name` of support_stop_children.py in its own process, its child running `child`."""
        with open(os.path.join(self.root, "child.py"), "w", encoding="utf-8") as f:
            f.write(child)
        env = {**support.base_env(), "PYTHONPATH": support.REPO, "STOP_CHILDREN_ROOT": self.root}
        return self.start([sys.executable, "-P", "-B", "-m", "unittest", f"{DRIVER}.{name}"], env)

    def start(self, argv: list[str], env: dict[str, str]) -> subprocess.Popen[bytes]:
        with open(os.path.join(self.root, "program.out"), "wb") as out:
            proc = subprocess.Popen(
                argv, cwd=self.root, env=env, stdin=subprocess.DEVNULL, stdout=out, stderr=subprocess.STDOUT
            )
        self.addCleanup(proc.wait)
        self.addCleanup(proc.kill)
        return proc

    def output(self) -> str:
        with open(os.path.join(self.root, "program.out"), "rb") as f:
            return f.read().decode("utf-8", errors="replace")

    def exit_code(self, proc: subprocess.Popen[bytes]) -> int:
        """The program's exit code; a program still running at the cap is killed and its output is the failure."""
        try:
            return proc.wait(timeout=wait.DEFAULT_CAP_S)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait()
            self.fail(f"the program did not exit within {wait.DEFAULT_CAP_S}s; its output:\n{self.output()}")

    def child(self, witness: str, on_term: str = "pass") -> str:
        """A child's code: write the pid, hold the witness, wait for ever; on TERM run `on_term`, then exit.

        It waits on the signal wakeup pipe (support.SIGNAL_HANDLER_WAIT_CODE), never in pause(): pause() returns only
        when a signal is delivered during it, so a TERM handled at the C level just before it (or by another thread)
        leaves it asleep with the handler never run.
        """
        return support.SIGNAL_HANDLER_WAIT_CODE + (
            "import os, signal\n"
            f"def stop(s, f):\n    {on_term}\n    os._exit(0)\n"
            "signal.signal(signal.SIGTERM, stop)\n"
            f"open({self.pidfile!r}, 'w').write(str(os.getpid()))\n"
            f"os.write(os.open({witness!r}, os.O_WRONLY), b's')\n"
            "wait_for_signal_handlers()\n"
        )

    def kill_child(self) -> None:
        """The cleanup: a child the test did not prove gone is killed. A proven-gone child's pidfile is removed, so a
        pid that may already be another process's is never signalled."""
        with contextlib.suppress(FileNotFoundError, ValueError), open(self.pidfile, encoding="ascii") as f:
            pid = int(f.read())
            with contextlib.suppress(ProcessLookupError):
                os.kill(pid, signal.SIGKILL)

    def proven_gone(self) -> None:
        """The child is gone, so its pid may be reused at once: the cleanup must not signal it."""
        os.unlink(self.pidfile)

    def assertGone(self, w: support.Witness) -> None:
        def at_eof() -> bool:
            try:
                return os.read(w.fd, 64) == b""
            except BlockingIOError:
                return False

        try:
            wait.until("the stopped program's child to be gone", at_eof, cap_s=CAP_S)
        except wait.WaitTimeout:
            self.fail(f"the child started in its own session is still running {CAP_S}s after its parent was stopped")
        self.proven_gone()


class Child(StopTest):
    def test_a_term_handled_outside_its_wait_still_runs_its_term_action(self):
        # A TERM whose C-level handling lands after the child's
        # last check for pending handlers and before its wait begins leaves a wait for a delivery (pause()) asleep,
        # its handler never run, so run_process's KILL lands after the grace. Forced here, not left to timing: a
        # thread of the child takes every TERM, so the main thread's wait never sees one delivered.
        w = self.witness("start")
        termed = os.path.join(self.root, "termed")
        path = os.path.join(self.root, "child.py")
        with open(path, "w", encoding="utf-8") as f:
            f.write(
                support.thread_taking_signal_code("SIGTERM")
                + self.child(w.path, on_term=f"open({termed!r}, 'w').close()")
            )
        with open(os.path.join(self.root, "child.out"), "wb") as out:
            proc = subprocess.Popen(
                [sys.executable, "-I", "-B", path],
                cwd=self.root,
                env=support.base_env(),
                stdin=subprocess.DEVNULL,
                stdout=out,
                stderr=subprocess.STDOUT,
            )
        self.addCleanup(proc.wait)
        self.addCleanup(proc.kill)
        w.started(1)
        proc.send_signal(signal.SIGTERM)
        try:
            wait.until("the child to run its TERM action", lambda: os.path.exists(termed), cap_s=CAP_S)
        except wait.WaitTimeout:
            self.fail(f"the child's TERM action never ran {CAP_S}s after the TERM: its wait missed the handler")
        self.assertGone(w)


class DriverRunProcess(StopTest):
    def test_a_stop_while_the_child_starts_still_stops_it(self):
        # A window seen under load: the stop arrives after the child exists and before run_process holds it. Forced
        # here: popen waits, after the spawn, until the program's own TERM handler has run.
        w = self.witness("start")
        termed = os.path.join(self.root, "termed")
        spawned = os.path.join(self.root, "spawned")
        child = self.child(w.path, on_term=f"open({termed!r}, 'w').close()")
        proc = self.driver("test_is_stopped_inside_its_popen", child)
        w.started(1)
        wait.until("the program to be inside its popen", lambda: os.path.exists(spawned), cap_s=CAP_S)
        proc.send_signal(signal.SIGTERM)
        self.assertNotEqual(self.exit_code(proc), 0)
        self.assertGone(w)
        self.assertTrue(os.path.exists(termed), "the child was killed without the TERM that lets it clean up")

    def test_a_stopped_driver_passes_the_term_to_its_nested_gate_before_any_kill(self):
        # A nested gate stops its own rows, each in a session of its own, only if it is told: TERM first, then KILL.
        w = self.witness("start")
        termed = os.path.join(self.root, "termed")
        child = self.child(w.path, on_term=f"open({termed!r}, 'w').close()")
        proc = self.driver("test_waits_for_its_child", child)
        w.started(1)
        proc.send_signal(signal.SIGTERM)
        self.assertNotEqual(self.exit_code(proc), 0)
        self.assertGone(w)
        self.assertTrue(os.path.exists(termed), "the nested group was killed without the TERM that lets it clean up")

    def test_a_driver_whose_term_is_handled_outside_its_wait_still_passes_it_on(self):
        # CPython runs a Python handler only when the main thread next checks for one: a TERM handled at the C level
        # just before run_process's wait, one long poll of up to cap_s, left the driver asleep until its nested gate
        # ended, so the runner's KILL came first and the nested gate, in a session of its own, ran on.
        # Forced here, not left to timing: a thread of the driver takes every TERM, so its main thread's wait never
        # sees one delivered. The child unblocks TERM first: it inherits the blocked mask of the thread that forks it.
        w = self.witness("start")
        termed = os.path.join(self.root, "termed")
        unblock = "import signal\nsignal.pthread_sigmask(signal.SIG_UNBLOCK, {signal.SIGTERM})\n"
        child = unblock + self.child(w.path, on_term=f"open({termed!r}, 'w').close()")
        proc = self.driver("test_waits_while_a_thread_takes_every_term", child)
        w.started(1)
        proc.send_signal(signal.SIGTERM)
        try:
            wait.until("the driver to pass the TERM on to its child", lambda: os.path.exists(termed), cap_s=CAP_S)
        except wait.WaitTimeout:
            self.fail(f"the driver had not passed the TERM on {CAP_S}s after its stop: its wait slept through it")
        self.assertNotEqual(self.exit_code(proc), 0)
        self.assertGone(w)


class RowModules(StopTest):
    def test_a_row_whose_term_is_handled_outside_its_wait_starts_no_further_module(self):
        # run_modules waits for its pool's modules in the main thread. Asleep there with its stop pending, a row went on
        # starting modules the runner's TERM never reached, so its KILL cut them short with no cleanup: a proofs
        # driver's nested gate, in a session of its own, ran on. Forced here: a thread of the row takes every TERM.
        w = self.witness("start")
        got, started = os.path.join(self.root, "got"), os.path.join(self.root, "started")
        stand_in = self.script(
            "python",
            os.path.join(self.root, "bin"),
            "import os, signal, sys\n"
            "signal.pthread_sigmask(signal.SIG_UNBLOCK, {signal.SIGTERM})\n"
            f"open({started!r}, 'a').write(sys.argv[-2] + '\\n')\n"
            "if sys.argv[-2].endswith('first'):\n"
            f"    open({self.pidfile!r}, 'w').write(str(os.getpid()))\n"
            f"    os.write(os.open({w.path!r}, os.O_WRONLY), b's')\n"
            "    os.read(os.pipe()[0], 1)  # held until the test kills it\n",
        )
        proc = self.program(
            "import threading\n"
            "from gate import term\n"
            "from gate.runner import rows\n"
            f"term.install(lambda: open({got!r}, 'w').close())\n"
            "hold, _ = os.pipe()\n"
            "threading.Thread(target=os.read, args=(hold, 1), daemon=True).start()  # TERM unblocked here only\n"
            "signal.pthread_sigmask(signal.SIG_BLOCK, {signal.SIGTERM})\n"
            "os.environ['VORSAR_CEP_WORKERS'] = '1'\n"
            f"rows.run_modules({stand_in!r}, ['gate/x/tests/test_first.py', 'gate/x/tests/test_second.py'], ROOT)\n"
        )
        w.started(1)
        proc.send_signal(signal.SIGTERM)
        try:
            wait.until("the row to act on its stop", lambda: os.path.exists(got), cap_s=CAP_S)
        except wait.WaitTimeout:
            self.fail(f"the row had not acted on its stop {CAP_S}s after it: its wait slept through it")
        self.kill_child()  # the module in progress ends; the stop must keep the second from starting
        self.assertNotEqual(self.exit_code(proc), 0)
        self.assertGone(w)
        with open(started, encoding="utf-8") as f:
            self.assertEqual(f.read(), "gate.x.tests.test_first\n", self.output())

    def test_a_module_that_ends_while_the_row_handles_its_stop_lets_no_queued_module_start(self):
        # The row's stop handler runs in its main thread, and a module can end while it runs: the module ending at the
        # same TERM, or ended by whoever watched the stop. Its pool worker, if a module were queued for it, started
        # that module before the main thread reached the pool's shutdown, so the module ran with no TERM to stop it.
        # Forced here, not left to timing: the handler itself ends the first module and returns only once the pool's
        # one worker has finished it and found its queue empty (it starts any queued module before that).
        w = self.witness("start")
        started = os.path.join(self.root, "started")
        stand_in = self.script(
            "python",
            os.path.join(self.root, "bin"),
            "import os, sys\n"
            f"open({started!r}, 'a').write(sys.argv[-2] + '\\n')\n"
            "if sys.argv[-2].endswith('first'):\n"
            f"    open({self.pidfile!r}, 'w').write(str(os.getpid()))\n"
            f"    os.write(os.open({w.path!r}, os.O_WRONLY), b's')\n"
            "    os.read(os.pipe()[0], 1)  # held until the row's stop handler kills it\n",
        )
        proc = self.program(
            "import concurrent.futures\n"
            "from gate import term, wait\n"
            "from gate.runner import rows\n"
            "pools = []\n"
            "class Pool(concurrent.futures.ThreadPoolExecutor):\n"
            "    def __init__(self, *args, **kwargs):\n"
            "        super().__init__(*args, **kwargs)\n"
            "        pools.append(self)\n"
            "concurrent.futures.ThreadPoolExecutor = Pool\n"
            "def on_term():\n"
            f"    os.kill(int(open({self.pidfile!r}).read()), signal.SIGKILL)\n"
            "    idle = lambda: pools[0]._idle_semaphore.acquire(timeout=0)  # released when its queue is found empty\n"
            f"    wait.until('the worker to end the first module and find its queue empty', idle, cap_s={CAP_S})\n"
            "term.install(on_term)\n"
            "os.environ['VORSAR_CEP_WORKERS'] = '1'\n"
            f"rows.run_modules({stand_in!r}, ['gate/x/tests/test_first.py', 'gate/x/tests/test_second.py'], ROOT)\n"
        )
        w.started(1)
        proc.send_signal(signal.SIGTERM)
        self.assertNotEqual(self.exit_code(proc), 0)
        self.assertGone(w)
        # The handler's wait ended with the worker idle, not with an error: otherwise nothing was forced.
        self.assertIn("gate.term.Terminated: stopped by SIGTERM", self.output())
        with open(started, encoding="utf-8") as f:
            self.assertEqual(f.read(), "gate.x.tests.test_first\n", self.output())


class TestOrderRuns(StopTest):
    def test_a_run_that_ends_while_the_check_handles_its_stop_lets_no_queued_run_start(self):
        # testorder.Runs.map's stop handler runs in its main thread, and a run can end while it runs. Its pool worker,
        # if a run were queued for it, started that run before the main thread reached Runs' stop: a run started after
        # the TERM. Forced here, not left to timing: the handler itself ends the first run and returns only once the
        # pool's one worker has finished it and found its queue empty (it starts any queued run before that).
        w = self.witness("start")
        started = os.path.join(self.root, "started")
        stand_in = self.script(
            "stand-in",
            os.path.join(self.root, "bin"),
            "import os, sys\n"
            f"open({started!r}, 'a').write(sys.argv[1] + '\\n')\n"
            "if sys.argv[1] == 'first':\n"
            f"    open({self.pidfile!r}, 'w').write(str(os.getpid()))\n"
            f"    os.write(os.open({w.path!r}, os.O_WRONLY), b's')\n"
            "    os.read(os.pipe()[0], 1)  # held until the check's stop handler kills it\n",
        )
        proc = self.program(
            "import concurrent.futures\n"
            "from gate import term, wait\n"
            "from gate.runner import testorder\n"
            "pools = []\n"
            "class Pool(concurrent.futures.ThreadPoolExecutor):\n"
            "    def __init__(self, *args, **kwargs):\n"
            "        super().__init__(*args, **kwargs)\n"
            "        pools.append(self)\n"
            "concurrent.futures.ThreadPoolExecutor = Pool\n"
            "def on_term():\n"
            f"    os.kill(int(open({self.pidfile!r}).read()), signal.SIGKILL)\n"
            "    idle = lambda: pools[0]._idle_semaphore.acquire(timeout=0)  # released when its queue is found empty\n"
            f"    wait.until('the worker to end the first run and find its queue empty', idle, cap_s={CAP_S})\n"
            "term.install(on_term)\n"
            "out, tmp = os.path.join(ROOT, 'out'), os.path.join(ROOT, 'tmp')\n"
            "os.mkdir(out)\n"
            "os.mkdir(tmp)\n"
            "runs = testorder.Runs(1, os.environ, out, tmp)\n"
            f"runs.map(lambda name: runs.run([{stand_in!r}, name], ROOT, 600), ['first', 'second'])\n"
        )
        w.started(1)
        proc.send_signal(signal.SIGTERM)
        self.assertNotEqual(self.exit_code(proc), 0)
        self.assertGone(w)
        # The handler's wait ended with the worker idle, not with an error: otherwise nothing was forced.
        self.assertIn("gate.term.Terminated: stopped by SIGTERM", self.output())
        with open(started, encoding="utf-8") as f:
            self.assertEqual(f.read(), "first\n", self.output())


class StressHarness(StopTest):
    def test_a_stopped_harness_kills_its_hogs_and_starts_no_further_run(self):
        w = self.witness("start")
        go_on = self.fifo("go-on")
        seeds = os.path.join(self.root, "seeds")
        proc = self.program(
            "import contextlib\n"
            "from gate.runner import stress\n"
            "real_hogs = stress.hogs\n"
            "@contextlib.contextmanager\n"
            "def one_hog(count, python):\n"
            "    with real_hogs(1, python) as procs:\n"
            f"        open({self.pidfile!r}, 'w').write(str(procs[0].pid))\n"
            "        yield procs\n"
            "def run(seed, *rest):\n"
            f"    open({seeds!r}, 'a').write(f'{{seed}}\\n')\n"
            "    if seed == 0:  # only the first run holds; a later one, if it starts, shows in the seeds file\n"
            f"        os.write(os.open({w.path!r}, os.O_WRONLY), b's')\n"
            f"        os.read(os.open({go_on!r}, os.O_RDONLY), 1)  # held here until the test lets it go\n"
            "    return None\n"
            "stress.hogs, stress._one_run = one_hog, run\n"
            "sys.exit(stress.main(['--runs', '5', '--parallel', '1', 'gate.x.test_m']))\n"
        )
        w.started(1)
        with open(self.pidfile, encoding="ascii") as f:
            hog = int(f.read())
        proc.send_signal(signal.SIGTERM)
        support.release(go_on)  # the run in progress ends; the stop must keep the other four from starting
        self.assertNotEqual(self.exit_code(proc), 0)
        with open(seeds, encoding="ascii") as f:
            self.assertEqual(f.read(), "0\n", self.output())
        with self.assertRaises(ProcessLookupError):  # the harness reaped it: its pid is free
            os.kill(hog, 0)
        self.proven_gone()
