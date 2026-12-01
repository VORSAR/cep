package main

import "testing"

// directiveMove is a map moving p/old.go to p/new.go.
func directiveMove() *renameMap {
	return &renameMap{files: []pathMove{{from: "p/old.go", to: "p/new.go"}}}
}

// directiveMoveSides is package p with directive above a variable, and old.go moved to new.go.
func directiveMoveSides(directive string) (before, after []string) {
	declaring := "package p\n\n" + directive + "\nvar S string\n"
	return []string{"p/a.go", declaring, "p/old.go", "package p\n\nvar O = 1\n"},
		[]string{"p/a.go", declaring, "p/new.go", "package p\n\nvar O = 1\n"}
}

// wantDirectiveMove compares directiveMoveSides under directiveMove.
func wantDirectiveMove(t *testing.T, directive string, exit int, lines ...string) {
	t.Helper()
	before, after := directiveMoveSides(directive)
	wantMapVerdict(t, directiveMove(), before, after, exit, lines...)
}

const directiveNamesOldFile = "files[0]: a //go:embed or //go:generate line names old.go"

// wantDirectiveMoveThroughCLI commits directiveMoveSides and runs astequal -renames over the move.
func wantDirectiveMoveThroughCLI(t *testing.T, directive string, exit int, stdout string) {
	t.Helper()
	declaring := "package p\n\n" + directive + "\nvar S string\n"
	dir := gitRepo(t, src("go.mod", tinyModule, "p/a.go", declaring, "p/old.go", "package p\n\nvar O = 1\n"))
	before := gitIn(t, dir, "rev-parse", "HEAD")
	after := commitFiles(t, dir, src("p/new.go", "package p\n\nvar O = 1\n", renamesMapPath,
		`{"schema": 1, "commit": "refactor(p): old.go -> new.go", "files": [{"from": "p/old.go", "to": "p/new.go"}]}`+"\n"),
		"p/old.go")
	wantRenamesExit(t, dir, exit, stdout, "", renamesMapPath, before, after)
}

func TestRenamedEmbedNamesFileRefused(t *testing.T) {
	t.Parallel()
	before, after := directiveMoveSides("//go:embed old.go")
	before[1] = "package p\n\nimport _ \"embed\"\n\n//go:embed old.go\nvar S string\n"
	after[1] = before[1]
	wantMapVerdict(t, directiveMove(), before, after, 2, directiveNamesOldFile)
}

func TestRenamedGenerateNamesFileRefused(t *testing.T) {
	t.Parallel()
	wantDirectiveMove(t, "//go:generate go run old.go", 2, directiveNamesOldFile)
	wantDirectiveMove(t, "//go:generate go run ./old.go", 2, directiveNamesOldFile)
	wantDirectiveMove(t, "//go:generate go run other.go", 0)
	wantDirectiveMove(t, "//go:generate go run older.go", 0)
}

// TestRenamedGenerateNamesFileThroughCLIRefused: one refusal line, not two (moves.go's and this file's rules both
// read a moved file's name). The neighbour's counts by hand: the files p/a.go and p/new.go (old.go is read under its
// new path); the declarations S and O; the identifiers S, string and O.
func TestRenamedGenerateNamesFileThroughCLIRefused(t *testing.T) {
	t.Parallel()
	wantDirectiveMoveThroughCLI(t, "//go:generate go run old.go", 2,
		"astequal: "+directiveNamesOldFile+"\nastequal: refused\n")
	wantDirectiveMoveThroughCLI(t, "//go:generate go run other.go", 0,
		"astequal: 2 files, 2 declarations, 3 identifiers equal; 0 objects renamed (0 linked)\n")
}

func TestRenamedDirectiveGlobMovedFileRefused(t *testing.T) {
	t.Parallel()
	for _, directive := range []string{
		"//go:generate wrap *.go",       // holds the file before and after
		"//go:generate wrap ol*.go",     // the file leaves it
		"//go:generate wrap ne?.go",     // the file enters it
		"//go:generate wrap \"new.go\"", // the new name itself
		"//go:generate wrap all:.",      // the directory holding it
	} {
		wantDirectiveMove(t, directive, 2, directiveNamesOldFile)
	}
	wantDirectiveMove(t, "//go:generate wrap *.txt sub/*.go", 0)
}

func TestRenamedDirectiveGlobInParentPackageRefused(t *testing.T) {
	t.Parallel()
	sides := func(directive, moved string) []string {
		return []string{"r/r.go", "package r\n\n" + directive + "\nvar S string\n", moved, "package p\n\nvar O = 1\n"}
	}
	m := &renameMap{files: []pathMove{{from: "r/p/old.go", to: "r/p/new.go"}}}
	for _, directive := range []string{"//go:generate wrap p", "//go:generate wrap p/*.go"} {
		wantMapVerdict(t, m, sides(directive, "r/p/old.go"), sides(directive, "r/p/new.go"), 2, directiveNamesOldFile)
	}
	wantMapVerdict(t, m, sides("//go:generate wrap q", "r/p/old.go"), sides("//go:generate wrap q", "r/p/new.go"), 0)
}

