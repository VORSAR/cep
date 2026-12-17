package main

import (
	"fmt"
	"slices"
)

// What a gate row runs is read from its scope and its program. A row of a kind or a program the proof has never seen
// may run the moved test, so it is refused by name until the proof is told what it runs.

// rowPrograms are the programs a row over Go packages may run, each with the item it gives a test its packages hold:
// race, unit and cpu by kind, gotest by row id; the coverage program is printed; the others run no test.
var rowPrograms = map[string]string{
	"gate/runner/rows/race.py":    "race",
	"gate/runner/rows/unit.py":    "unit",
	"gate/runner/rows/cpu.py":     "cpu",
	"gate/runner/rows/gotest.py":  "gotest",
	"gate/coverage/main.py":       "coverage",
	"gate/runner/rows/apidiff.py": "",
	"gate/runner/rows/docsync.py": "",
	"gate/runner/rows/vet.py":     "",
	"./tools/apipartition":        "",
}

// scopeKinds are the kinds of scope the registry may give a row (gate/runner/registry.py's SCOPE_KINDS): git's holds
// pathspecs, the others' go package arguments.
var scopeKinds = []string{"git", "go", "go-vet-units"}

// unknownRowRefusals refuse each row of either side whose scope is of a kind K5 does not know, and each over Go
// packages whose program it does not: either may run the moved test. Each is refused once, sorted.
func unknownRowRefusals(gb, ga gateFiles) []string {
	var refused []string
	for _, g := range []gateFiles{gb, ga} {
		for _, row := range g.rows {
			_, known := rowPrograms[row.program]
			switch {
			case !slices.Contains(scopeKinds, row.kind):
				refused = append(refused, fmt.Sprintf("rows: %s has the scope kind %q, which K5 does not know; it reads "+
					"git, go and go-vet-units", row.id, row.kind))
			case row.kind != "git" && !known:
				refused = append(refused, fmt.Sprintf("rows: %s runs %s, which K5 does not know; add it to the item "+
					"table", row.id, row.program))
			}
		}
	}
	slices.Sort(refused)
	return slices.Compact(refused)
}
