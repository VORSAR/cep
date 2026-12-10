"""The fuzz seed check in gofuzz.py: every tracked testdata/fuzz/<Target> directory names a fuzz target of its package.

go reads a target's seeds from the directory named for it, so a target renamed without its directory leaves the seeds
unread while every fuzz row stays green. The names come from `go test -list '^Fuzz'` under the pinned go, in a small
module of each test's own, and on the real tree.
"""

import os
import unittest

from gate.runner import env
from gate.runner.rows import gofuzz
from gate.runner.tests import support

MOD = "module ex.com/m\n\ngo 1.27.0\n"
SEED = 'go test fuzz v1\n[]byte("a")\n'
RENAMED_TARGET = (
    'package event\n\nimport "testing"\n\n'
    "func FuzzDecodeEvent(f *testing.F) {\n"
    '\tf.Add([]byte("a"))\n'
    "\tf.Fuzz(func(t *testing.T, b []byte) { _ = len(b) })\n"
    "}\n"
)
NO_FUZZ_TARGET = 'package event\n\nimport "testing"\n\nfunc TestDecode(t *testing.T) {}\n'
DOES_NOT_PARSE = 'package event\n\nimport "testing"\n\nfunc TestDecode(t *testing.T) {\n'
LEFT = "internal/event/testdata/fuzz/FuzzDecode: no fuzz target FuzzDecode in ./internal/event; "
LEFT += "rename the seed directory with its target"


def tracked_paths(root: str) -> list[str]:
    code, out, err = support.run_tool(["git", "ls-files", "-z"], root)
    if code != 0:
        raise AssertionError(f"git ls-files in {root}: exit {code}: {err.decode(errors='replace')}")
    return [p for p in out.decode("utf-8", errors="replace").split("\0") if p]


def go_environment() -> dict[str, str]:
    """The gate's Go environment: the pinned go first on PATH, and the settings every row runs under."""
    return env.clean_env(support.base_env(), [support.tool_bin("go")])


class SeedCheck(support.GateTest):
    """A module of the test's own with the real go: what the seed check says of its tracked seed directories."""

    def setUp(self):
        super().setUp()
        self.track("go.mod", MOD)
        self.track("internal/event/event.go", "package event\n")
        self.out_dir = os.path.join(self.root, "out")
        os.mkdir(self.out_dir)

    def failures(self) -> list[str]:
        return gofuzz.seed_failures(self.repo, tracked_paths(self.repo), self.out_dir, go_environment())

    def test_seed_directory_left_after_its_target_was_renamed_is_named(self):
        self.track("internal/event/fuzz_test.go", RENAMED_TARGET)
        self.track("internal/event/testdata/fuzz/FuzzDecode/3de82d51f677fb17", SEED)
        self.assertEqual(self.failures(), [LEFT])

    def test_seed_directory_renamed_with_its_target_passes(self):
        self.track("internal/event/fuzz_test.go", RENAMED_TARGET)
        self.track("internal/event/testdata/fuzz/FuzzDecodeEvent/3de82d51f677fb17", SEED)
        self.assertEqual(self.failures(), [])

    def test_seed_directory_in_a_package_with_no_fuzz_target_is_named(self):
        self.track("internal/event/event_test.go", NO_FUZZ_TARGET)
        self.track("internal/event/testdata/fuzz/FuzzDecode/3de82d51f677fb17", SEED)
        self.assertEqual(self.failures(), [LEFT])

    def test_seed_directory_in_a_package_with_no_test_file_is_named(self):
        self.track("internal/event/testdata/fuzz/FuzzDecode/3de82d51f677fb17", SEED)
        self.assertEqual(self.failures(), [LEFT])

    def test_a_package_go_cannot_list_is_named_with_the_reason(self):
        self.track("internal/event/event_test.go", DOES_NOT_PARSE)
        self.track("internal/event/testdata/fuzz/FuzzDecode/3de82d51f677fb17", SEED)
        expected = "./internal/event: go test -list exit 1: internal/event/event_test.go:5:"
        failures = self.failures()
        self.assertEqual(len(failures), 1, failures)
        self.assertTrue(failures[0].startswith(expected), failures)

    def test_no_seed_directory_is_a_failure_as_zero_is(self):
        self.track("internal/event/fuzz_test.go", RENAMED_TARGET)
        self.assertEqual(self.failures(), [gofuzz.NO_SEEDS])


