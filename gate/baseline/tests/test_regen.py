"""The regen tool's classifier, its file format and its all-or-nothing write.

Every case runs on synthetic baseline text built here, never on the committed baselines. An output is the canonical
JSON text playback.AppendEvent writes; each one here carries its `ts` both as an attribute and at the top level, so a
timestamp drift reads as one whichever of the two the classifier looks at. A value change moves `scope` only.

`main` is driven through three module-level seams, patched per test: `REPO` (the repository root it works in),
`run_tier1(repo) -> int` (step 1's gate exit code) and `fresh_run(repo, out_dir) -> int` (step 2: the fresh files
written into `out_dir`, and the `go test` exit code).
"""

import contextlib
import hashlib
import io
import json
import os
import re
import shutil
import subprocess
import tempfile
import unittest
from unittest import mock

from gate.baseline import regen
from gate.baseline.regen import Baseline, Block, Verdict

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
SPEC = "docs/language/SPEC.md"
BASELINE_DIR = "conformance/baseline"

GROUPED_KEYS = "10-grouped-keys.cep"
PARAMS_AND_QUOTING = "09-params-and-quoting.cep"
ADMIN_SCOPE_GRANT = "AdminScopeGrant"
HIGH_RISK = "HighRisk"
SHA_A = "a" * 64
SHA_B = "b" * 64
REV = 9
ZERO = (("errored", 0), ("key_errors", 0), ("late", 0), ("panics", 0))
LATE = (("errored", 0), ("key_errors", 0), ("late", 1), ("panics", 0))
KEY_1, KEY_2, KEY_3 = "1" * 64, "2" * 64, "3" * 64

# The seams `main` is driven through, with the signatures this file calls them by.
SEAMS = {
    "REPO": "REPO: str, the repository root main reads conformance/baseline/ and SPEC.md under",
    "run_tier1": "run_tier1(repo: str) -> int, step 1: the two-row gate's exit code",
    "fresh_run": "fresh_run(repo: str, out_dir: str) -> int, step 2: TestBaseline with -args -baseline-write=out_dir",
}


def output_json(user: str, ts: str = "2026-01-01T10:00:00Z", scope: str = "admin") -> str:
    attrs = f'{{"scope":"{scope}","tenantId":"t1","ts":"{ts}","userId":"{user}"}}'
    return f'{{"attrs":{attrs},"stream":"GrantAlerts","ts":"{ts}"}}'


ALICE = output_json("alice", "2026-01-01T10:00:00Z")
BOB = output_json("bob", "2026-01-01T10:01:00Z")
CAROL = output_json("carol", "2026-01-01T10:02:00Z")


def block(
    ordinal: int, key: str, *outputs: str, rule: str = ADMIN_SCOPE_GRANT, file: str = GROUPED_KEYS, counts=ZERO
) -> Block:
    return Block(file=file, rule=rule, ordinal=ordinal, key=key, outputs=tuple(outputs), counts=counts)


def baseline(*blocks: Block, file: str = GROUPED_KEYS, sha: str = SHA_A, rev: int = REV, fmt: int = 1) -> Baseline:
    return Baseline(file=file, format=fmt, source_sha256=sha, spec_rev=rev, blocks=tuple(blocks))


def by_file(*baselines: Baseline) -> dict[str, Baseline]:
    return {b.file: b for b in baselines}


def verdict(b: Block, cls: str, recorded: bool) -> Verdict:
    return Verdict(file=b.file, rule=b.rule, ordinal=b.ordinal, key=b.key, cls=cls, recorded=recorded)


def counts_json(counts) -> str:
    return "{" + ",".join(f'"{name}":{value}' for name, value in counts) + "}"


def block_line(b: Block) -> str:
    """The baseline file's block line: keys sorted, no spaces, each output as the line holds it."""
    outputs = ",".join(b.outputs)
    return (
        f'{{"block":{b.ordinal},"counts":{counts_json(b.counts)},"key":"{b.key}",'
        f'"outputs":[{outputs}],"rule":"{b.rule}"}}\n'
    )


