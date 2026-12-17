"""What every row wrapper does first: gate/runner/rows' start."""

import os
import signal
from unittest import mock

from gate.runner import rows
from gate.runner.tests.support_rows import PythonRowsTest


class Start(PythonRowsTest):
    def test_start_resets_sigchld_to_its_default(self):
        # An ignored SIGCHLD survives exec. A real signal handler stands in for it: only test_sigchld.py may name the
        # ignore disposition (ruff.toml's one TID251 waiver for SIG_IGN), and any non-default value proves the reset
        # ran.
        self.addCleanup(signal.signal, signal.SIGCHLD, signal.getsignal(signal.SIGCHLD))
        signal.signal(signal.SIGCHLD, lambda signum, frame: None)
        with mock.patch.dict(os.environ, GATE_ROW_DIR=self.root):
            self.assertEqual(rows.start(), self.root)
        self.assertEqual(signal.getsignal(signal.SIGCHLD), signal.SIG_DFL)
