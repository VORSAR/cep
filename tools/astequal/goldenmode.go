package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// projectGoldenUsage is the -project-golden mode's usage line (design note §5 check 4).
const projectGoldenUsage = "usage: astequal -project-golden <sidecar.json> <base> <head> [--through W1|W2|W3]"

// goldenPath is the golden rule G and the -project-golden mode compare, repo-relative.
const goldenPath = "api/exports.golden"

// goldenNotRegeneratedRefusal is design note §2.9 rule G check 1's refusal.
const goldenNotRegeneratedRefusal = "api/exports.golden is not what apipartition --write writes"

// registryPath is the gate's registry, repo-relative: the -project-golden mode reads its apidiff row at <head>.
const registryPath = "gate/registry.json"

// apidiffScript is the apidiff row's script in gate/registry.json; the row's package dirs are its arguments.
const apidiffScript = "gate/runner/rows/apidiff.py"

// goldenRegenerationCeiling bounds one go run ./tools/apipartition --write: the apidiff row's own timeout_s.
const goldenRegenerationCeiling = 300 * time.Second

// errGoldenRegenerationCeiling is the cause a regeneration past its ceiling is cancelled with.
var errGoldenRegenerationCeiling = errors.New(
	"go run ./tools/apipartition --write: not finished under the 300s ceiling")

// renameSidecar is the part of docs/sprints/s1-1c-12-renames.json the mode reads: each row's wave and entries.
type renameSidecar struct {
	Schema int `json:"schema"`
	Rows   []struct {
		Wave    *string `json:"wave"`
		Entries []struct {
			Lang     string `json:"lang"`
			Pkg      string `json:"pkg"`
			Object   string `json:"object"`
			To       string `json:"to"`
			Unexport bool   `json:"unexport"`
		} `json:"entries"`
	} `json:"rows"`
}

// registryRows is the part of gate/registry.json goldenRegenerationRefusal reads: each row's id and command.
type registryRows struct {
	Rows []struct {
		ID      string   `json:"id"`
		Command []string `json:"command"`
	} `json:"rows"`
}

// runProjectGolden is the -project-golden mode, astequal -project-golden <sidecar.json> <base> <head> [--through
// W1|W2|W3] (design note §5 check 4, sharing §2.9 rule G check 2's code): the sidecar read at <head>, its go entries
// of the packages the golden covers (the apidiff row's package dirs in <head>'s registry) resolved at <base>'s type
// check, <base>'s golden projected per object and compared with <head>'s as sorted multisets. With --through, only
// the rows whose wave is at most it contribute entries (W1 < W2 < W3; a null wave never does); without it, every
// row does. Exit 0 equal, 1 an entry missing or extra, 2 a refusal (on stdout, then "refused"), a usage error or
// any other error (on stderr).
func runProjectGolden(dir string, args []string, stdout, stderr io.Writer) int {
	through := ""
	switch {
	case len(args) == 5 && args[3] == "--through" && sidecarWaveRank(args[4]) >= 0:
		through = args[4]
	case len(args) != 3:
		_, _ = fmt.Fprintln(stderr, projectGoldenUsage)
		return 2
	}
	lines, code, err := projectGoldenVerdict(dir, path.Clean(args[0]), args[1], args[2], through)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "astequal:", err)
		return 2
	}
	for _, line := range lines {
		_, _ = fmt.Fprintln(stdout, "astequal:", line)
	}
	return code
}

// projectGoldenVerdict returns the mode's lines and exit code: the resolution refusals and "refused" (2), else each
// entry missing or extra (1), else the count of equal entries (0).
func projectGoldenVerdict(dir, sidecar, base, head, through string) ([]string, int, error) {
	in, err := readProjectGoldenInputs(dir, sidecar, base, head, through)
	if err != nil {
		return nil, 0, err
	}
	fset := token.NewFileSet()
	s, _, cleanup, err := loadRevisionSide(dir, base, fset)
	if err != nil {
		return nil, 0, err
	}
	defer cleanup()
	c, err := checkSide(s, fset)
	if err != nil {
		return nil, 0, fmt.Errorf("%w (at %s)", err, base)
	}
	m := in.renames
	m.goNames = goldenCoveredEntries(m.goNames, s.module, in.goldenDirs)
	targets, refused := c.resolveTargets(m)
	if len(refused) > 0 {
		return append(refused, "refused"), 2, nil
	}
	projected, err := projectGolden(c, in.beforeGolden, targets, newSpellings(targets, m))
	if err != nil {
		return nil, 0, err
	}
	if differ := compareGoldenEntries(projected, goldenEntryTexts(in.afterGolden)); len(differ) > 0 {
		return differ, 1, nil
	}
	return []string{fmt.Sprintf("golden: %d entries equal", len(projected))}, 0, nil
}

// projectGoldenInputs is what the mode reads before the type check: the sidecar at <head> as a rename map, the
// golden at <base> and at <head>, and the package dirs of the apidiff row in <head>'s registry.
type projectGoldenInputs struct {
	renames                   *renameMap
	beforeGolden, afterGolden []byte
	goldenDirs                []string
}