def baseline_text(b: Baseline) -> str:
    """The baseline file: the header, then one line per block, one `\\n` per line."""
    header = f'{{"file":"{b.file}","format":{b.format},"source_sha256":"{b.source_sha256}","spec_rev":{b.spec_rev}}}\n'
    return header + "".join(block_line(x) for x in b.blocks)


# A file holding what the format must carry through: an empty output list, a non-zero count, a float, a null, a
# boolean and an int among an output's attributes.
ODD = '{"attrs":{"flag":true,"n":-3,"note":null,"risk":0.75,"ts":"2026-01-01T00:00:01.001Z"},"stream":"S"}'
SAMPLE = baseline(
    block(1, KEY_1, ALICE),
    block(2, KEY_2),
    block(3, KEY_3, ODD, BOB, counts=(("errored", 0), ("key_errors", 2), ("late", 0), ("panics", 0))),
)
SAMPLE_TEXT = (
    f'{{"file":"{GROUPED_KEYS}","format":1,"source_sha256":"{SHA_A}","spec_rev":9}}\n'
    f'{{"block":1,"counts":{{"errored":0,"key_errors":0,"late":0,"panics":0}},"key":"{KEY_1}","outputs":[{ALICE}],'
    f'"rule":"{ADMIN_SCOPE_GRANT}"}}\n'
    f'{{"block":2,"counts":{{"errored":0,"key_errors":0,"late":0,"panics":0}},"key":"{KEY_2}","outputs":[],'
    f'"rule":"{ADMIN_SCOPE_GRANT}"}}\n'
    f'{{"block":3,"counts":{{"errored":0,"key_errors":2,"late":0,"panics":0}},"key":"{KEY_3}","outputs":[{ODD},{BOB}],'
    f'"rule":"{ADMIN_SCOPE_GRANT}"}}\n'
)


class Format(unittest.TestCase):
    def test_the_sample_text_is_the_helpers_text(self):
        self.assertEqual(baseline_text(SAMPLE), SAMPLE_TEXT)  # a guard on this file's own helpers

    def test_render_writes_the_header_then_one_line_per_block(self):
        self.assertEqual(regen.render(SAMPLE), SAMPLE_TEXT)

    def test_parse_reads_the_header_and_every_block(self):
        self.assertEqual(regen.parse(SAMPLE_TEXT), SAMPLE)

    def test_parse_then_render_is_byte_for_byte(self):
        self.assertEqual(regen.render(regen.parse(SAMPLE_TEXT)), SAMPLE_TEXT)

    def test_a_malformed_line_is_a_value_error(self):
        header = SAMPLE_TEXT.split("\n")[0] + "\n"
        cases = {
            "a header that is not JSON": "not json\n" + SAMPLE_TEXT.split("\n", 1)[1],
            "a header without its format": f'{{"file":"{GROUPED_KEYS}","source_sha256":"{SHA_A}","spec_rev":9}}\n',
            "a block line cut short": header + '{"block":1,"counts":{"errored":0\n',
            "a block line without its key": header
            + block_line(block(1, KEY_1, ALICE)).replace(
                f'"key":"{KEY_1}",',
                "",
            ),
            "a block line that is a list": header + "[1,2]\n",
        }
        for name, bad in cases.items():
            with self.subTest(name), self.assertRaises(ValueError):
                regen.parse(bad)


