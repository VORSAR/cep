"""Planted: a test that always skips, so stress.py --timing must name it skipped, not failing (W2A-6)."""

import unittest


class Skip(unittest.TestCase):
    def test_skips(self):
        self.skipTest("planted")
