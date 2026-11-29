"""Planted: a test failing exactly at its 3rd of 5 runs, by a counter file in $TMPDIR (N5 item 4)."""

import os
import unittest


class Once(unittest.TestCase):
    def test_third_run_fails(self):
        path = os.path.join(os.environ["TMPDIR"], "once-counter")
        with open(path, "a+", encoding="utf-8") as f:
            f.seek(0)
            count = len(f.read()) + 1
            f.write("x")
        self.assertNotEqual(count, 3, "the planted 3rd run")
