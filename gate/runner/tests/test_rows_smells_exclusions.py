"""The smells row's exclusions list (tools/allowlists/smells.json): what an entry drops, its cap, its expiry and its
form, and the green summary line that counts the drops.

The row's world, its fake tools and the report builders are test_rows_smells.py's.
"""

import unittest

from gate.runner.tests.support_rows_smells import (
    FUNLEN,
    GOCYCLO,
    WAIVES_NOTHING,
    World,
    golangci_run,
    issue,
    package,
    size_exclusion,
)


class Exclusions(World):
    def plant(self, *found: dict) -> None:
        self.lint = {"linux": golangci_run(*found), "darwin": golangci_run(*found)}

    def setUp(self) -> None:
        super().setUp()
        pkgs = [package(".", "main.go"), package("internal/p", "p.go"), package("internal/p/sub", "s.go")]
        pkgs.append(package("internal/q", "q.go"))
        self.packages = {"linux": pkgs, "darwin": pkgs}
        self.tracked = ["internal/p/p.go", "internal/p/sub/s.go", "internal/q/q.go", "main.go"]

    def test_an_entry_drops_only_its_package_and_rule(self):
        self.smells = [size_exclusion("internal/p gocyclo")]
        self.plant(
            issue("internal/p/p.go", 3, "gocyclo", GOCYCLO),
            issue("internal/p/p.go", 9, "funlen", FUNLEN),
            issue("internal/q/q.go", 3, "gocyclo", GOCYCLO),
        )
        _, lines, _ = self.run_row()
        faults = self.faults(lines)
        self.assertNotIn(f"internal/p/p.go:3:2: gocyclo: {GOCYCLO}", faults)
        self.assertIn(f"internal/p/p.go:9:2: funlen: {FUNLEN}", faults)
        self.assertIn(f"internal/q/q.go:3:2: gocyclo: {GOCYCLO}", faults)

    def test_a_subpackage_is_not_dropped(self):
        self.smells = [size_exclusion("internal/p gocyclo")]
        self.plant(issue("internal/p/p.go", 3, "gocyclo", GOCYCLO), issue("internal/p/sub/s.go", 3, "gocyclo", GOCYCLO))
        self.assert_fault(f"internal/p/sub/s.go:3:2: gocyclo: {GOCYCLO}")

    def test_a_root_package_entry_drops_a_root_finding(self):
        self.smells = [size_exclusion(". funlen")]
        self.plant(issue("main.go", 3, "funlen", FUNLEN))
        self.assert_green()

    def test_an_expired_entry_drops_nothing_at_t4(self):
        self.smells = [size_exclusion("internal/p gocyclo", expiry="2026-01-01")]
        self.plant(issue("internal/p/p.go", 3, "gocyclo", GOCYCLO))
        self.assert_green(tier="T3")  # witness: below T4 an expired entry still drops
        self.assert_fault(f"internal/p/p.go:3:2: gocyclo: {GOCYCLO}", tier="T4")

    # Each entry is capped at the findings it drops.

    def test_an_entry_dropping_more_than_its_cap_is_red(self):
        self.plant(issue("internal/p/p.go", 3, "gocyclo", GOCYCLO), issue("internal/p/p.go", 9, "gocyclo", GOCYCLO))
        self.smells = [size_exclusion("internal/p gocyclo", cap=2)]
        self.assert_green()  # witness: at its cap
        self.smells = [size_exclusion("internal/p gocyclo", cap=1)]
        self.assert_fault(
            "smells.json: internal/p gocyclo drops 2 findings, its cap is 1: fix the new one, or raise the cap by an"
            " owner decision"
        )

    def test_an_entry_dropping_fewer_than_its_cap_is_green(self):
        self.smells = [size_exclusion("internal/p gocyclo", cap=5)]
        self.plant(issue("internal/p/p.go", 3, "gocyclo", GOCYCLO))
        self.assert_green()

    def test_an_entry_that_drops_nothing_is_red(self):
        self.smells = [size_exclusion("internal/p gocyclo")]
        self.plant(issue("internal/p/p.go", 3, "gocyclo", GOCYCLO))
        self.assert_green()  # witness: the entry drops its finding
        self.plant()
        self.assert_fault(WAIVES_NOTHING)

    def test_waives_nothing_is_not_judged_after_a_fault(self):
        self.smells = [size_exclusion("internal/p gocyclo")]
        self.lint["darwin"] = {"exit": 3, "report": None, "stderr": "Error: x\n"}
        _, lines, _ = self.run_row()
        self.assertIn("golangci-lint (darwin) exit 3: Error: x", self.faults(lines))
        self.assertFalse([f for f in self.faults(lines) if "waives nothing" in f], lines)

    def test_waives_nothing_is_not_judged_on_a_staged_run(self):
        self.smells = [size_exclusion("internal/p gocyclo")]
        self.assert_fault(WAIVES_NOTHING)  # witness: at T1 the unrelated entry is judged
        lines = self.assert_green(tier="T0", files=["internal/q/q.go"])
        self.assertIn("smells: exclusions not judged at T0 (staged packages only)", lines)

    def test_a_bad_target_form_is_red(self):
        for target in ("internal/p", "internal/p lll", "internal/p gocyclo extra", "internal/p  gocyclo"):
            with self.subTest(target=target):
                self.smells = [size_exclusion(target)]
                self.assert_fault(f'smells.json: {target}: not "<package dir> <rule>"')

    def test_a_permanent_size_entry_is_red(self):
        self.smells = [size_exclusion("internal/p gocyclo", kind="PERMANENT")]
        self.assert_fault("smells.json: internal/p gocyclo: a size exclusion is TEMP, with an expiry and a known issue")

    def test_an_unlinted_target_is_a_bad_form(self):
        self.smells = [size_exclusion("internal/p unlinted")]
        self.assert_fault('smells.json: internal/p unlinted: not "<package dir> <rule>"')


class Summary(World):
    def test_the_green_line_format_is_pinned(self):
        pkgs = [package("internal/p", "p.go"), package("internal/q", "q.go")]
        self.packages = {"linux": pkgs, "darwin": pkgs}
        self.tracked = ["internal/p/p.go", "internal/p/testdata/x.go", "internal/q/q.go"]
        self.smells = [size_exclusion("internal/q funlen"), size_exclusion("internal/p gocyclo")]
        self.lint["linux"] = golangci_run(
            issue("internal/p/p.go", 3, "gocyclo", GOCYCLO), issue("internal/q/q.go", 3, "funlen", FUNLEN)
        )
        self.lint["darwin"] = golangci_run(
            issue("internal/p/p.go", 7, "gocyclo", GOCYCLO), issue("internal/q/q.go", 3, "funlen", FUNLEN)
        )
        lines = self.assert_green()
        self.assertIn("GATE_COVERED 3", lines)
        self.assertIn(
            "smells: 3 issues dropped by 2 exclusions (internal/p gocyclo 2, internal/q funlen 1); "
            "1 testdata files counted as data; linux and darwin",
            lines,
        )


if __name__ == "__main__":
    unittest.main()