class Classify(unittest.TestCase):
    def classify(self, old: dict, new: dict, *, rev: int = REV, accept: tuple[str, ...] = ()) -> list[Verdict]:
        return regen.classify(old, new, rev, frozenset(accept))

    def test_no_change_gives_no_verdict(self):
        old = by_file(baseline(block(1, KEY_1, ALICE, BOB), block(2, KEY_2)))
        self.assertEqual(self.classify(old, dict(old)), [])

    def test_a_format_other_than_1_is_refused_as_format_change(self):
        new = baseline(block(1, KEY_1, ALICE))
        verdicts = self.classify(by_file(baseline(block(1, KEY_1, ALICE), fmt=2)), by_file(new))
        self.assertTrue(verdicts, "a stored format 2 gives a verdict even with every block equal")
        self.assertEqual({(v.file, v.cls, v.recorded) for v in verdicts}, {(GROUPED_KEYS, "format-change", False)})

    def test_a_new_key_is_recorded_as_additive(self):
        added = block(2, KEY_2, CAROL)
        verdicts = self.classify(
            by_file(baseline(block(1, KEY_1, ALICE))), by_file(baseline(block(1, KEY_1, ALICE), added, sha=SHA_B))
        )
        self.assertEqual(verdicts, [verdict(added, "additive-new-block", True)])

    def test_a_file_only_in_the_new_run_is_additive_for_each_block(self):
        first, second = (
            block(1, KEY_1, ALICE, file=PARAMS_AND_QUOTING, rule=HIGH_RISK),
            block(2, KEY_2, file=PARAMS_AND_QUOTING, rule=HIGH_RISK),
        )
        new = by_file(baseline(block(1, KEY_3, ALICE)), baseline(first, second, file=PARAMS_AND_QUOTING))
        verdicts = self.classify(by_file(baseline(block(1, KEY_3, ALICE))), new)
        self.assertEqual(
            verdicts, [verdict(first, "additive-new-block", True), verdict(second, "additive-new-block", True)]
        )

    def test_a_gone_key_with_the_source_changed_is_recorded_as_removed(self):
        gone = block(2, KEY_2, CAROL)
        verdicts = self.classify(
            by_file(baseline(block(1, KEY_1, ALICE), gone)), by_file(baseline(block(1, KEY_1, ALICE), sha=SHA_B))
        )
        self.assertEqual(verdicts, [verdict(gone, "block-removed", True)])

    def test_a_file_only_in_the_old_baseline_is_removed_for_each_block(self):
        first, second = (
            block(1, KEY_1, ALICE, file=PARAMS_AND_QUOTING, rule=HIGH_RISK),
            block(2, KEY_2, BOB, file=PARAMS_AND_QUOTING, rule=HIGH_RISK),
        )
        old = by_file(baseline(block(1, KEY_3, ALICE)), baseline(first, second, file=PARAMS_AND_QUOTING))
        verdicts = self.classify(old, by_file(baseline(block(1, KEY_3, ALICE))))
        self.assertEqual(verdicts, [verdict(first, "block-removed", True), verdict(second, "block-removed", True)])

    def test_a_gone_key_with_the_source_unchanged_is_refused_as_vanished(self):
        gone = block(2, KEY_2, CAROL)
        verdicts = self.classify(
            by_file(baseline(block(1, KEY_1, ALICE), gone)),
            by_file(baseline(block(1, KEY_1, ALICE))),
        )
        self.assertEqual(verdicts, [verdict(gone, "block-vanished", False)])

    def test_another_number_of_outputs_is_refused_as_count_change(self):
        new = block(1, KEY_1, ALICE, BOB, CAROL)
        verdicts = self.classify(by_file(baseline(block(1, KEY_1, ALICE, BOB))), by_file(baseline(new)))
        self.assertEqual(verdicts, [verdict(new, "count-change", False)])

    def test_the_same_outputs_in_another_order_are_refused_as_ordering_change(self):
        new = block(1, KEY_1, BOB, ALICE, CAROL)
        verdicts = self.classify(by_file(baseline(block(1, KEY_1, ALICE, BOB, CAROL))), by_file(baseline(new)))
        self.assertEqual(verdicts, [verdict(new, "ordering-change", False)])

    def test_a_moved_ts_is_refused_as_timestamp_drift(self):
        new = block(1, KEY_1, ALICE, output_json("bob", "2026-01-01T10:01:00.001Z"))
        verdicts = self.classify(by_file(baseline(block(1, KEY_1, ALICE, BOB))), by_file(baseline(new)))
        self.assertEqual(verdicts, [verdict(new, "timestamp-drift", False)])

    def test_the_same_outputs_with_other_counts_are_refused_as_drop_change(self):
        new = block(1, KEY_1, ALICE, counts=LATE)
        verdicts = self.classify(by_file(baseline(block(1, KEY_1, ALICE))), by_file(baseline(new)))
        self.assertEqual(verdicts, [verdict(new, "drop-change", False)])

    def spec_rev_case(self, accept: tuple[str, ...], *, rev: int = REV + 1) -> tuple[Block, list[Verdict]]:
        """Output 2 of block 2 changes `scope` only; SPEC's rev is `rev`, every header's REV."""
        new = block(2, KEY_2, ALICE, output_json("bob", "2026-01-01T10:01:00Z", scope="admin:all"))
        old = by_file(baseline(block(1, KEY_1, ALICE), block(2, KEY_2, ALICE, BOB)))
        return new, self.classify(old, by_file(baseline(block(1, KEY_1, ALICE), new)), rev=rev, accept=accept)

    def test_a_spec_rev_named_by_its_block_is_recorded(self):
        new, verdicts = self.spec_rev_case((f"{PARAMS_AND_QUOTING}", f"{GROUPED_KEYS}:{ADMIN_SCOPE_GRANT}:2"))
        self.assertEqual(verdicts, [verdict(new, "spec-rev", True)])

    def test_a_spec_rev_named_by_its_file_is_recorded(self):
        new, verdicts = self.spec_rev_case((GROUPED_KEYS,))
        self.assertEqual(verdicts, [verdict(new, "spec-rev", True)])

    def test_a_spec_rev_not_named_is_refused_as_value_change(self):
        new, verdicts = self.spec_rev_case(())
        self.assertEqual(verdicts, [verdict(new, "value-change", False)])

    def test_a_spec_rev_named_by_another_block_or_file_is_refused_as_value_change(self):
        for accept in [
            (f"{GROUPED_KEYS}:{ADMIN_SCOPE_GRANT}:1",),
            (f"{GROUPED_KEYS}:{HIGH_RISK}:2",),
            (PARAMS_AND_QUOTING,),
            (f"{PARAMS_AND_QUOTING}:{ADMIN_SCOPE_GRANT}:2",),
        ]:
            with self.subTest(accept=accept):
                new, verdicts = self.spec_rev_case(accept)
                self.assertEqual(verdicts, [verdict(new, "value-change", False)])

    def test_a_value_change_with_an_unchanged_rev_is_refused_even_when_named(self):
        for accept in [(), (GROUPED_KEYS,), (f"{GROUPED_KEYS}:{ADMIN_SCOPE_GRANT}:2",)]:
            with self.subTest(accept=accept):
                new, verdicts = self.spec_rev_case(accept, rev=REV)
                self.assertEqual(verdicts, [verdict(new, "value-change", False)])

    def test_the_first_matching_row_wins(self):
        named = (GROUPED_KEYS,)
        drift_and_value = output_json("bob", "2026-01-01T10:01:00.001Z", scope="admin:all")
        cases = [
            ("count and drops: count-change", block(1, KEY_1, ALICE, BOB, CAROL, counts=LATE), "count-change"),
            ("order and drops: ordering-change", block(1, KEY_1, BOB, ALICE, counts=LATE), "ordering-change"),
            (
                "ts, a named value and drops: timestamp-drift",
                block(1, KEY_1, ALICE, drift_and_value, counts=LATE),
                "timestamp-drift",
            ),
        ]
        for name, new, cls in cases:
            with self.subTest(name):
                verdicts = self.classify(
                    by_file(baseline(block(1, KEY_1, ALICE, BOB))), by_file(baseline(new)), rev=REV + 1, accept=named
                )
                self.assertEqual(verdicts, [verdict(new, cls, False)])
        with self.subTest("format 2 and a count change: format-change"):
            verdicts = self.classify(
                by_file(baseline(block(1, KEY_1, ALICE), fmt=2)), by_file(baseline(block(1, KEY_1, ALICE, BOB)))
            )
            self.assertTrue(verdicts)
            self.assertEqual({(v.cls, v.recorded) for v in verdicts}, {("format-change", False)})

    def test_blocks_are_paired_by_the_full_key_text(self):
        # Two blocks of one rule with equal keys: the Go side writes the second as `<k>#2`; only that one changed.
        twin = KEY_1 + "#2"
        new = block(2, twin, ALICE, BOB)
        verdicts = self.classify(
            by_file(baseline(block(1, KEY_1, ALICE), block(2, twin, ALICE))),
            by_file(baseline(block(1, KEY_1, ALICE), new)),
        )
        self.assertEqual(verdicts, [verdict(new, "count-change", False)])

    def test_blocks_are_paired_by_key_never_by_ordinal(self):
        # A block written first shifts every ordinal by one; only the new key gives a verdict.
        added = block(1, KEY_3, CAROL)
        old = by_file(baseline(block(1, KEY_1, ALICE), block(2, KEY_2, BOB)))
        new = by_file(baseline(added, block(2, KEY_1, ALICE), block(3, KEY_2, BOB), sha=SHA_B))
        self.assertEqual(self.classify(old, new), [verdict(added, "additive-new-block", True)])

    def test_verdicts_are_sorted_by_file_then_ordinal_then_key(self):
        o10 = baseline(block(1, KEY_1, ALICE), block(2, KEY_2, ALICE))
        o09 = baseline(block(1, KEY_1, ALICE, file=PARAMS_AND_QUOTING, rule=HIGH_RISK), file=PARAMS_AND_QUOTING)
        n10 = baseline(block(1, KEY_1, ALICE, BOB), block(2, KEY_2, BOB, ALICE), sha=SHA_A)
        n09 = baseline(
            block(1, KEY_1, ALICE, file=PARAMS_AND_QUOTING, rule=HIGH_RISK),
            block(2, KEY_3, CAROL, file=PARAMS_AND_QUOTING, rule=HIGH_RISK),
            file=PARAMS_AND_QUOTING,
            sha=SHA_B,
        )
        verdicts = self.classify(by_file(o10, o09), by_file(n10, n09))
        self.assertEqual(
            [(v.file, v.ordinal, v.key, v.cls) for v in verdicts],
            [
                (PARAMS_AND_QUOTING, 2, KEY_3, "additive-new-block"),
                (GROUPED_KEYS, 1, KEY_1, "count-change"),
                (GROUPED_KEYS, 2, KEY_2, "count-change"),
            ],
        )


