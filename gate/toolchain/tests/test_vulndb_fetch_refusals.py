"""`make vulndb` interrupted after it replaced the zip: the earlier zip and stamp stay as they were."""

import os
import tempfile
import unittest
from unittest import mock

from gate.toolchain import vulndb_fetch
from gate.toolchain.tests.support_vulndb_fetch import GOOD, NOW, OLD_STAMP, OLD_ZIP, serving


class StampWriteFailure(unittest.TestCase):
    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory(prefix="breakit-")
        self.addCleanup(tmp.cleanup)
        self.root = tmp.name
        with open(os.path.join(self.root, vulndb_fetch.ZIP), "wb") as f:
            f.write(OLD_ZIP)
        with open(os.path.join(self.root, vulndb_fetch.STAMP), "wb") as f:
            f.write(OLD_STAMP)

    def read(self, name: str) -> bytes | None:
        try:
            with open(os.path.join(self.root, name), "rb") as f:
                return f.read()
        except FileNotFoundError:
            return None

    def test_a_stamp_write_that_fails_leaves_the_earlier_zip_and_stamp_as_they_were(self):
        # fetch writes stamp.json after it has replaced vulndb.zip. A stamp write that fails there (a full disk, ENOSPC)
        # restores the earlier zip and stamp, writes fetch-error.txt and raises FetchError, so main reports
        # `vulndb: <error>` with exit 2; an interrupt in that window restores them too and propagates. A new zip left
        # beside the old stamp would red the row with an integrity fault ("the zip's sha256 is not the stamp's") that
        # the `vulndb` waiver may not silence, until a later fetch succeeded.
        get, _ = serving(GOOD)
        real = vulndb_fetch._write_json

        def write_json(root: str, name: str, value: object) -> None:
            if name == vulndb_fetch.STAMP:
                raise OSError(28, "No space left on device")
            real(root, name, value)

        with mock.patch.object(vulndb_fetch, "_write_json", write_json), self.assertRaises(vulndb_fetch.FetchError):
            vulndb_fetch.fetch(self.root, get=get, now=lambda: NOW)
        self.assertEqual((self.read(vulndb_fetch.ZIP), self.read(vulndb_fetch.STAMP)), (OLD_ZIP, OLD_STAMP))
        self.assertIsNotNone(self.read(vulndb_fetch.ERROR), "fetch-error.txt must name the failure")
