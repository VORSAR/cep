"""The LAW Δ kinds `allowlist` and `known-issues`: one sub-line per changed entry; and the kind `gomod`: one line
naming the changed requirement, tool, replacement or version.

`law.delta` returns a list for the first two kinds; `law.block` renders the file's line, then the sub-lines indented by
two spaces, at most 6, then `  (and <k> more)`. The rendering is asserted through the real lawdelta row in
test_lawdelta_exemptions.py; here the sub-lines themselves. The gomod tests assert `+require` without `// indirect`.
"""

import json
import re
import unittest

from gate.runner import law

REF = "docs/a.md#title"


def entry(target: str, **over: str) -> dict[str, str]:
    e = {"target": target, "kind": "PERMANENT", "reason": "a reason long enough", "ref": REF, "sprint": "S1.1c-2"}
    e.update(over)
    return e


def allowlist(*entries: dict) -> str:
    return json.dumps({"schema": 1, "note": "n", "rule": "purity", "entries": list(entries)})


def issues(*entries: dict) -> str:
    return json.dumps({"schema": 1, "note": "n", "entries": list(entries)})


def issue(id: str, **over: object) -> dict[str, object]:
    e = {
        "id": id,
        "first_seen": "S1.1a-1",
        "forward": "S1.1c-3",
        "decision": "docs/d.md#x",
        "correctness": False,
        "opened": "2026-11-01",
    }
    e.update(over)
    return e


def subs(got: object) -> list[str]:
    """The sub-lines of a list-returning kind. `delta` returns [summary, *sub_lines], the summary
    `(<n> entries)` or `file added: <n> entries`; it is checked for that form and set aside."""
    assert isinstance(got, list), got
    assert re.fullmatch(r"\(\d+ entries\)|file added: \d+ entries", got[0]), got
    return got[1:]


class Kinds(unittest.TestCase):
    def test_the_two_kinds_exist(self):
        self.assertIn("allowlist", law.KINDS)
        self.assertIn("known-issues", law.KINDS)
        self.assertNotIn("allowlist", law.GROUPED)


class Allowlist(unittest.TestCase):
    def test_added_permanent(self):
        got = law.delta(
            "allowlist",
            allowlist(entry("internal/a: sync.Pool")),
            allowlist(entry("internal/a: sync.Pool"), entry("internal/x: sync.Once")),
        )
        self.assertEqual(subs(got), ["+internal/x: sync.Once PERMANENT S1.1c-2 ref=docs/a.md#title"])

    def test_added_temp(self):
        temp = entry("x.go: time", kind="TEMP", ref="", expiry="2026-12-01", issue="BA9")
        del temp["ref"]
        got = law.delta("allowlist", allowlist(), allowlist(temp))
        self.assertEqual(subs(got), ["+x.go: time TEMP S1.1c-2 expiry=2026-12-01 issue=BA9"])

    def test_removed(self):
        got = law.delta(
            "allowlist",
            allowlist(entry("internal/a: sync.Pool"), entry("internal/x: sync.Once")),
            allowlist(entry("internal/a: sync.Pool")),
        )
        self.assertEqual(subs(got), ["−internal/x: sync.Once"])

    def test_a_changed_field(self):
        got = law.delta(
            "allowlist",
            allowlist(entry("internal/a: sync.Pool")),
            allowlist(entry("internal/a: sync.Pool", sprint="S1.1c-1")),
        )
        self.assertEqual(subs(got), ["internal/a: sync.Pool: sprint S1.1c-2 → S1.1c-1"])

    def test_reason_changed(self):
        got = law.delta(
            "allowlist",
            allowlist(entry("internal/a: sync.Pool")),
            allowlist(entry("internal/a: sync.Pool", reason="another reason, as long")),
        )
        self.assertEqual(subs(got), ["internal/a: sync.Pool: reason changed"])

    def test_file_added(self):
        got = law.delta("allowlist", None, allowlist(entry("internal/a: sync.Pool"), entry("internal/b: sync.Map")))
        self.assertIsInstance(got, list)
        self.assertTrue(any(s.endswith("file added: 2 entries") for s in got), got)
        self.assertEqual(
            subs(got),
            [
                "+internal/a: sync.Pool PERMANENT S1.1c-2 ref=docs/a.md#title",
                "+internal/b: sync.Map PERMANENT S1.1c-2 ref=docs/a.md#title",
            ],
        )

    def test_delta_returns_every_entry_and_block_applies_the_cap(self):
        new = [entry(f"internal/p{i}: sync.Once") for i in range(8)]
        got = law.delta("allowlist", allowlist(), allowlist(*new))
        self.assertEqual(len(subs(got)), 8)


