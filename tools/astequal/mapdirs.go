package main

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// mapDirs are the directories rename maps live in, each with its file-name pattern and the schema its maps carry.
var mapDirs = []struct {
	dir    string
	name   *regexp.Regexp
	schema int
}{
	{"docs/sprints/s1-1c-12-renames/", regexp.MustCompile(`^(TG|TP|L[1-6]|X)-[1-9][0-9]*\.json$`), 1},
	{
		"docs/sprints/s1-1c-13-renames/",
		regexp.MustCompile(`^(TG|TP|TR|TS|G[1-6]|W2s|S4|P[1-5]|W3s|X)-[1-9][0-9]*\.json$`),
		2,
	},
}

// mapDirOf returns the mapDirs row whose dir holds p and whose pattern matches its base name; ok is false for a path
// in neither (a fixture a test loads by its own name), which then may carry schema 1 or 2. p is repo-relative, as
// the proof names a map, or longer, as a test names a file under a temporary root: the row's dir must be p's
// directory or end it.
func mapDirOf(p string) (dir string, schema int, ok bool) {
	d, base := path.Split(filepath.ToSlash(p))
	for _, row := range mapDirs {
		if (d == row.dir || strings.HasSuffix(d, "/"+row.dir)) && row.name.MatchString(base) {
			return row.dir, row.schema, true
		}
	}
	return "", 0, false
}

// mapDirRefusal is rule 2's placement: a map under a mapDirs directory carries that directory's schema.
func mapDirRefusal(name string, top *jsonObject) string {
	if dir, schema, ok := mapDirOf(name); ok && schemaOf(top) != schema {
		return fmt.Sprintf("a map under %s is schema %d", dir, schema)
	}
	return ""
}

// isUnderMapDir reports a repo-relative path under one of the mapDirs directories.
func isUnderMapDir(name string) bool {
	for _, row := range mapDirs {
		if strings.HasPrefix(name, row.dir) {
			return true
		}
	}
	return false
}