class Main(unittest.TestCase):
    """Steps 1-4 on a temporary repository holding SPEC.md and conformance/baseline/, the gate and Go stubbed."""

    def setUp(self):
        missing = [signature for name, signature in SEAMS.items() if not hasattr(regen, name)]
        if missing:
            self.fail("gate/baseline/regen.py has no seam for the tests: " + "; ".join(missing))
        tmp = tempfile.TemporaryDirectory(prefix="regen-")
        self.addCleanup(tmp.cleanup)
        self.repo = os.path.realpath(tmp.name)
        os.makedirs(os.path.join(self.repo, "docs", "language"))
        shutil.copy(os.path.join(REPO, SPEC), os.path.join(self.repo, SPEC))
        with open(os.path.join(REPO, SPEC), encoding="utf-8") as f:
            self.rev = int(re.search(r"rev (\d+) \(", f.read()).group(1))
        self.dir = os.path.join(self.repo, BASELINE_DIR)
        os.makedirs(self.dir)
        self.tier1, self.fresh, self.fresh_calls = 0, {}, []
        self.fresh_code = 0
        self.enterContext(mock.patch.object(regen, "REPO", self.repo))
        self.enterContext(mock.patch.object(regen, "run_tier1", lambda repo: self.tier1))
        self.enterContext(mock.patch.object(regen, "fresh_run", self.fake_fresh_run))

    def fake_fresh_run(self, repo: str, out_dir: str) -> int:
        self.fresh_calls.append(repo)
        for name, body in self.fresh.items():
            with open(os.path.join(out_dir, name), "w", encoding="utf-8") as f:
                f.write(body)
        return self.fresh_code

    def store(self, *baselines: Baseline) -> None:
        for b in baselines:
            with open(os.path.join(self.dir, b.file + ".jsonl"), "w", encoding="utf-8") as f:
                f.write(baseline_text(b))
        with open(os.path.join(self.dir, "README.md"), "w", encoding="utf-8") as f:
            f.write("the class table\n")

    def fresh_files(self, *baselines: Baseline) -> None:
        self.fresh = {b.file + ".jsonl": baseline_text(b) for b in baselines}

    def snapshot(self) -> dict[str, bytes]:
        found = {}
        for name in sorted(os.listdir(self.dir)):
            with open(os.path.join(self.dir, name), "rb") as f:
                found[name] = f.read()
        return found

    def main(self, *argv: str) -> tuple[int, str]:
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf), contextlib.redirect_stderr(buf):
            code = regen.main(list(argv))
        return code, buf.getvalue()

    def old_and_new(self) -> tuple[Baseline, Baseline]:
        return baseline(block(1, KEY_1, ALICE), rev=self.rev), baseline(block(1, KEY_1, ALICE, BOB), rev=self.rev)

    def test_tier1_red_is_refused_before_the_fresh_run(self):
        old, new = self.old_and_new()
        self.store(old)
        self.fresh_files(new)
        self.tier1 = 1
        before = self.snapshot()
        code, printed = self.main()
        self.assertEqual(code, 1, printed)
        self.assertIn("refused: Tier 1 is red", printed)
        self.assertEqual(self.fresh_calls, [], "the fresh run starts only after Tier 1 is green")
        self.assertEqual(self.snapshot(), before)

    def test_a_failed_fresh_run_is_refused(self):
        old, _ = self.old_and_new()
        self.store(old)
        self.fresh_code = 1
        before = self.snapshot()
        code, printed = self.main()
        self.assertEqual(code, 1, printed)
        self.assertIn("refused: the fresh run failed", printed)
        self.assertEqual(self.snapshot(), before)

    def test_one_refused_block_writes_nothing(self):
        # 09 gains a block (recorded on its own), 10's block 1 gains an output (refused): nothing is written.
        o09 = baseline(
            block(1, KEY_2, ALICE, file=PARAMS_AND_QUOTING, rule=HIGH_RISK), file=PARAMS_AND_QUOTING, rev=self.rev
        )
        n09 = baseline(
            block(1, KEY_2, ALICE, file=PARAMS_AND_QUOTING, rule=HIGH_RISK),
            block(2, KEY_3, CAROL, file=PARAMS_AND_QUOTING, rule=HIGH_RISK),
            file=PARAMS_AND_QUOTING,
            sha=SHA_B,
        )
        old, new = self.old_and_new()
        self.store(old, o09)
        self.fresh_files(new, baseline(*n09.blocks, file=PARAMS_AND_QUOTING, sha=SHA_B, rev=self.rev))
        before = self.snapshot()
        code, printed = self.main()
        self.assertEqual(code, 1, printed)
        self.assertIn("count-change", printed)
        self.assertIn("additive-new-block", printed, "every block is printed with its class, the recorded ones too")
        self.assertEqual(self.snapshot(), before)

    def test_every_block_recorded_copies_the_fresh_files(self):
        old = baseline(block(1, KEY_1, ALICE), rev=self.rev)
        new = baseline(block(1, KEY_1, ALICE), block(2, KEY_2, CAROL), sha=SHA_B, rev=self.rev)
        self.store(old)
        self.fresh_files(new)
        readme = self.snapshot()["README.md"]
        code, printed = self.main()
        self.assertEqual(code, 0, printed)
        self.assertIn("additive-new-block", printed)
        self.assertEqual(self.snapshot(), {GROUPED_KEYS + ".jsonl": baseline_text(new).encode(), "README.md": readme})

    def test_no_difference_prints_no_change(self):
        old = baseline(block(1, KEY_1, ALICE, BOB), block(2, KEY_2), rev=self.rev)
        self.store(old)
        self.fresh_files(old)
        before = self.snapshot()
        code, printed = self.main()
        self.assertEqual(code, 0, printed)
        self.assertIn("no change", printed)
        self.assertEqual(self.snapshot(), before)

    def test_a_spec_rev_is_recorded_only_when_accepted(self):
        old = baseline(block(1, KEY_1, ALICE, BOB), rev=self.rev - 1)
        new = baseline(
            block(1, KEY_1, ALICE, output_json("bob", "2026-01-01T10:01:00Z", scope="admin:all")),
            rev=self.rev,
        )
        self.store(old)
        self.fresh_files(new)
        before = self.snapshot()
        token = f"{GROUPED_KEYS}:{ADMIN_SCOPE_GRANT}:1"
        with self.subTest("not named: refused, its ACCEPT token printed"):
            code, printed = self.main()
            self.assertEqual(code, 1, printed)
            self.assertIn("value-change", printed)
            self.assertIn(token, printed)
            self.assertEqual(self.snapshot(), before)
        with self.subTest("named: recorded"):
            code, printed = self.main("--accept", token)
            self.assertEqual(code, 0, printed)
            self.assertIn("spec-rev", printed)
            self.assertEqual(self.snapshot()[GROUPED_KEYS + ".jsonl"], baseline_text(new).encode())


