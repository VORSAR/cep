"""The archcheck row's planted proof.

Planted: internal/event, which tools/importcheck/rules.json lets import no module package, importing internal/model.
The world holds the real tools/archcheck, its rules and the allowlists, the root go.mod, and a clean internal/model
that imports internal/event as the rules allow. The archcheck row fails naming the planted file, its line and the
imports check; the clean file adds nothing to the reason.

Planted for the startup-effects check, each in a file of its own: an init function (in a production file, in a test
file, in a file every build leaves out, and in a tools package, which the row's file list leaves out but the check
walks to), a cgo import, a //go:linkname directive, and package-level variables whose initialisers write a
package-level variable (directly, through an alias, in another package and in a flag's argument), range over a channel,
use unsafe, call a rebound function variable and load the process time zone. The row fails naming every one of them and
nothing else. A tree whose initialisers only build values is green.
"""

from gate.proofs.drivers import support

PLANTED = "internal/event/planted.go"
SOURCE = (
    "package event\n"
    "\n"
    'import _ "github.com/vorsar/cep/internal/model" // planted: rules.json lets internal/event import nothing\n'
)
CLEAN = "internal/model/model.go"
CLEAN_SOURCE = (
    "// Package model is the archcheck proof's clean file: it imports what the rules allow it.\n"
    "package model\n"
    "\n"
    'import _ "github.com/vorsar/cep/internal/event"\n'
)
REASON = (
    "exit 1: internal/event/planted.go:3: imports: internal/event may not import internal/model "
    "(ARCHITECTURE §3; tools/importcheck/rules.json)"
)

INIT = "init function; cep's Go code has no init functions"


def effect(name: str, reason: str) -> str:
    return f"{name} has a start-up effect: {reason}"


# path → (source, the planted line, its message): every file stands alone but for planted_vars.go's variables
STARTUP_PLANTS = {
    "internal/metrics/planted_init.go": ("package metrics\n\nfunc init() {}\n", 3, INIT),
    "internal/metrics/planted_init_test.go": ("package metrics\n\nfunc init() {}\n", 3, INIT),
    "internal/metrics/planted_ignored.go": ("//go:build ignore\n\npackage metrics\n\nfunc init() {}\n", 5, INIT),
    "tools/planted/planted_init.go": ("package planted\n\nfunc init() {}\n", 3, INIT),
    "tools/planted/planted_cgo.go": (
        'package planted\n\nimport "C"\n',
        3,
        'imports "C"; cep\'s Go code has no cgo',
    ),
    "tools/planted/planted_linkname.go": (
        'package planted\n\nimport _ "unsafe"\n\n//go:linkname now runtime.nanotime\nfunc now() int64\n',
        5,
        "//go:linkname directive; cep's Go code has no linkname",
    ),
    "tools/planted/planted_write.go": (
        "package planted\n\nvar wrote = func() int { count = 1; return 0 }()\n",
        3,
        effect("wrote", "writes github.com/vorsar/cep/tools/planted.count"),
    ),
    "tools/planted/planted_alias.go": (
        "package planted\n\nvar aliased = func() int { *alias = 1; return 0 }()\n",
        3,
        effect("aliased", "writes through github.com/vorsar/cep/tools/planted.alias"),
    ),
    "tools/planted/planted_range.go": (
        "package planted\n\nvar received = func() int { for range queue { }; return 0 }()\n",
        3,
        effect("received", "ranges over a channel"),
    ),
    "tools/planted/planted_unsafe.go": (
        'package planted\n\nimport "unsafe"\n\nvar pointer = unsafe.Pointer(&count)\n',
        5,
        effect("pointer", "uses unsafe"),
    ),
    "tools/planted/planted_hook.go": (
        "package planted\n\nvar hooked = hook()\n",
        3,
        effect("hooked", "calls the function value github.com/vorsar/cep/tools/planted.hook"),
    ),
    "tools/planted/planted_zone.go": (
        'package planted\n\nimport "time"\n\nvar local = time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)\n',
        5,
        effect("local", "calls time.Date with a location other than time.UTC (it loads the process time zone)"),
    ),
    "tools/planted/planted_flag_test.go": (
        'package planted\n\nimport "flag"\n\nvar set = flag.Bool("set", add() == 1, "planted")\n',
        5,
        effect(
            "set", "calls github.com/vorsar/cep/tools/planted.add: writes github.com/vorsar/cep/tools/planted.count"
        ),
    ),
    "tools/plantedother/planted_call.go": (
        'package plantedother\n\nimport "github.com/vorsar/cep/tools/planted"\n\nvar called = planted.Add()\n',
        5,
        effect(
            "called",
            "calls github.com/vorsar/cep/tools/planted.Add: calls github.com/vorsar/cep/tools/planted.add: "
            "writes github.com/vorsar/cep/tools/planted.count",
        ),
    ),
}
# what the planted variables read, write and call: no finding of its own
STARTUP_SHARED = (
    "package planted\n\nvar count int\n\nvar alias = &count\n\nvar queue = make(chan int)\n\n"
    "var hook = func() int { return 0 }\n\nfunc rebind() { hook = nil }\n\n"
    "func add() int { count++; return count }\n\n// Add counts a call.\nfunc Add() int { return add() }\n"
)
PURE = {
    "internal/metrics/pure.go": (
        'package metrics\n\nimport "errors"\n\n// ErrPure is a sentinel.\nvar ErrPure = errors.New("pure")\n'
    ),
    "tools/pure/pure.go": (
        'package pure\n\nvar names = index([]string{"a", "b"})\n\n'
        "func index(keys []string) map[string]int {\n\tm := make(map[string]int, len(keys))\n"
        "\tfor i, k := range keys {\n\t\tm[k] = i\n\t}\n\treturn m\n}\n"
    ),
    "tools/pure/pure_test.go": 'package pure\n\nimport "flag"\n\nvar update = flag.Bool("update", false, "pure")\n',
}


