"""gate/term.py: the first SIGTERM raises Terminated, so cleanups run; a later one changes nothing."""

import concurrent.futures
import os
import signal
import subprocess
import sys
import unittest
from unittest import mock

from gate import term


def wakeup_pipe(test: unittest.TestCase) -> int:
    """The read end of a pipe the C-level signal handler writes a byte to, wherever it takes a signal; restored and
    closed when `test` ends. Reading it waits for a handler that has not run yet: pause() would sleep through a signal
    taken just before it (or on another thread), its Python-level handler never run."""
    read_end, write_end = os.pipe()
    test.addCleanup(os.close, read_end)
    test.addCleanup(os.close, write_end)
    os.set_blocking(write_end, False)
    test.addCleanup(signal.set_wakeup_fd, signal.set_wakeup_fd(write_end))
    return read_end


class Install(unittest.TestCase):
    def setUp(self):
        self.addCleanup(signal.signal, signal.SIGTERM, signal.getsignal(signal.SIGTERM))

    def test_the_first_term_runs_the_hook_then_raises_and_a_second_changes_nothing(self):
        calls = []
        wakeup = wakeup_pipe(self)
        term.install(lambda: calls.append("hook"))
        with self.assertRaises(term.Terminated):
            os.kill(os.getpid(), signal.SIGTERM)
            os.read(wakeup, 1)  # reached only if the signal were not yet handled; the handler's raise ends it
        self.assertEqual(calls, ["hook"])
        os.kill(os.getpid(), signal.SIGTERM)  # a cleanup in progress is never cut short by a second TERM
        self.assertEqual(calls, ["hook"])

    def test_an_except_exception_cannot_swallow_the_stop(self):
        self.assertFalse(issubclass(term.Terminated, Exception))
        self.assertTrue(issubclass(term.Terminated, BaseException))


class Critical(unittest.TestCase):
    """A TERM inside `term.critical()` is raised when the block ends, never in its middle: a stop in the
    spawn-and-hold window would lose the child."""

    def setUp(self):
        self.addCleanup(signal.signal, signal.SIGTERM, signal.getsignal(signal.SIGTERM))

    def test_a_term_inside_a_critical_block_is_raised_when_the_block_ends(self):
        calls, reached = [], []
        term.install(lambda: calls.append("hook"))
        with self.assertRaises(term.Terminated), term.critical():
            os.kill(os.getpid(), signal.SIGTERM)
            reached.append("after the kill")  # runs: the handler has run (calls holds the hook), the stop waits
        self.assertEqual((calls, reached), (["hook"], ["after the kill"]))

    def test_a_critical_block_without_a_term_raises_nothing(self):
        term.install()
        with term.critical():
            pass

    def test_a_term_after_a_critical_block_is_raised_at_once(self):
        wakeup = wakeup_pipe(self)
        term.install()
        with term.critical():
            pass
        with self.assertRaises(term.Terminated):
            os.kill(os.getpid(), signal.SIGTERM)
            os.read(wakeup, 1)  # reached only if the signal were not yet handled


class Popen(unittest.TestCase):
    def test_a_stop_inside_popens_own_start_up_kills_the_child_it_had_forked(self):
        # A race seen under load: the first TERM raises wherever the program is, and that can be inside Popen's own
        # start-up after the fork. The caller then never holds the child, so popen itself must kill it.
        forked = []
        real = subprocess.Popen._execute_child

        def interrupted(self, *args, **kwargs):
            real(self, *args, **kwargs)
            forked.append(self.pid)
            raise term.Terminated("planted: the TERM landed here")

        with mock.patch.object(subprocess.Popen, "_execute_child", interrupted), self.assertRaises(term.Terminated):
            term.popen(
                [sys.executable, "-I", "-c", "import signal\nwhile True: signal.pause()"], stdin=subprocess.DEVNULL
            )
        self.assertEqual(len(forked), 1)
        with self.assertRaises(ProcessLookupError):  # killed and reaped, so its pid is free
            os.kill(forked[0], 0)

    def test_the_child_runs_in_a_session_of_its_own(self):
        proc = term.popen([sys.executable, "-I", "-c", "import os; print(os.getsid(0))"], stdout=subprocess.PIPE)
        out, _ = proc.communicate()
        self.assertEqual(int(out), proc.pid)