class RealTree(support.GateTest):
    """The repository itself, at the checked-out commit."""

    def test_every_seed_directory_names_a_fuzz_target_of_its_package(self):
        out_dir = os.path.join(self.root, "out")
        os.mkdir(out_dir)
        tracked = tracked_paths(support.REPO)
        self.assertEqual(gofuzz.seed_failures(support.REPO, tracked, out_dir, go_environment()), [])


class SeedTargets(unittest.TestCase):
    """The pure parts: which tracked paths are seeds, and what is missing given what go listed."""

    def test_a_seed_file_names_its_package_directory_and_its_target(self):
        tracked = [
            "internal/event/fuzz_test.go",
            "internal/event/testdata/fuzz/FuzzDecode/3de82d51f677fb17",
            "internal/event/testdata/fuzz/FuzzDecode/9a0b",
            "internal/parser/testdata/fuzz/FuzzParse/01",
            "internal/parser/testdata/fuzz/FuzzLex/02",
            "testdata/fuzz/FuzzRoot/03",
            "internal/plan/testdata/golden.json",
            "internal/plan/xtestdata/fuzz/FuzzNot/04",
        ]
        expected = {
            "internal/event": {"FuzzDecode"},
            "internal/parser": {"FuzzLex", "FuzzParse"},
            ".": {"FuzzRoot"},
        }
        self.assertEqual(gofuzz.seed_targets(tracked), expected)

    def test_no_seed_file_gives_no_package(self):
        self.assertEqual(gofuzz.seed_targets(["internal/event/fuzz_test.go", "testdata/fuzz/README"]), {})

    def test_every_missing_target_is_named_in_sorted_order(self):
        seeds = {"internal/parser": {"FuzzParse", "FuzzLex"}, "internal/event": {"FuzzDecode"}, ".": {"FuzzRoot"}}
        listed = {"internal/parser": {"FuzzParse"}, "internal/event": set(), ".": {"FuzzOther"}}
        tail = "; rename the seed directory with its target"
        self.assertEqual(
            gofuzz.missing_targets(seeds, listed),
            [
                f"internal/event/testdata/fuzz/FuzzDecode: no fuzz target FuzzDecode in ./internal/event{tail}",
                f"internal/parser/testdata/fuzz/FuzzLex: no fuzz target FuzzLex in ./internal/parser{tail}",
                f"testdata/fuzz/FuzzRoot: no fuzz target FuzzRoot in .{tail}",
            ],
        )

    def test_every_listed_target_names_nothing(self):
        seeds = {"internal/event": {"FuzzDecode"}}
        self.assertEqual(gofuzz.missing_targets(seeds, {"internal/event": {"FuzzDecode", "FuzzOther"}}), [])

    def test_the_names_go_lists_before_its_ok_line_are_read(self):
        stdout = "FuzzDecode\nFuzzLex\nok  \tex.com/m/internal/event\t0.514s\n"
        self.assertEqual(gofuzz.listed_names(stdout), {"FuzzDecode", "FuzzLex"})

    def test_a_package_with_no_test_files_lists_no_name(self):
        self.assertEqual(gofuzz.listed_names("?   \tex.com/m/internal/event\t[no test files]\n"), set())

    def test_a_line_go_test_list_does_not_print_is_refused(self):
        for stdout in (
            "FuzzDecode\npanic: boom\nok  \tex.com/m/p\t0.1s\n",
            "FuzzDecode\n",
            "TestDecode\nok  \tp\t0s\n",
            "FuzzDecode\nok  \tex.com/m/p\t0.1s\nFuzzLate\n",  # a name after the closing line
            "FuzzDecode\n?   \tex.com/m/p\t[no test files]\n",  # no test files, yet names before it
        ):
            with self.subTest(stdout=stdout), self.assertRaises(ValueError):
                gofuzz.listed_names(stdout)
