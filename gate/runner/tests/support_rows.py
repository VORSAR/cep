"""The row wrappers' tests' shared worlds and constants: the pytests rows' world, its passing module, the wrapper
command its rows run, a registry row's shape, the soundness lines of a family of rows, and the pinned smells config."""

import json
import os
import sys

from gate.runner.tests import support

ROWS = os.path.join(support.GATE, "runner", "rows")
PASSING_MODULE = (
    "import unittest\n\n\nclass T(unittest.TestCase):\n    def test_a(self):\n        self.assertTrue(True)\n"
)
TESTS = ("git", ":(glob)gate/**/test_*.py", ":(glob,exclude)gate/proofs/**")
REGISTRY = "gate/registry.json"
# How the registry names the pytests wrapper: the argument that marks a row as one that runs test modules.
REGISTERED_COMMAND = ("python3.15", "-I", "-B", "-X", "utf8", "gate/runner/rows/pytests.py", "{files}")


def files_wrapper(name):
    return (sys.executable, "-I", "-B", "-X", "utf8", os.path.join(ROWS, f"{name}.py"), "{files}")


def registered(row_id, expected_scope, command=REGISTERED_COMMAND):
    """One row of a world's gate/registry.json, in the shape `registry.load` reads."""
    fields = {"id": row_id, "job": row_id, "tiers": ["T2"], "blocking": True, "timeout_s": 60, "needs": []}
    fields.update(scope=["tools"], expected_scope=list(expected_scope), min_wants=0, lands_in="S1.1a-1")
    return {**fields, "exclusive": False, "command": list(command)}


def unsound(family, what, tier=""):
    """One line for each way the rows that divide one kind of work between them would leave part of it out of a
    verdict: no row at all, a row that is not blocking, a row whose tiers are not the first row's, and, when `tier`
    is named, a family that does not run at it. `what` says what the family runs, for the line of an empty one."""
    if not family:
        return [f"no row runs {what}"]
    found = []
    first = family[0]
    for row in family:
        if not row.blocking:
            found.append(f"{row.id}: not blocking")
        if set(row.tiers) != set(first.tiers):
            found.append(f"{row.id}: tiers {', '.join(row.tiers)}, but {first.id} runs at {', '.join(first.tiers)}")
    if tier and tier not in first.tiers:
        found.append(f"{first.id}: tiers {', '.join(first.tiers)}, none of them {tier}")
    return found


DESIGN_TOML = r"""
version = "2"

[run]
relative-path-mode = "gomod"
tests = true
build-tags = []
modules-download-mode = "readonly"

[output]
show-stats = false

[issues]
max-issues-per-linter = 0
max-same-issues = 0
uniq-by-line = false
new = false
fix = false

[severity]
default = "error"

[formatters]
enable = []

[linters]
default = "none"
enable = ["errcheck", "forbidigo", "funlen", "gocritic", "gocyclo", "lll", "nolintlint", "revive"]

[linters.settings.errcheck]
check-type-assertions = false
check-blank = false
disable-default-exclusions = true
exclude-functions = [
  "(*bytes.Buffer).Write", "(*bytes.Buffer).WriteByte", "(*bytes.Buffer).WriteRune", "(*bytes.Buffer).WriteString",
  "fmt.Print", "fmt.Printf", "fmt.Println",
  "fmt.Fprint(*bytes.Buffer)", "fmt.Fprintf(*bytes.Buffer)", "fmt.Fprintln(*bytes.Buffer)",
  "fmt.Fprint(*strings.Builder)", "fmt.Fprintf(*strings.Builder)", "fmt.Fprintln(*strings.Builder)",
  "fmt.Fprint(os.Stderr)", "fmt.Fprintf(os.Stderr)", "fmt.Fprintln(os.Stderr)",
  "(*io.PipeReader).CloseWithError", "(*io.PipeWriter).CloseWithError",
  "math/rand.Read", "(*math/rand.Rand).Read",
  "(*strings.Builder).Write", "(*strings.Builder).WriteByte",
  "(*strings.Builder).WriteRune", "(*strings.Builder).WriteString",
  "(hash.Hash).Write",
]

[linters.settings.forbidigo]
analyze-types = true
exclude-godoc-examples = false
forbid = [
  { pattern = '^(fmt\.Print.*|print|println)$', msg = "[fmtprint]" },
  { pattern = '^panic$', msg = "[panic]" },
  { pattern = '^reflect\..*$', msg = "[reflect]" },
  { pattern = '^unsafe\..*$', msg = "[unsafe]" },
  { pattern = '^os\.(Getenv|LookupEnv|Environ)$', msg = "[getenv]" },
  { pattern = '^reflect\.(NewAt|Value\.(UnsafePointer|UnsafeAddr))$', msg = "[unsafe]" },
  { pattern = '^runtime\.Runtime\.AppListForTest$', msg = "[testonly]" },
]

[linters.settings.funlen]
lines = 60
statements = 100000
ignore-comments = false

[linters.settings.gocritic]

[linters.settings.gocyclo]
min-complexity = 10

[linters.settings.lll]
line-length = 120
tab-width = 1

[linters.settings.nolintlint]
require-explanation = true
require-specific = true
allow-unused = false
allow-no-explanation = []

[linters.settings.revive]
enable-all-rules = false
[[linters.settings.revive.rules]]
name = "file-length-limit"
severity = "error"
arguments = [{ max = 500, skipComments = false, skipBlankLines = false }]
[[linters.settings.revive.rules]]
name = "argument-limit"
severity = "error"
arguments = [5]

[linters.exclusions]
generated = "disable"
warn-unused = false
presets = []
paths = []
paths-except = []
[[linters.exclusions.rules]]
path = '_test\.go$'
linters = ["funlen", "gocyclo", "lll", "revive"]
[[linters.exclusions.rules]]
path = '_test\.go$'
linters = ["forbidigo"]
text = '\[reflect\]'
[[linters.exclusions.rules]]
path = '_test\.go$'
linters = ["forbidigo"]
text = '\[fmtprint\]'
[[linters.exclusions.rules]]
path-except = '^internal/(event|model|metrics|clock|pattern|window|expr|text|table|partition)/'
linters = ["forbidigo"]
text = '\[reflect\]'
[[linters.exclusions.rules]]
path = '^(cmd|io)/'
linters = ["forbidigo"]
text = '\[getenv\]'
[[linters.exclusions.rules]]
path = '_test\.go$'
linters = ["forbidigo"]
text = '\[testonly\]'
"""


class PythonRowsTest(support.GateTest):
    def setUp(self):
        super().setUp()
        self.toolchain.dirs = [os.path.dirname(sys.executable), support.tool_bin("python-floor")]
        self.track("gate/__init__.py", "")
        self.track("gate/x/__init__.py", "")
        self.register(registered("pytests", TESTS))

    def register(self, *rows):
        """The world's tracked gate/registry.json: the rows the pytests wrapper reads the other rows' scopes from."""
        self.track(REGISTRY, json.dumps({"schema": 1, "rows": list(rows)}))

    def pytests(self, expected_scope=TESTS):
        self.run_rows(
            [self.row("pytests", command=files_wrapper("pytests"), expected_scope=expected_scope, job="test")]
        )
        return self.reason("pytests", "test")

    def out(self):
        return self.row_file("test", "pytests", "stdout").decode()
