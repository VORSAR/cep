"""The smells row (S1.1c-5 design note §2.3, §2.4, §2.7, §3.1; §8 rows 1.7-1.12, 1.14, 1.15, 3.5, 3.6).

The row runs as the runner runs it: a child process of the pinned interpreter, cwd the world's repository, its
`git`, `go` and `golangci-lint` found on PATH. Here those three are one fake (FAKE, a Python script) that logs its
argv, cwd and Go environment to a JSON-lines file and answers from the world's scenario: `git ls-files` the tracked
lists, `go list -e -json ./...` the platform's packages, `golangci-lint run` the platform's report, stderr and exit.
Every expected line is §2.3's text, written by hand.

design ambiguity: §2.3 does not say how the row finds its tools; these tests assume PATH (as every row does) and
`git ls-files` for both tracked lists (§2.4). §2.3 step 6 does not give the format of "<sorted>": the tests check the
line's start and its two halves only.

This module holds the world every part runs in (World, the fake tools, the report builders) and the tests of the run
itself: the lint's exit and report, its health, its environment, a staged run and the pinned command line. The
findings the row keeps are test_rows_smells_findings.py's; the exclusions list and the summary line are
test_rows_smells_exclusions.py's.
"""

import json
import os
import subprocess
import sys
import tempfile
import unittest

from gate.runner import golangci
from gate.runner.tests.test_golangci import DESIGN_TOML

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
ROW = os.path.join(REPO, "gate", "runner", "rows", "smells.py")
MODULE = "github.com/vorsar/cep"
ENABLED = [*golangci.LINTERS, "typecheck"]
CAP_S = 60

FAKE = r"""
import json, os, sys
name = os.path.basename(sys.argv[0])
scenario = json.load(open(os.environ["FAKE_SCENARIO"], encoding="utf-8"))
with open(os.environ["FAKE_LOG"], "a", encoding="utf-8") as log:
    env = {k: v for k, v in os.environ.items() if k.startswith(("GO", "CGO_")) or k == "GOLANGCI_LINT_CACHE"}
    log.write(json.dumps({"tool": name, "argv": sys.argv[1:], "cwd": os.getcwd(), "env": env}) + "\n")
if name == "git":
    key = "gomods" if "go.mod" in sys.argv else "tracked"
    sys.stdout.write("".join(p + "\0" for p in scenario[key]))
    sys.exit(0)
goos = os.environ.get("GOOS", "")
if name == "go":
    sys.stdout.write("".join(json.dumps(p) for p in scenario["golist"][goos]))
    sys.exit(0)
lint = scenario["lint"][goos]
path = next(a.split("=", 1)[1] for a in sys.argv if a.startswith("--output.json.path="))
if lint.get("raw") is not None:
    open(path, "w", encoding="utf-8").write(lint["raw"])
elif lint.get("report") is not None:
    open(path, "w", encoding="utf-8").write(json.dumps(lint["report"]))
sys.stderr.write(lint.get("stderr", ""))
sys.exit(lint["exit"])
"""


def package(rel_dir: str, *files: str, name: str = "", **extra: object) -> dict:
    """One `go list -e -json` object; Dir is filled in by the world."""
    pkg = {
        "Dir": rel_dir,
        "ImportPath": MODULE if rel_dir == "." else f"{MODULE}/{rel_dir}",
        "Name": name or ("cep" if rel_dir == "." else rel_dir.rsplit("/", 1)[-1]),
        "GoFiles": [f for f in files if not f.endswith("_test.go")],
        "TestGoFiles": [f for f in files if f.endswith("_test.go")],
    }
    pkg.update(extra)
    return pkg


def issue(file: str, line: int, linter: str, text: str, column: int = 2) -> dict:
    return {"FromLinter": linter, "Text": text, "Pos": {"Filename": file, "Line": line, "Column": column}}


