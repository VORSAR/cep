package main

import (
	"cmp"
	"fmt"
	"path"
	"strings"
)

// reshapesRefusal is rule 21, entry by entry: a clean directory; from and to non-empty arrays of _test.go base names
// go reads; no (dir, name) twice across the entries' from lists, nor across their to lists.
func reshapesRefusal(m *renameMap) string {
	froms, tos := map[[2]string]bool{}, map[[2]string]bool{}
	for i, r := range m.reshapes {
		if msg := reshapeRefusal(r, froms, tos); msg != "" {
			return fmt.Sprintf("reshapes[%d]: %s", i, msg)
		}
	}
	return ""
}

// reshapeRefusal is rule 21 on one entry, its items in order; froms and tos hold the (dir, name) pairs of the
// entries before it.
func reshapeRefusal(r reshapeEntry, froms, tos map[[2]string]bool) string {
	if !isMoveDir(r.dir) {
		return fmt.Sprintf("%q is not a clean repo-relative directory", r.dir)
	}
	if r.from == nil || r.to == nil {
		return "from and to must be non-empty arrays of file names"
	}
	for _, f := range append(append([]string{}, r.from...), r.to...) {
		if msg := reshapeFileRefusal(f); msg != "" {
			return msg
		}
	}
	return cmp.Or(reshapeTwiceRefusal(r.dir, r.from, froms), reshapeTwiceRefusal(r.dir, r.to, tos))
}

// reshapeFileRefusal is rule 21.2 on one file name: not a Python module, a _test.go base name, one go reads.
func reshapeFileRefusal(f string) string {
	switch {
	case strings.HasSuffix(f, ".py"):
		return "reshapes is Go's; a Python module split is a test move"
	case !strings.HasSuffix(f, "_test.go") || strings.Contains(f, "/"):
		return fmt.Sprintf("%q is not a test file name", f)
	case strings.HasPrefix(f, "_") || strings.HasPrefix(f, "."):
		return fmt.Sprintf("%q is a file go ignores", f)
	}
	return ""
}

// reshapeTwiceRefusal is rule 21.3 on one list of names in dir; seen holds the (dir, name) pairs listed before.
func reshapeTwiceRefusal(dir string, names []string, seen map[[2]string]bool) string {
	for _, f := range names {
		key := [2]string{dir, f}
		if seen[key] {
			return path.Join(dir, f) + " listed twice"
		}
		seen[key] = true
	}
	return ""
}
