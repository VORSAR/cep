"""The test-order row: every Go test alone, and every package in the shuffled orders of fixed seeds, so a test that
passes only because of the tests that run before it is red here and not when a later change moves it
(gate/runner/testorder.py says what runs and what counts as a finding).

It takes no argument: it runs every package of both Go modules. GATE_COVERED counts the root module's packages whose
every test was found and every run took place, one with no test files included as in the unit row, so it equals the
row's `go ./...` expected_scope and its min_wants is a floor of packages. No go scope of the root can list the
packages of gate/proofs, so the row holds that module itself: go lists at least one package there, and a package that
could not be run to the end is a failure. How many tests ran alone is printed on a line of its own.

Each failure line names the package and the test or the seed. Above those lines stands, for each, the command that
repeats it and the end of its output.

A package of RED_BY_DESIGN is a planted defect that fails every run it is in: its failed runs are the plant at work. It
runs like the others, and one that does not build, hangs or no longer fails is a failure, so the exception hides
nothing else and cannot outlive its reason.
"""

import os
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))))

from gate.runner import rows, testorder, workers

ROOT = "."
MODULES = (ROOT, "gate/proofs")  # the repository's Go modules, by directory
RED_BY_DESIGN = {
    "github.com/vorsar/cep/gate/proofs/internal/leaky": "its test leaks a goroutine, the leak step's plant"
}


def main(argv: list[str]) -> int:
    row_dir = rows.start()
    if argv[1:]:
        rows.covered(0)
        return rows.finish([f"usage: the row takes no argument, not {argv[1]!r}"])
    try:
        packages = [
            p
            for module in MODULES
            for p in testorder.list_packages(os.getcwd(), module, ["./..."], os.environ, row_dir)
        ]
        report = testorder.check(
            packages, root=os.getcwd(), env=os.environ, out_dir=row_dir, at_once=workers.parse(os.environ)
        )
    except testorder.ListFailed as e:
        rows.covered(0)
        return rows.finish([str(e)])
    plants = {p.path for p in packages if p.path in RED_BY_DESIGN and p.path in report.complete}
    failures = []
    for finding in report.findings:
        if finding.package not in plants:
            print("\n".join(finding.details()))
            failures.append(finding.what)
    for path in sorted(plants):
        if any(finding.package == path for finding in report.findings):
            print(f"{path}: fails by design: {RED_BY_DESIGN[path]}")
        else:
            failures.append(f"{path}: fails by design, and no run of it failed: take it out of RED_BY_DESIGN")
    seeds = " ".join(map(str, testorder.SEEDS))
    print(
        f"{report.alone} tests ran alone; {len(packages)} packages in {len(MODULES)} modules, those with tests "
        f"shuffled with seeds {seeds}, one of more than {testorder.SMALL} tests with the first {testorder.LARGE_SEEDS}"
    )
    rows.covered(sum(p.module == ROOT and p.path in report.complete for p in packages))
    return rows.finish(failures)


if __name__ == "__main__":
    sys.exit(main(sys.argv))