def report(*issues: dict, enabled: list[str] | None = None, error: str = "", warnings: list[str] = ()) -> dict:
    rep: dict = {"Linters": [{"Name": n, "Enabled": True} for n in (ENABLED if enabled is None else enabled)]}
    if error:
        rep["Error"] = error
    if warnings:
        rep["Warnings"] = [{"Tag": "runner/source_code", "Text": w} for w in warnings]
    return {"Issues": list(issues) or None, "Report": rep}


def clean(*issues: dict, **kw) -> dict:
    return {"exit": 1 if issues or kw.get("error") else 0, "report": report(*issues, **kw)}


PANIC = 'use of `panic` forbidden because "[panic]"'
FMTPRINT = 'use of `fmt.Println` forbidden because "[fmtprint]"'
GOCYCLO = "cyclomatic complexity 11 of func `F` is high (> 10)"
FUNLEN = "Function 'F' is too long (61 > 60)"


def temp(target: str, kind: str = "TEMP", expiry: str = "2026-12-14", cap: int = 9) -> dict:
    entry = {"target": target, "kind": kind, "reason": "size family not yet cleaned", "sprint": "S1.1c-5", "cap": cap}
    if kind == "TEMP":
        entry |= {"expiry": expiry, "issue": "S1.1c-5-1"}
    else:
        entry["ref"] = "docs/sprints/decisions.md"
    return entry


WAIVES_NOTHING = (
    "tools/allowlists/smells.json: internal/p gocyclo waives nothing: the package is clean for gocyclo; remove it"
)
UNCLAIMED = (
    "no package under linux or darwin claims it (_dir/, //go:build ignore, a nested module): move it or make it build"
)


