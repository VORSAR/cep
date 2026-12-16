"""The stopped drivers of test_stop_children.py: each waits in the proof drivers' run_process for a child it started.

A test of test_stop_children.py runs one of these alone, in a process of its own (`python -m unittest <id>`), and sends
that process a TERM. They are test methods because that is how a process runs one function of a module that is read by
import only; no row runs this file. Each takes its directory from STOP_CHILDREN_ROOT and runs child.py there. None ever
passes: the TERM leaves run_process as Terminated, unittest reports it, and the process exits 1.
"""

import os
import signal
import sys
import threading
import unittest
from unittest import mock

from gate import term, wait
from gate.proofs.drivers import support


class StoppedDriver(unittest.TestCase):
    def setUp(self):
        self.root = os.environ["STOP_CHILDREN_ROOT"]

    def at(self, name: str) -> str:
        return os.path.join(self.root, name)

    def mark(self, name: str) -> None:
        open(self.at(name), "w").close()

    def run_child(self) -> None:
        support.run_process([sys.executable, "-I", self.at("child.py")], cwd=self.root, env=dict(os.environ),
                            out=self.at("c.out"), err=self.at("c.err"), cap_s=600)  # fmt: skip  # aligned arguments

    def test_waits_for_its_child(self):
        term.install()
        self.run_child()

    def test_is_stopped_inside_its_popen(self):
        """popen returns only once this program's own TERM handler has run: the child exists and nothing holds it."""
        term.install(lambda: self.mark("got"))
        real = term.popen

        def slow(*args, **kwargs):
            proc = real(*args, **kwargs)
            self.mark("spawned")
            wait.until("the TERM handler to have run", lambda: os.path.exists(self.at("got")), cap_s=60)
            return proc

        with mock.patch.object(term, "popen", slow):
            self.run_child()

    def test_waits_while_a_thread_takes_every_term(self):
        term.install()
        hold, _ = os.pipe()
        threading.Thread(target=os.read, args=(hold, 1), daemon=True).start()  # TERM unblocked here only
        signal.pthread_sigmask(signal.SIG_BLOCK, {signal.SIGTERM})
        self.run_child()