// readProjectGoldenInputs verifies both revisions and reads the sidecar at head (as a rename map of the rows through
// admits), the golden at base and at head, and the apidiff row's package dirs in head's registry. An unreadable
// registry, or one without the row, is an error naming it.
func readProjectGoldenInputs(dir, sidecar, base, head, through string) (projectGoldenInputs, error) {
	var in projectGoldenInputs
	for _, rev := range []string{base, head} {
		if _, err := git(dir, "rev-parse", "--verify", rev+"^{commit}"); err != nil {
			return in, err
		}
	}
	data, err := git(dir, "show", head+":"+sidecar)
	if err != nil {
		return in, err
	}
	if in.renames, err = sidecarRenameMap(sidecar, data, through); err != nil {
		return in, err
	}
	if in.beforeGolden, err = git(dir, "show", base+":"+goldenPath); err != nil {
		return in, err
	}
	if in.afterGolden, err = git(dir, "show", head+":"+goldenPath); err != nil {
		return in, err
	}
	registry, err := git(dir, "show", head+":"+registryPath)
	if err != nil {
		return in, err
	}
	in.goldenDirs, err = apidiffPackageDirs(registry)
	return in, err
}

// goldenCoveredEntries keeps the go entries whose pkg is the import path of a package the golden covers: one of the
// apidiff row's package dirs under module ("." is module itself, "./io" is <module>/io). Check 4 judges the golden
// alone, and an entry of any other package cannot change it; its object may even be one the sprint created, absent
// at <base>, so the entry is skipped, not resolved.
func goldenCoveredEntries(entries []goRename, module string, dirs []string) []goRename {
	covered := map[string]bool{}
	for _, dir := range dirs {
		covered[path.Join(module, dir)] = true
	}
	return slices.DeleteFunc(entries, func(g goRename) bool { return !covered[g.pkg] })
}

// sidecarWaveRank is a wave's place in W1 < W2 < W3, or -1 for any other value.
func sidecarWaveRank(wave string) int {
	return slices.Index([]string{"W1", "W2", "W3"}, wave)
}

// sidecarRenameMap builds a rename map whose go entries are the sidecar's go entries in file order, each with its
// unexport flag: every row's when through is "", else only the rows whose wave is at most through (a null wave, or
// one outside W1..W3, is never); the py entries are not the Go proof's. A sidecar that is not JSON or not schema 1
// is an error naming it.
func sidecarRenameMap(name string, data []byte, through string) (*renameMap, error) {
	var sidecar renameSidecar
	if err := json.Unmarshal(data, &sidecar); err != nil {
		return nil, fmt.Errorf("sidecar %s: %w", name, err)
	}
	if sidecar.Schema != 1 {
		return nil, fmt.Errorf("sidecar %s: schema must be 1", name)
	}
	m := &renameMap{schema: 1}
	for _, row := range sidecar.Rows {
		if through != "" && (row.Wave == nil || sidecarWaveRank(*row.Wave) < 0 ||
			sidecarWaveRank(*row.Wave) > sidecarWaveRank(through)) {
			continue
		}
		for _, e := range row.Entries {
			if e.Lang != "go" {
				continue
			}
			m.goNames = append(m.goNames, goRename{pkg: e.Pkg, object: e.Object, path: parseObjectPath(e.Object), to: e.To,
				unexport: e.Unexport})
		}
	}
	return m, nil
}

// goldenRegenerationRefusal is design note §2.9 rule G check 1: in tree, go run ./tools/apipartition --write over
// the apidiff row's package dirs (the registry row's command arguments after its script) must write tree's
// api/exports.golden byte for byte. It returns "" when it does, else the refusal; a run that fails, or a registry
// that names no dirs, adds its reason after ": ".
func goldenRegenerationRefusal(tree string, registry []byte) string {
	dirs, err := apidiffPackageDirs(registry)
	if err != nil {
		return goldenNotRegeneratedRefusal + ": " + err.Error()
	}
	written, err := regenerateGolden(tree, dirs)
	if err != nil {
		return goldenNotRegeneratedRefusal + ": " + err.Error()
	}
	committed, err := os.ReadFile(filepath.Join(tree, filepath.FromSlash(goldenPath)))
	if err != nil || !bytes.Equal(written, committed) {
		return goldenNotRegeneratedRefusal
	}
	return ""
}

// apidiffPackageDirs are the apidiff row's package dirs: its command's arguments after apidiffScript.
func apidiffPackageDirs(registry []byte) ([]string, error) {
	var rows registryRows
	if err := json.Unmarshal(registry, &rows); err != nil {
		return nil, fmt.Errorf("the registry: %w", err)
	}
	for _, row := range rows.Rows {
		if i := slices.Index(row.Command, apidiffScript); row.ID == "apidiff" && i >= 0 && i+1 < len(row.Command) {
			return row.Command[i+1:], nil
		}
	}
	return nil, errors.New("the registry has no apidiff row running " + apidiffScript + " over package dirs")
}

// regenerateGolden runs go run ./tools/apipartition --write <a temporary golden> <dirs> in tree under the gate's Go
// environment (gate/runner/env.py's PINNED) and goldenRegenerationCeiling, and returns the bytes it wrote. A failure
// is the first line of its stderr, or the ceiling's cause.
func regenerateGolden(tree string, dirs []string) ([]byte, error) {
	tmp, err := os.MkdirTemp("", "astequal-golden-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	written := filepath.Join(tmp, "exports.golden")
	ctx, cancel := context.WithTimeoutCause(context.Background(), goldenRegenerationCeiling,
		errGoldenRegenerationCeiling)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", append([]string{"run", "./tools/apipartition", "--write", written}, dirs...)...)
	cmd.Dir = tree
	cmd.Env = append(cmd.Environ(), "PWD="+tree,
		"GOTOOLCHAIN=local", "GOENV=off", "GOFLAGS=", "GOWORK=off", "CGO_ENABLED=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if cause := context.Cause(ctx); cause != nil {
			return nil, cause
		}
		first, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
		return nil, errors.New(cmp.Or(first, err.Error()))
	}
	return os.ReadFile(written)
}