class World(unittest.TestCase):
    """A repository, the fake tools, a scenario; `run` executes the row once and returns (exit, lines, calls)."""

    REPO_DIR = "repo"

    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = os.path.realpath(tmp.name)
        self.repo = os.path.join(self.root, self.REPO_DIR)
        self.bin = os.path.join(self.root, "bin")
        self.row_dir = os.path.join(self.root, "row")
        self.cache = os.path.join(self.root, "toolcache")
        for d in (self.repo, self.bin, self.row_dir, os.path.join(self.repo, "tools", "allowlists")):
            os.makedirs(d, exist_ok=True)
        with open(os.path.join(self.repo, golangci.CONFIG), "w", encoding="utf-8") as f:
            f.write(DESIGN_TOML)  # the design's §2.1 document, never the committed file under test
        for tool in ("git", "go", "golangci-lint"):
            path = os.path.join(self.bin, tool)
            with open(path, "w", encoding="utf-8") as f:
                f.write(f"#!{sys.executable} -IB\n{FAKE}")
            os.chmod(path, 0o755)
        self.packages = {"linux": [package("internal/p", "p.go")], "darwin": [package("internal/p", "p.go")]}
        self.tracked = ["internal/p/p.go"]
        self.gomods = ["go.mod"]
        self.lint = {"linux": clean(), "darwin": clean()}
        self.smells: list[dict] = []
        self.generated: list[dict] = []

    def write_json(self, rel: str, doc: object) -> str:
        path = os.path.join(self.root, rel) if not rel.startswith("tools/") else os.path.join(self.repo, rel)
        with open(path, "w", encoding="utf-8") as f:
            json.dump(doc, f)
        return path

    def run_row(self, tier: str = "T1", files: list[str] | None = None, cwd: str | None = None):
        golist = {
            goos: [p | {"Dir": os.path.join(self.repo, p["Dir"]) if p["Dir"] != "." else self.repo} for p in pkgs]
            for goos, pkgs in self.packages.items()
        }
        scenario = {"tracked": self.tracked, "gomods": self.gomods, "golist": golist, "lint": self.lint}
        for rule, entries in (("smells", self.smells), ("generated", self.generated)):
            self.write_json(
                f"tools/allowlists/{rule}.json", {"schema": 1, "note": "x", "rule": rule, "entries": entries}
            )
        log = os.path.join(self.root, "calls.jsonl")
        if os.path.exists(log):
            os.unlink(log)
        files_path = os.path.join(self.root, "files.nul")
        with open(files_path, "wb") as f:
            f.write(b"".join(p.encode() + b"\0" for p in (self.tracked if files is None else files)))
        env = {
            "PATH": self.bin + os.pathsep + "/usr/bin:/bin",
            "HOME": self.root,
            "GATE_ROW_DIR": self.row_dir,
            "GATE_TIER": tier,
            "GOWORK": "off",
            "VORSAR_CEP_TOOLS_CACHE": self.cache,
            "FAKE_SCENARIO": self.write_json("scenario.json", scenario),
            "FAKE_LOG": log,
        }
        out_path = os.path.join(self.root, "row.stdout")
        with open(out_path, "wb") as out:
            code = subprocess.run(
                [sys.executable, "-I", "-B", "-X", "utf8", ROW, files_path],
                cwd=cwd or self.repo,
                env=env,
                stdin=subprocess.DEVNULL,
                stdout=out,
                stderr=subprocess.STDOUT,
                timeout=CAP_S,
                check=False,
            ).returncode
        with open(out_path, "rb") as f:
            lines = f.read().decode("utf-8", errors="replace").splitlines()
        calls = []
        if os.path.exists(log):
            with open(log, encoding="utf-8") as f:
                calls = [json.loads(line) for line in f]
        return code, lines, calls

    def faults(self, lines: list[str]) -> list[str]:
        return [line.removeprefix("failed: smells: ") for line in lines if line.startswith("failed: smells: ")]

    def assert_fault(self, expected: str, **kw) -> list[str]:
        code, lines, _ = self.run_row(**kw)
        self.assertEqual(code, 1, lines)
        self.assertIn(expected, self.faults(lines), lines)
        return lines

    def assert_green(self, **kw) -> list[str]:
        code, lines, _ = self.run_row(**kw)
        self.assertEqual((code, self.faults(lines)), (0, []), lines)
        return lines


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
        self.lint["linux"] = clean(error='setup revive: cannot configure rule: "argument-limit"')
        self.assert_fault('golangci-lint (linux): setup revive: cannot configure rule: "argument-limit"')

    def test_a_warning_is_red(self):
        self.lint["darwin"] = clean(warnings=["Failed to get line 3 for file x.go"])
        self.assert_fault("golangci-lint (darwin) warns: Failed to get line 3 for file x.go")

    def assert_ran_short(self, enabled: list[str]) -> None:
        self.lint["linux"] = clean(enabled=enabled)
        _, lines, _ = self.run_row()
        ran = [f for f in self.faults(lines) if f.startswith("golangci-lint (linux) ran ")]
        self.assertEqual(len(ran), 1, lines)
        self.assertIn(" not ", ran[0])

    def test_enabled_short_by_one_is_red(self):
        self.assert_ran_short([n for n in ENABLED if n != "lll"])

    def test_enabled_without_typecheck_is_red(self):
        self.assert_ran_short(list(golangci.LINTERS))

    def test_a_typecheck_issue_in_an_excluded_package_is_red(self):
        self.smells = [temp("internal/p gocyclo")]
        self.lint["linux"] = clean(issue("internal/p/p.go", 3, "gocyclo", GOCYCLO))
        self.lint["darwin"] = clean(issue("internal/p/p.go", 3, "gocyclo", GOCYCLO))
        self.assert_green()  # witness: the exclusion drops its gocyclo finding
        self.lint["linux"] = clean(issue("internal/p/p.go", 4, "typecheck", "undefined: x", column=5))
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
        self.lint = {"linux": clean(found), "darwin": clean(found)}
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
    """Owner, during S1.1c-5's W1: the row runs golangci-lint with --allow-parallel-runners."""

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