class KnownIssues(unittest.TestCase):
    def added(self, **over: object) -> str:
        (line,) = subs(law.delta("known-issues", issues(issue("BA9")), issues(issue("BA9"), issue("QB10", **over))))
        return line

    def test_added(self):
        # an added entry's line names both fields, their values visible.
        line = self.added(first_seen="S1.1a-2")
        self.assertTrue(line.startswith("+QB10 first seen S1.1a-2"), line)
        self.assertIn("correctness", line)
        self.assertIn("opened", line)
        self.assertIn("2026-11-01", line)
        self.assertNotEqual(self.added(correctness=True), self.added(correctness=False))

    def test_removed(self):
        got = law.delta("known-issues", issues(issue("BA9"), issue("QB10")), issues(issue("BA9")))
        self.assertEqual(subs(got), ["−QB10"])

    def test_forward(self):
        got = law.delta("known-issues", issues(issue("BA9")), issues(issue("BA9", forward="S1.1c-4")))
        self.assertEqual(subs(got), ["BA9: forward S1.1c-3 → S1.1c-4"])

    def test_decision_set_changed_cleared(self):
        for old, new, word in (
            ("", "docs/d.md#x", "set"),
            ("docs/d.md#x", "docs/d.md#y", "changed"),
            ("docs/d.md#x", "", "cleared"),
        ):
            with self.subTest(word=word):
                got = law.delta("known-issues", issues(issue("BA9", decision=old)), issues(issue("BA9", decision=new)))
                self.assertEqual(subs(got), [f"BA9: decision {word}"])

    def test_correctness_changed_is_named(self):
        # a known issue becoming a correctness bug starts ground rule 10's clock.
        for old, new in ((False, True), (True, False)):
            with self.subTest(old=old, new=new):
                got = law.delta(
                    "known-issues", issues(issue("BA9", correctness=old)), issues(issue("BA9", correctness=new))
                )
                (line,) = subs(got)
                self.assertTrue(line.startswith("BA9: correctness"), line)

    def test_opened_changed_is_named(self):
        got = law.delta("known-issues", issues(issue("BA9")), issues(issue("BA9", opened="2026-10-01")))
        (line,) = subs(got)
        self.assertTrue(line.startswith("BA9: opened"), line)
        self.assertIn("2026-11-01", line)
        self.assertIn("2026-10-01", line)

    def test_the_other_kinds_keep_their_one_liner(self):
        self.assertIsInstance(law.delta("marker", "S1.1c-1\n", "S1.1c-2\n"), str)


class GoMod(unittest.TestCase):
    BASE = (
        "module example.com/m\n\ngo 1.27.0\n\ntoolchain go1.27.3\n\n"
        "require example.com/single v1.0.0\n\n"
        "require (\n\texample.com/a v1.0.0\n\texample.com/b v1.2.0 // indirect\n)\n\n"
        "tool example.com/t/cmd\n"
    )

    def gomod_delta(self, new: str) -> str:
        return law.delta("gomod", self.BASE, new)

    def test_gomod_is_a_kind(self):
        self.assertIn("gomod", law.KINDS)

    def test_unchanged(self):
        self.assertEqual(self.gomod_delta(self.BASE), "")

    def test_a_single_require_bumped(self):
        self.assertEqual(
            self.gomod_delta(self.BASE.replace("single v1.0.0", "single v1.1.0")), "example.com/single v1.0.0 → v1.1.0"
        )

    def test_a_block_require_bumped(self):
        self.assertEqual(self.gomod_delta(self.BASE.replace("a v1.0.0", "a v2.0.0")), "example.com/a v1.0.0 → v2.0.0")

    def test_an_indirect_require_bumped(self):
        self.assertEqual(self.gomod_delta(self.BASE.replace("b v1.2.0", "b v1.3.0")), "example.com/b v1.2.0 → v1.3.0")

    def test_a_require_added_in_the_block(self):
        new = self.BASE.replace(
            "\texample.com/a v1.0.0\n", "\texample.com/a v1.0.0\n\texample.com/c v0.1.0 // indirect\n"
        )
        self.assertEqual(self.gomod_delta(new), "+require example.com/c v0.1.0")

    def test_a_require_removed(self):
        self.assertEqual(
            self.gomod_delta(self.BASE.replace("require example.com/single v1.0.0\n\n", "")),
            "−require example.com/single",
        )

    def test_a_replace_added(self):
        self.assertEqual(
            self.gomod_delta(self.BASE + "\nreplace example.com/a => ../a\n"), "+replace example.com/a => ../a"
        )

    def test_a_tool_added(self):
        new = self.BASE + "tool golang.org/x/vuln/cmd/govulncheck\n"
        self.assertEqual(self.gomod_delta(new), "+tool golang.org/x/vuln/cmd/govulncheck")

    def test_the_toolchain_line(self):
        self.assertEqual(self.gomod_delta(self.BASE.replace("go1.27.3", "go1.27.4")), "toolchain go1.27.3 → go1.27.4")

    def test_the_go_line(self):
        self.assertEqual(self.gomod_delta(self.BASE.replace("go 1.27.0", "go 1.27.1")), "go 1.27.0 → 1.27.1")


if __name__ == "__main__":
    unittest.main()
