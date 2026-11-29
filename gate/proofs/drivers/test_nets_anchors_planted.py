"""The nets-anchors row's planted proof (S1.1c-11, lane A; design note N3, plan check counter-examples 13-17: an edit
that stales a net, a renamed test or subtest, a plant neither a net nor retired, a retirement with no reason, a net
deleted without a retirement).

Each world: the copied gate, a tiny Go package p, a plants batch docs/sprints/x-plants/A.json and a gate/nets.json of
two nets made from it, then the one change the case plants. The real nets-anchors row runs at T2. The anchors are
static (no build, no go command), so the package needs no module.
"""

import json

from gate.proofs.drivers import support

BATCH = "docs/sprints/x-plants/A.json"
P_GO = "package p\n\nfunc Add(a, b int) int { return a + b }\n\nfunc Mul(a, b int) int { return a * b }\n"
P_TEST = (
    'package p\n\nimport "testing"\n\nfunc TestX(t *testing.T) {\n\tt.Run("a case", func(t *testing.T) {\n'
    '\t\tif Add(1, 2) != 3 || Mul(2, 3) != 6 {\n\t\t\tt.Fatal("bad")\n\t\t}\n\t})\n}\n'
)
PLANTS = [
    {"file": "p/p.go", "find": "a + b", "replace": "Mul(a, b)"},
    {"file": "p/p.go", "find": "a * b", "replace": "a + b"},
]
N1 = {
    "id": "n1",
    "from": f"{BATCH}#0",
    **PLANTS[0],
    "test": "TestX",
    "subtest": "a_case",
    "pkg": "p",
    "timeout": "60s",
    "expect": "caught",
    "guards": "Add adds",
}
N2 = {
    "id": "n2",
    "from": f"{BATCH}#1",
    **PLANTS[1],
    "test": "TestX",
    "pkg": "p",
    "timeout": "60s",
    "expect": "caught",
    "guards": "Mul multiplies",
}


class NetsAnchorsPlanted(support.DriverTest):
    def run_world(
        self,
        *,
        p_go: str = P_GO,
        p_test: str = P_TEST,
        plants: list[dict] = PLANTS,
        nets: list[dict] = (N1, N2),
        retired: list[dict] = (),
    ) -> support.Run:
        self.world.copy_gate()
        self.world.track("p/p.go", p_go)
        self.world.track("p/p_test.go", p_test)
        self.world.track(BATCH, json.dumps(plants, indent=2) + "\n")
        body = {"schema": 1, "nets": list(nets), "retired": list(retired)}
        self.world.track("gate/nets.json", json.dumps(body, indent=2) + "\n")
        self.world.commit()
        return self.world.run(registry=self.world.registry(support.registry_row("nets-anchors")), tier="T2")

    def test_the_unchanged_world_is_green(self):
        # n1 names a subtest, so a check that staled every subtest net could not pass here.
        run = self.run_world()

        self.assertParityPassed(run, "lint")
        self.assertRow(run, "lint", "nets-anchors", True, "covered 1")
        self.assertEqual(run.tail(), ["GATE PASSED", "exit: 0"], run.stdout)

    def test_an_edit_under_a_nets_find_text_is_red_at_t2(self):
        run = self.run_world(p_go=P_GO.replace("a + b", "b + a"))

        self.assertParityPassed(run, "lint")
        self.assertRed(
            run, "lint", "nets-anchors", "exit 1: net n1 stale: --find occurs 0 times in p/p.go, not exactly once"
        )

    def test_a_renamed_test_is_red(self):
        run = self.run_world(p_test=P_TEST.replace("func TestX(", "func TestY("))

        self.assertParityPassed(run, "lint")
        self.assertRed(
            run, "lint", "nets-anchors", "exit 1: net n1 stale: TestX is declared in no _test.go file of ./p"
        )

    def test_a_plant_neither_a_net_nor_retired_is_red(self):
        run = self.run_world(plants=[*PLANTS, {"file": "p/p.go", "find": "func Mul", "replace": "func mul"}])

        self.assertParityPassed(run, "lint")
        self.assertRed(run, "lint", "nets-anchors", f"exit 1: plants {BATCH}#2: neither a net nor retired")

    def test_a_retirement_without_a_reason_is_refused(self):
        extra = {"file": "p/p.go", "find": "func Mul", "replace": "func mul"}
        run = self.run_world(plants=[*PLANTS, extra], retired=[{"from": f"{BATCH}#2", "reason": ""}])

        self.assertParityPassed(run, "lint")
        self.assertRed(run, "lint", "nets-anchors", "exit 2")
        self.assertIn(
            f"error: refused: nets.json: retired {BATCH}#2: no reason",
            run.row_stdout("lint", "nets-anchors").splitlines(),
        )

    def test_a_renamed_subtest_literal_is_red(self):
        run = self.run_world(p_test=P_TEST.replace('t.Run("a case"', 't.Run("b case"'))

        self.assertParityPassed(run, "lint")
        self.assertRed(
            run, "lint", "nets-anchors", "exit 1: net n1 stale: subtest a_case is written in no _test.go file of ./p"
        )

    def test_a_deleted_net_without_a_retirement_is_red(self):
        run = self.run_world(nets=[N1])

        self.assertParityPassed(run, "lint")
        self.assertRed(run, "lint", "nets-anchors", f"exit 1: plants {BATCH}#1: neither a net nor retired")
