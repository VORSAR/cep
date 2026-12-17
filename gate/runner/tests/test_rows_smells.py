"""The smells row.

The row runs as the runner runs it: a child process of the pinned interpreter, cwd the world's repository, its
`git`, `go` and `golangci-lint` found on PATH. Here those three are one fake (FAKE, a Python script) that logs its
argv, cwd and Go environment to a JSON-lines file and answers from the world's scenario: `git ls-files` the tracked
lists, `go list -e -json ./...` the platform's packages, `golangci-lint run` the platform's report, stderr and exit.
Every expected line is written by hand. The row finds its tools on PATH, as every row does, and reads both tracked
lists with `git ls-files`. A line holding a sorted list is checked by its start and its two halves only.

This module holds the world every part runs in (World, the fake tools, the report builders) and the tests of the run
itself: the lint's exit and report, its health, its environment, a staged run and the pinned command line. The
findings the row keeps are test_rows_smells_findings.py's; the exclusions list and the summary line are
test_rows_smells_exclusions.py's.
"""

import json
import os
import unittest

from gate.runner import golangci
from gate.runner.tests.support_rows_smells import (
    ENABLED,
    GOCYCLO,
    PANIC,
    REPO,
    World,
    golangci_run,
    issue,
    package,
    report,
    size_exclusion,
)


class Exit(World):
    def test_exit_0_with_an_issue_is_red(self):
        self.assert_green()  # witness: the clean world is green
        self.lint["linux"] = {"exit": 0, "report": report(issue("internal/p/p.go", 3, "forbidigo", PANIC))}
        self.assert_fault("golangci-lint (linux): exit 0 disagrees with 1 issues")

    def test_exit_1_with_nothing_is_red(self):
        self.lint["darwin"] = {"exit": 1, "report": report()}
        self.assert_fault("golangci-lint (darwin): exit 1 disagrees with 0 issues")

    def test_exit_3_is_red_with_stderr(self):
        self.lint["linux"] = {"exit": 3, "report": None, "stderr": "Error: can't load config: x\nsecond line\n"}
        self.assert_fault("golangci-lint (linux) exit 3: Error: can't load config: x")

    def test_no_report_file_is_red(self):
        self.lint["linux"] = {"exit": 1, "report": None}
        self.assert_fault("golangci-lint (linux) wrote no report")

    def test_a_report_left_by_an_earlier_run_is_never_read(self):
        stale = report(issue("internal/p/p.go", 9, "forbidigo", "STALE ISSUE"))
        for goos in ("linux", "darwin"):
            with open(os.path.join(self.row_dir, f"smells-{goos}.json"), "w", encoding="utf-8") as f:
                json.dump(stale, f)
        self.lint["linux"] = {"exit": 0, "report": None}
        lines = self.assert_fault("golangci-lint (linux) wrote no report")
        self.assertFalse([line for line in lines if "STALE ISSUE" in line], lines)

    def test_a_truncated_report_is_a_named_fault(self):
        self.lint["linux"] = {"exit": 1, "raw": '{"Issues": [{"FromLinter": "forbidigo"'}
        _, lines, _ = self.run_row()
        prefix = f"golangci-lint (linux): {self.row_dir}/smells-linux.json: unreadable report: "
        self.assertTrue([f for f in self.faults(lines) if f.startswith(prefix)], lines)


class Health(World):
    def test_report_error_is_red(self):
        self.lint["linux"] = golangci_run(error='setup revive: cannot configure rule: "argument-limit"')
        self.assert_fault('golangci-lint (linux): setup revive: cannot configure rule: "argument-limit"')

    def test_a_warning_is_red(self):
        self.lint["darwin"] = golangci_run(warnings=["Failed to get line 3 for file x.go"])
        self.assert_fault("golangci-lint (darwin) warns: Failed to get line 3 for file x.go")

    def assert_ran_short(self, enabled: list[str]) -> None:
        self.lint["linux"] = golangci_run(enabled=enabled)
        _, lines, _ = self.run_row()
        ran = [f for f in self.faults(lines) if f.startswith("golangci-lint (linux) ran ")]
        self.assertEqual(len(ran), 1, lines)
        self.assertIn(" not ", ran[0])

    def test_enabled_short_by_one_is_red(self):
        self.assert_ran_short([n for n in ENABLED if n != "lll"])

    def test_enabled_without_typecheck_is_red(self):
        self.assert_ran_short(list(golangci.LINTERS))

    def test_a_typecheck_issue_in_an_excluded_package_is_red(self):
        self.smells = [size_exclusion("internal/p gocyclo")]
        self.lint["linux"] = golangci_run(issue("internal/p/p.go", 3, "gocyclo", GOCYCLO))
        self.lint["darwin"] = golangci_run(issue("internal/p/p.go", 3, "gocyclo", GOCYCLO))
        self.assert_green()  # witness: the exclusion drops its gocyclo finding
        self.lint["linux"] = golangci_run(issue("internal/p/p.go", 4, "typecheck", "undefined: x", column=5))
        self.assert_fault("internal/p/p.go:4:5: typecheck: undefined: x")


