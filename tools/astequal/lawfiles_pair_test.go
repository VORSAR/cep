package main

import (
	"maps"
	"strings"
	"testing"
)

func TestRenameWithALoneRegistryFloorEditIsRefused(t *testing.T) {
	t.Parallel()
	base := renamesBase()
	base["gate/registry.json"], base["gate/law.json"] = []byte(floorRegistry+"\n"), []byte(floorLaw+"\n")
	dir := gitRepo(t, base)
	before := gitIn(t, dir, "rev-parse", "HEAD")
	after := renamesRenamed("<")
	delete(after, renamesMapPath)
	maps.Copy(after, src("gate/registry.json", strings.Replace(floorRegistry, `"min_wants": 86`, `"min_wants": 85`, 1)+
		"\n", kindMapPath, `{"schema": 2, "commit": "refactor(p): Old -> New", `+
		`"go": [{"pkg": "example.com/m/p", "object": "Old", "to": "New"}], `+
		`"edits": [{"file": "gate/registry.json", "pointer": "/rows/1/min_wants", "from": 86, "to": 85}]}`+"\n"))
	afterRev := commitFiles(t, dir, after)
	code, stdout, stderr := renamesIn(dir, kindMapPath, before, afterRev)
	want := "astequal: edits[0]: min_wants of row pytests-runner moves 86 → 85 in gate/registry.json and not in " +
		"gate/law.json\n"
	if code != 2 || !strings.Contains(stdout, want) {
		t.Fatalf("exit %d, stdout %q, stderr %q; want 2 with %q", code, stdout, stderr, want)
	}
}