class Parse(unittest.TestCase):
    def test_counts_that_are_not_integers_are_a_value_error(self):
        # parse promises a ValueError on a malformed line; a count that is an object raises TypeError, and a count
        # written as a string or a fraction is silently turned into an int.
        header = baseline_text(baseline()).split("\n")[0] + "\n"
        good = block_line(block(1, KEY_1, ALICE))
        cases = {
            "a count that is an object": good.replace('"late":0', '"late":{"n":1}'),
            "a count that is a string": good.replace('"late":0', '"late":"1"'),
            "a count that is a fraction": good.replace('"late":0', '"late":1.5'),
            "a count that is a bool": good.replace('"late":0', '"late":true'),
        }
        for name, bad in cases.items():
            with self.subTest(name), self.assertRaises(ValueError):
                regen.parse(header + bad)

    def test_a_key_written_twice_in_one_file_is_a_value_error(self):
        # Keys are unique within a file (equal keys take #2, #3, …); a file holding one key twice cannot be paired by
        # key, and classify keeps only the last of the two.
        with self.assertRaises(ValueError):
            regen.parse(baseline_text(baseline(block(1, KEY_1, ALICE), block(2, KEY_1, BOB))))


class MainRefusals(unittest.TestCase):
    # Main's harness, borrowed method by method so that Main's own tests do not run twice from here.
    setUp = Main.setUp
    fake_fresh_run = Main.fake_fresh_run
    store = Main.store
    fresh_files = Main.fresh_files
    snapshot = Main.snapshot
    main = Main.main

    def test_a_stored_block_sharing_its_key_is_never_dropped_silently(self):
        # The stored file holds KEY_1 twice (block 1: ALICE, block 2: BOB); the fresh run holds KEY_1 once (BOB). The
        # first stored block is gone, yet no verdict names it and the tool writes the fresh file over it, exit 0.
        old = baseline(block(1, KEY_1, ALICE), block(2, KEY_1, BOB), rev=self.rev)
        new = baseline(block(1, KEY_1, BOB), rev=self.rev)
        self.store(old)
        self.fresh_files(new)
        before = self.snapshot()
        code, printed = self.main()
        self.assertNotEqual(code, 0, f"a stored block vanished without a verdict and the tool recorded:\n{printed}")
        self.assertEqual(self.snapshot(), before, "a refused run writes nothing")

    def test_a_file_only_in_the_old_run_whose_source_is_unchanged_is_refused(self):
        # A key gone while the file's source_sha256 did not change is block-vanished, refused (a tool fault).
        # classify must not read a file absent from the fresh run as "its source is gone" without looking: here the
        # corpus file is still there, byte for byte the one the stored header hashes, so recording block-removed and
        # deleting the stored baseline would be wrong.
        corpus = os.path.join(self.repo, "docs", "language", "examples")
        os.makedirs(corpus, exist_ok=True)
        src = b"language cep/0.1;\n"
        with open(os.path.join(corpus, GROUPED_KEYS), "wb") as f:
            f.write(src)
        sha = hashlib.sha256(src).hexdigest()
        old = baseline(block(1, KEY_1, ALICE), sha=sha, rev=self.rev)
        self.store(old)
        self.fresh_files()  # the fresh run wrote nothing for GROUPED_KEYS
        before = self.snapshot()
        code, printed = self.main()
        self.assertNotEqual(code, 0, f"the stored baseline of a corpus file still there was removed:\n{printed}")
        self.assertNotIn("block-removed", printed)
        self.assertEqual(self.snapshot(), before, "a refused run writes nothing")

    def test_the_printed_accept_token_is_offered_only_when_it_can_record(self):
        # A value change under an unchanged SPEC rev can never be a spec-rev (the rev must be above the header's), yet
        # the tool prints "to accept it as a SPEC revision's change: ACCEPT <token>"; following it refuses again.
        old = baseline(block(1, KEY_1, ALICE, BOB), rev=self.rev, sha=SHA_A)
        new = baseline(
            block(1, KEY_1, ALICE, output_json("bob", "2026-01-01T10:01:00Z", scope="admin:all")),
            rev=self.rev,
        )
        self.store(old)
        self.fresh_files(new)
        token = f"{GROUPED_KEYS}:{ADMIN_SCOPE_GRANT}:1"
        code, printed = self.main()
        self.assertEqual(code, 1, printed)
        # the witness
        self.assertIn(
            f"value-change {GROUPED_KEYS} rule {ADMIN_SCOPE_GRANT} block 1 key {KEY_1[:12]}: REFUSED",
            printed,
        )
        self.assertNotIn(token, printed)


class RunTier1(unittest.TestCase):
    def test_a_tier1_row_missing_from_the_registry_is_refused(self):
        # run_tier1 keeps the registry's rows whose id is a Tier-1 row and runs the gate on them; a Tier-1 row renamed
        # or dropped from the registry would be silently left out, and the gate would run green on the one row left.
        # Here the registry holds `conformance` only (no `semantics`) and the gate's run (stubbed) exits 0: Tier 1 is
        # not green, since one of its rows never ran.
        with open(os.path.join(REPO, "gate", "registry.json"), encoding="utf-8") as f:
            registry = json.load(f)
        registry["rows"] = [r for r in registry["rows"] if r["id"] != "semantics"]
        with tempfile.TemporaryDirectory(prefix="regen-bk-") as repo:
            os.makedirs(os.path.join(repo, "gate"))
            with open(os.path.join(repo, "gate", "registry.json"), "w", encoding="utf-8") as f:
                json.dump(registry, f)
            done = subprocess.CompletedProcess(args=[], returncode=0)
            with mock.patch.object(regen.subprocess, "run", return_value=done):
                code = regen.run_tier1(repo)
        self.assertNotEqual(code, 0, "Tier 1 ran without its semantics row and read green")


if __name__ == "__main__":
    unittest.main()