class Env(World):
    def calls(self, tier: str = "T1", cwd: str | None = None) -> list[dict]:
        _, _, calls = self.run_row(tier=tier, cwd=cwd)
        return calls

    def test_go_list_and_golangci_share_one_env_per_platform(self):
        calls = self.calls()
        for goos, goarch in (("linux", "amd64"), ("darwin", "arm64")):
            with self.subTest(goos=goos):
                mine = [c for c in calls if c["tool"] in ("go", "golangci-lint") and c["env"].get("GOOS") == goos]
                self.assertEqual(sorted(c["tool"] for c in mine), ["go", "golangci-lint"], calls)
                self.assertEqual(mine[0]["env"], mine[1]["env"])
                want = {
                    "GOOS": goos,
                    "GOARCH": goarch,
                    "CGO_ENABLED": "0",
                    "GOFLAGS": "-mod=readonly",
                    "GOPROXY": "off",
                    "GOTOOLCHAIN": "local",
                    "GOWORK": "off",
                }
                self.assertEqual({k: mine[0]["env"].get(k) for k in want}, want)

    def test_the_lint_cache_is_named(self):
        lints = [c for c in self.calls() if c["tool"] == "golangci-lint"]
        self.assertEqual(len(lints), 2)
        for call in lints:
            cache = call["env"].get("GOLANGCI_LINT_CACHE")
            self.assertEqual(cache, os.path.join(self.cache, "golangci-lint-cache"))
            self.assertFalse(cache.startswith(self.repo + os.sep))
        self.assertTrue(os.path.isdir(os.path.join(self.cache, "golangci-lint-cache")))

    def test_the_root_is_realpathed(self):
        link = os.path.join(self.root, "link")
        os.symlink(self.repo, link)
        calls = [c for c in self.calls(cwd=link) if c["tool"] in ("go", "golangci-lint")]
        self.assertEqual(len(calls), 4, calls)
        self.assertEqual({c["cwd"] for c in calls}, {self.repo})


class Staged(World):
    def lint_targets(self, calls: list[dict]) -> list[list[str]]:
        return [
            [a for a in c["argv"] if not a.startswith("-") and a not in ("run",)]
            for c in calls
            if c["tool"] == "golangci-lint"
        ]

    def test_each_staged_files_package_is_linted_once(self):
        pkgs = [package(".", "main.go"), package("internal/p", "a.go", "b.go")]
        self.packages = {"linux": pkgs, "darwin": pkgs}
        self.tracked = ["internal/p/a.go", "internal/p/b.go", "internal/p/testdata/x.go", "main.go"]
        _, _, calls = self.run_row(
            tier="T0", files=["internal/p/a.go", "internal/p/b.go", "internal/p/testdata/x.go", "main.go"]
        )
        targets = self.lint_targets(calls)
        self.assertEqual(len(targets), 2, calls)
        for argv in targets:
            self.assertEqual(argv[-2:], [".", "./internal/p"])
            self.assertFalse([a for a in argv if a.endswith("/...") or a == "./internal/p/testdata"], argv)

    def test_t0_gives_t1s_verdict_on_the_staged_packages(self):
        found = issue("internal/p/p.go", 3, "forbidigo", PANIC)
        self.lint = {"linux": golangci_run(found), "darwin": golangci_run(found)}
        _, t1, _ = self.run_row(tier="T1")
        _, t0, _ = self.run_row(tier="T0", files=["internal/p/p.go"])
        self.assertIn(f"internal/p/p.go:3:2: forbidigo: {PANIC}", self.faults(t1))
        self.assertEqual(self.faults(t0), self.faults(t1))

    def test_no_new_or_whole_files_flag_at_t2_and_up(self):
        banned = ("--new", "--whole-files")
        for tier in ("T0", "T1", "T2", "T3", "T4"):
            with self.subTest(tier=tier):
                _, _, calls = self.run_row(tier=tier)
                lints = [c["argv"] for c in calls if c["tool"] == "golangci-lint"]
                self.assertEqual(len(lints), 2, calls)
                self.assertFalse([a for argv in lints for a in argv if a.startswith(banned)], lints)
        with open(os.path.join(REPO, ".github", "workflows", "gate.yml"), encoding="utf-8") as f:
            workflow = f.read()
        self.assertFalse([b for b in banned if b in workflow])


class Lock(World):
    """The row runs golangci-lint with --allow-parallel-runners."""

    def test_the_lint_argv_is_pinned(self):
        _, _, calls = self.run_row()
        lints = sorted((c["env"]["GOOS"], c["argv"]) for c in calls if c["tool"] == "golangci-lint")
        want = [
            (
                goos,
                [
                    "run",
                    "--allow-parallel-runners",
                    "--config",
                    ".golangci.toml",
                    f"--output.json.path={self.row_dir}/smells-{goos}.json",
                    "./...",
                ],
            )
            for goos in ("darwin", "linux")
        ]
        self.assertEqual(lints, want)


if __name__ == "__main__":
    unittest.main()
