"""The canary's summary.

The seam as these tests read it: `summary.render(*, candidate, error, needs, records, pins, breaks) ->
(markdown, exit_code)` — `candidate` the Candidate or None when the candidate job wrote none; `error`
candidate/error.txt's text or None; `needs` the parsed `toJSON(needs)`; `records` maps each T4 job to its records (a
job absent: its artifact is missing); `pins` and `breaks` the sort's lines.
"""

import unittest

from gate.canary.candidate import Candidate, Upgrade
from gate.canary.tests.support import JOBS, needs_of

BUILD = "build 20261026 → 20261110"
TODAY = (
    Upgrade("python", "3.15.2", "3.15.2", BUILD),
    Upgrade("python-floor", "3.12.16", "3.12.16", BUILD),
    Upgrade("ruff", "0.17.3", "0.17.5"),
)
RATE = "ruff: GitHub's rate limit (5000/h) is spent until 2026-11-13T20:00:00Z"


def green_records() -> dict:
    return {job: [{"id": f"{job}-row", "job": job, "verdict": "pass", "reason": "ok"}] for job in JOBS}


class Summary(unittest.TestCase):
    def setUp(self) -> None:
        from gate.canary import summary  # imported per test: a missing module fails each test by name

        self.summary = summary

    def render(self, *, candidate=None, error=None, needs=None, records=None, pins=(), breaks=()):
        return self.summary.render(
            candidate=candidate,
            error=error,
            needs=needs if needs is not None else needs_of(),
            records=records if records is not None else green_records(),
            pins=list(pins),
            breaks=list(breaks),
        )

    def test_upgrades_first_line_and_green(self):
        text, code = self.render(candidate=Candidate({}, TODAY))
        self.assertEqual(
            text.splitlines()[0],
            "Upgrades: python 3.15.2 (build 20261026 → 20261110), python-floor 3.12.16 (build 20261026 → 20261110), "
            "ruff 0.17.3 → 0.17.5",
        )
        self.assertEqual(code, 0)

    def test_no_upgrades_is_named_none(self):
        # A candidate equal to the pins.
        text, code = self.render(candidate=Candidate({}, ()))
        self.assertEqual(text.splitlines()[0], "Upgrades: none")
        self.assertEqual(code, 0)
        self.assertNotIn("Suppression tables not re-measured", text)

    def test_summary_quotes_the_candidate_error(self):
        # A failed candidate job reads as unknown with its reason, and is a break.
        text, code = self.render(error=RATE + "\n", needs=needs_of("failure"), records={})
        self.assertEqual(text.splitlines()[0], f"Upgrades: unknown — the candidate job failure: {RATE}")
        self.assertIn("canary: the candidate job ended failure", text)
        self.assertEqual(code, 1)

    def test_candidate_job_failure_without_an_error_file_is_still_upgrades_unknown(self):
        text, code = self.render(needs=needs_of("cancelled"), records={})
        self.assertTrue(text.splitlines()[0].startswith("Upgrades: unknown — the candidate job cancelled"), text)
        self.assertIn("canary: the candidate job ended cancelled", text)
        self.assertEqual(code, 1)

    def test_missing_records_artifact_is_a_break(self):
        records = green_records()
        del records["proofs"]
        text, code = self.render(candidate=Candidate({}, ()), needs=needs_of(proofs="failure"), records=records)
        self.assertEqual(text.splitlines()[0], "Upgrades: none")
        self.assertIn("canary: no records from job proofs", text)
        self.assertEqual(code, 1)

    def test_ruff_upgrade_names_the_suppression_tables(self):
        # A ruff upgrade says the suppression tables were not re-measured.
        text, _ = self.render(candidate=Candidate({}, (Upgrade("ruff", "0.17.3", "0.17.5"),)))
        self.assertIn("Suppression tables not re-measured (test_suppressions.py holds them as data)", text)

    def test_golangci_upgrade_names_the_suppression_tables(self):
        text, _ = self.render(candidate=Candidate({}, (Upgrade("golangci-lint", "v2.15.0", "v2.15.1"),)))
        self.assertIn("Suppression tables not re-measured", text)

    def test_python_only_upgrade_does_not_name_the_suppression_tables(self):
        text, _ = self.render(candidate=Candidate({}, TODAY[:2]))
        self.assertNotIn("Suppression tables not re-measured", text)

    def test_sections_in_order_and_a_break_exits_1(self):
        cand = Candidate({}, TODAY[2:], ("golangci-lint v2.16.0",))
        pin = "gate.toolchain.tests.test_manifest.RealPins.test_ruff_version"
        text, code = self.render(candidate=cand, pins=[pin], breaks=["ruff: gate/x.py:3:1: E999 new rule"])
        lines = text.splitlines()
        self.assertTrue(lines[0].startswith("Upgrades: ruff 0.17.3 → 0.17.5"), lines)
        at = {
            word: next(i for i, line in enumerate(lines) if line.startswith(word))
            for word in ("New lines (not tried):", "Pins to update:", "Breaks:")
        }
        self.assertLess(at["New lines (not tried):"], at["Pins to update:"])
        self.assertLess(at["Pins to update:"], at["Breaks:"])
        self.assertIn("golangci-lint v2.16.0", lines[at["New lines (not tried):"]])
        self.assertIn(pin, text)
        self.assertIn("E999 new rule", text)
        self.assertEqual(code, 1)

    def test_pins_alone_exit_0(self):
        pin = "gate.toolchain.tests.test_manifest.RealPins.test_ruff_version"
        text, code = self.render(candidate=Candidate({}, TODAY[2:]), pins=[pin])
        self.assertIn("Pins to update:", text)
        self.assertEqual(code, 0)

    def test_first_line_is_upgrades_in_every_outcome(self):
        outcomes = [
            dict(candidate=Candidate({}, TODAY)),
            dict(candidate=Candidate({}, ())),
            dict(error=RATE, needs=needs_of("failure"), records={}),
            dict(needs=needs_of("skipped"), records={}),
            dict(candidate=Candidate({}, TODAY), breaks=["unit: x"]),
        ]
        for i, kwargs in enumerate(outcomes):
            with self.subTest(outcome=i):
                text, _ = self.render(**kwargs)
                self.assertTrue(text.splitlines()[0].startswith("Upgrades: "), text)