class ArchcheckPlanted(support.DriverTest):
    def setUp(self) -> None:
        super().setUp()
        self.world.copy_gate()
        for rel in [*self.world.tracked("tools/archcheck"), *self.world.tracked("tools/allowlists")]:
            if not rel.endswith("_test.go"):
                self.world.copy(rel)
        for rel in ("tools/importcheck/rules.json", "go.mod", "go.sum"):
            self.world.copy(rel)
        # The lists' packages exist, so no stale target joins the plant's line.
        support.create_purity_target_dirs(self.world)

    def test_the_archcheck_row_catches_every_start_up_effect(self):
        for rel, (source, line, _) in STARTUP_PLANTS.items():
            self.assertNotEqual(source.split("\n")[line - 1], "", f"{rel}: the planted line moved")
            self.world.track(rel, source)
        self.world.track("tools/planted/planted_vars.go", STARTUP_SHARED)
        self.world.commit()

        run = self.world.run(registry=self.world.registry(support.registry_row("archcheck")))

        self.assertGateFailed(run)
        want = [f"failed: {rel}:{line}: startup-effects: {text}" for rel, (_, line, text) in STARTUP_PLANTS.items()]
        out = run.row_stdout("lint", "archcheck")
        self.assertEqual(sorted(x for x in out.split("\n") if x.startswith("failed: ")), sorted(want), out)

    def test_a_tree_whose_initialisers_only_build_values_is_green(self):
        for rel, source in PURE.items():
            self.world.track(rel, source)
        self.world.commit()

        run = self.world.run(registry=self.world.registry(support.registry_row("archcheck")))

        self.assertRow(run, "lint", "archcheck", True, "covered 1")
        self.assertEqual(run.tail(), ["GATE PASSED", "exit: 0"], run.stdout)

    def test_the_archcheck_row_catches_an_import_the_rules_forbid(self):
        self.world.track(CLEAN, CLEAN_SOURCE)
        self.world.track(PLANTED, SOURCE)
        self.world.commit()

        run = self.world.run(registry=self.world.registry(support.registry_row("archcheck")))

        self.assertParityPassed(run, "lint")
        self.assertRed(run, "lint", "archcheck", REASON)
        out = run.row_stdout("lint", "archcheck")
        self.assertEqual([line for line in out.split("\n") if line.startswith("failed: ")], [f"failed: {REASON[8:]}"])