class SlicedChild:
    """A child that ends in its `ends_in`th wait (never, if None); each wait moves the clock on by its timeout."""

    def __init__(self, ends_in: int | None, code: int = 3):
        self.args, self.waits, self.clock_ns = ["planted"], [], 0
        self.ends_in, self.code = ends_in, code

    def now_ns(self) -> int:
        return self.clock_ns

    def wait(self, timeout: float) -> int:
        self.waits.append(timeout)
        self.clock_ns += round(timeout * 1e9)
        if len(self.waits) == self.ends_in:
            return self.code
        raise subprocess.TimeoutExpired(self.args, timeout)


class WaitForExit(unittest.TestCase):
    """A wait for a child sleeps at most STOP_CHECK_SLICE_S at a time, so a stop already pending (its TERM handled
    at the C level just before the wait began, or by another thread) raises within a slice, not when the child ends."""

    def test_the_slice_is_a_tenth_of_a_second(self):
        self.assertEqual(term.STOP_CHECK_SLICE_S, 0.1)

    def test_a_child_that_ends_is_waited_for_in_slices_and_its_code_returned(self):
        child = SlicedChild(ends_in=3)
        self.assertEqual(term.wait_for_exit(child, now_ns=child.now_ns), 3)
        self.assertEqual(child.waits, [0.1, 0.1, 0.1])

    def test_the_last_slice_ends_at_the_timeout_and_the_timeout_named_is_the_whole_one(self):
        child = SlicedChild(ends_in=None)
        with self.assertRaises(subprocess.TimeoutExpired) as raised:
            term.wait_for_exit(child, 0.25, now_ns=child.now_ns)
        self.assertEqual(child.waits, [0.1, 0.1, 0.05])
        self.assertEqual((raised.exception.cmd, raised.exception.timeout), (["planted"], 0.25))

    def test_a_child_that_ends_in_the_last_slice_is_not_a_timeout(self):
        child = SlicedChild(ends_in=2)
        self.assertEqual(term.wait_for_exit(child, 0.15, now_ns=child.now_ns), 3)
        self.assertEqual(child.waits, [0.1, 0.05])

    def test_a_child_that_has_ended_is_returned_on_the_first_wait(self):
        child = SlicedChild(ends_in=1, code=0)
        self.assertEqual(term.wait_for_exit(child, 600, now_ns=child.now_ns), 0)
        self.assertEqual(child.waits, [0.1])


class WaitForAny(unittest.TestCase):
    """A wait for the first of several futures sleeps at most STOP_CHECK_SLICE_S at a time, for WaitForExit's reason,
    and gives the futures done once one is."""

    def test_the_futures_done_are_given_after_the_slice_in_which_the_first_ends(self):
        ended, running = concurrent.futures.Future(), concurrent.futures.Future()
        calls = []

        def sliced(futures, timeout, return_when):
            calls.append((sorted(map(id, futures)), timeout, return_when))
            if len(calls) == 3:
                ended.set_result(None)
            return {f for f in futures if f.done()}, {f for f in futures if not f.done()}

        self.assertEqual(term.wait_for_any([ended, running], wait=sliced), {ended})
        self.assertEqual(calls, [(sorted(map(id, [ended, running])), 0.1, concurrent.futures.FIRST_COMPLETED)] * 3)
        self.assertFalse(running.done())

    def test_a_future_already_done_is_given_on_the_first_wait(self):
        ended = concurrent.futures.Future()
        ended.set_result(None)
        self.assertEqual(term.wait_for_any([ended, concurrent.futures.Future()]), {ended})


if __name__ == "__main__":
    unittest.main()