PIN = "gate.toolchain.tests.test_manifest.RealPins.test_ruff_version (gate/toolchain/tests/test_manifest.py)"
RUFF = Candidate({}, (Upgrade("ruff", "0.17.3", "0.17.5"),))


def records_of(**verdicts: str) -> dict:
    return {
        job: [{"id": f"{job}-row", "job": job, "verdict": verdicts.get(job, "pass"), "reason": "ok"}] for job in JOBS
    }


# The job rules: a T4 job's `failure` is read from its records (a pin red fails the job, and pins alone exit 0); a T4
# job that failed with every record passing, or ended cancelled or skipped, is a break; a successful candidate job
# that wrote no candidate is `Upgrades: unknown` and a break; sections with nothing read `none`.
class SummaryChoices(unittest.TestCase):
    def setUp(self) -> None:
        from gate.canary import summary

        self.summary = summary

    def render(self, *, candidate=RUFF, error=None, needs=None, records=None, pins=(), breaks=()):
        return self.summary.render(
            candidate=candidate,
            error=error,
            needs=needs if needs is not None else needs_of(),
            records=records if records is not None else records_of(),
            pins=list(pins),
            breaks=list(breaks),
        )

    def test_the_whole_text_of_a_green_run(self):
        got, code = self.render(candidate=Candidate({}, (Upgrade("python", "3.15.2", "3.15.2", "build 1 → 2"),)))
        self.assertEqual(
            got,
            "Upgrades: python 3.15.2 (build 1 → 2)\n\nNew lines (not tried): none\n\nPins to update: none\n\n"
            "Breaks: none\n",
        )
        self.assertEqual(code, 0)

    def test_a_job_failed_by_its_pin_records_alone_exits_0(self):
        got, code = self.render(needs=needs_of(test="failure"), records=records_of(test="fail"), pins=[PIN])
        self.assertIn(f"Pins to update: {PIN}", got)
        self.assertIn("Breaks: none", got)
        self.assertEqual(code, 0)

    def test_a_job_failed_with_every_record_passing_is_a_break(self):
        got, code = self.render(needs=needs_of(lint="failure"))
        self.assertIn("canary: the job lint ended failure with every record passing", got)
        self.assertEqual(code, 1)

    def test_a_cancelled_job_with_records_is_a_break(self):
        got, code = self.render(needs=needs_of(determinism_macos="cancelled"))
        self.assertIn("canary: the job determinism-macos ended cancelled", got)
        self.assertEqual(code, 1)

    def test_an_empty_records_artifact_is_no_records(self):
        recs = records_of()
        recs["proofs"] = []
        got, code = self.render(records=recs)
        self.assertIn("canary: no records from job proofs", got)
        self.assertEqual(code, 1)

    def test_a_successful_candidate_job_with_no_candidate_is_unknown_and_a_break(self):
        got, code = self.render(candidate=None)
        self.assertEqual(got.splitlines()[0], "Upgrades: unknown — the candidate job success: it wrote no candidate")
        self.assertIn("canary: the candidate job wrote no candidate", got)
        self.assertEqual(code, 1)

    def test_a_successful_candidate_job_with_an_error_file_is_unknown_and_a_break(self):
        got, code = self.render(error="ruff: x\n")
        self.assertEqual(got.splitlines()[0], "Upgrades: unknown — the candidate job success: ruff: x")
        self.assertIn("canary: the candidate job ended success and wrote candidate/error.txt", got)
        self.assertNotIn("Suppression tables", got)
        self.assertEqual(code, 1)

    def test_a_missing_error_file_is_named(self):
        got, _ = self.render(candidate=None, needs=needs_of("cancelled"), records={})
        self.assertEqual(got.splitlines()[0], "Upgrades: unknown — the candidate job cancelled: no candidate/error.txt")

    def test_a_multi_line_error_is_one_line(self):
        got, _ = self.render(candidate=None, error="ruff: a\n\nlark: b\n", needs=needs_of("failure"), records={})
        self.assertEqual(got.splitlines()[0], "Upgrades: unknown — the candidate job failure: ruff: a; lark: b")

    def test_the_sorts_breaks_follow_the_job_breaks_in_the_order_given(self):
        got, _ = self.render(needs=needs_of(lint="cancelled"), breaks=["vet: b", "ruff: a"])
        line = next(x for x in got.splitlines() if x.startswith("Breaks: "))
        self.assertEqual(line, "Breaks: canary: the job lint ended cancelled, vet: b, ruff: a")

    def test_the_suppression_note_is_the_last_line(self):
        got, _ = self.render()
        self.assertEqual(
            got.splitlines()[-1], "Suppression tables not re-measured (test_suppressions.py holds them as data)"
        )


if __name__ == "__main__":
    unittest.main()