func TestRenamedGenerateNamesIdentifierRefused(t *testing.T) {
	t.Parallel()
	typed := func(directive, name string) []string {
		return []string{"p/a.go", "package p\n\n" + directive + "\ntype " + name + " int\n"}
	}
	const stringer = "//go:generate stringer -type=Kind"
	wantMapVerdict(t, goRenamesOfP("Kind", "Sort"), typed(stringer, "Kind"), typed(stringer, "Sort"), 2,
		"go[0]: a //go:embed or //go:generate line names Kind")
	// Another identifier, and one that only starts with the old spelling.
	for _, other := range []string{"//go:generate stringer -type=Other", "//go:generate stringer -type=KindOf"} {
		wantMapVerdict(t, goRenamesOfP("Kind", "Sort"), typed(other, "Kind"), typed(other, "Sort"), 0)
	}
}

func TestRenamedGenerateInOtherPackageEqual(t *testing.T) {
	t.Parallel()
	sides := func(name string) []string {
		return []string{"p/a.go", "package p\n\ntype " + name + " int\n",
			"q/q.go", "package q\n\n//go:generate stringer -type=Kind\ntype Kind int\n"}
	}
	wantMapVerdict(t, goRenamesOfP("Kind", "Sort"), sides("Kind"), sides("Sort"), 0)
}

func TestRenamedGenerateIdentifierThroughCLIRefused(t *testing.T) {
	t.Parallel()
	source := func(name string) string {
		return "package p\n\n//go:generate stringer -type=Old\ntype " + name + " int\n"
	}
	dir := gitRepo(t, src("go.mod", tinyModule, "p/a.go", source("Old")))
	before := gitIn(t, dir, "rev-parse", "HEAD")
	after := commitFiles(t, dir, src("p/a.go", source("New"), renamesMapPath, renamesMapBody))
	wantRenamesExit(t, dir, 2, "astequal: go[0]: a //go:embed or //go:generate line names Old\nastequal: refused\n", "",
		renamesMapPath, before, after)
}

// unbuiltGenerator is a file no unit compiles (an unmet build constraint) holding directive.
func unbuiltGenerator(directive string) string {
	return "//go:build ignore\n\n" + directive + "\n\npackage p\n"
}

// TestRenamedUnbuiltDirectiveNamesFileThroughCLIRefused: a directive in a file no unit compiles counts too; one line.
// The neighbour's counts by hand: the files p/a.go and p/new.go; the declarations S and O; the identifiers S, string, O.
func TestRenamedUnbuiltDirectiveNamesFileThroughCLIRefused(t *testing.T) {
	t.Parallel()
	moved := func(directive string, exit int, stdout string) {
		t.Helper()
		dir := gitRepo(t, src("go.mod", tinyModule, "p/a.go", "package p\n\nvar S string\n",
			"p/gen.go", unbuiltGenerator(directive), "p/old.go", "package p\n\nvar O = 1\n"))
		before := gitIn(t, dir, "rev-parse", "HEAD")
		after := commitFiles(t, dir, src("p/new.go", "package p\n\nvar O = 1\n", renamesMapPath,
			`{"schema": 1, "commit": "refactor(p): old.go -> new.go", "files": [{"from": "p/old.go", "to": "p/new.go"}]}`+
				"\n"), "p/old.go")
		wantRenamesExit(t, dir, exit, stdout, "", renamesMapPath, before, after)
	}
	moved("//go:generate cat old.go", 2, "astequal: "+directiveNamesOldFile+"\nastequal: refused\n")
	moved("//go:generate cat other.go", 0,
		"astequal: 2 files, 2 declarations, 3 identifiers equal; 0 objects renamed (0 linked)\n")
}

// TestRenamedUnbuiltDirectiveNamesIdentifierThroughCLIRefused: an old identifier in a file no unit compiles.
func TestRenamedUnbuiltDirectiveNamesIdentifierThroughCLIRefused(t *testing.T) {
	t.Parallel()
	dir := gitRepo(t, src("go.mod", tinyModule, "p/a.go", "package p\n\ntype Old int\n",
		"p/gen.go", unbuiltGenerator("//go:generate stringer -type=Old")))
	before := gitIn(t, dir, "rev-parse", "HEAD")
	after := commitFiles(t, dir, src("p/a.go", "package p\n\ntype New int\n", renamesMapPath, renamesMapBody))
	wantRenamesExit(t, dir, 2, "astequal: go[0]: a //go:embed or //go:generate line names Old\nastequal: refused\n", "",
		renamesMapPath, before, after)
}
