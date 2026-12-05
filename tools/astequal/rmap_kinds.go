package main

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// hasGroupKey reports whether the map holds a list that is a rule-19 group of its own: a rename (reshapes
// included), a move, a merge, a removal or a body change.
func (m *renameMap) hasGroupKey() bool {
	return len(m.goNames)+len(m.pyNames)+len(m.files)+len(m.packages)+len(m.reshapes)+len(m.moves)+len(m.merges)+
		len(m.removed)+len(m.changed) > 0
}

// isReanchor reports a schema-2 re-anchor map: edits every one of which is on gate/nets.json, and no group key.
func (m *renameMap) isReanchor() bool {
	return m.schema == 2 && len(m.edits) > 0 && !m.hasGroupKey() &&
		!slices.ContainsFunc(m.edits, func(e lawEdit) bool { return e.file != netsFile })
}

// isPyMove reports a moves entry whose both sides are dotted Python modules; isGoMove one whose sides are neither.
func (mv testMove) isPyMove() bool { return isPyModule(mv.from) && isPyModule(mv.to) }

func (mv testMove) isGoMove() bool { return !isPyModule(mv.from) && !isPyModule(mv.to) }

// testIDs are the test ids the map names: removed, changed and into, and the literals' tests.
func (m *renameMap) testIDs() []string {
	var ids []string
	for _, r := range m.removed {
		ids = append(ids, r.id)
	}
	for _, c := range m.changed {
		ids = append(ids, c.id)
		ids = append(ids, c.into...)
	}
	for _, l := range m.literals {
		ids = append(ids, l.tests...)
	}
	return ids
}

// historyPathspecs is the history set, git pathspecs of the files that record history and are
// never edited to follow a rename; gate/bench/rename_map.py's HISTORY holds the same list.
var historyPathspecs = []string{
	":(glob)docs/sprints/s[0-9]*.md",
	":(glob)docs/sprints/s[0-9]*.json",
	":(glob)docs/sprints/s[0-9]*/**",
	"docs/sprints/history.md",
	"docs/sprints/decisions.md",
	":(glob)docs/reviews/**",
}

// isHistoryPath reports whether git would match the clean repo-relative path p by one of historyPathspecs: a glob
// pathspec's * never crosses a '/' and a trailing /** matches everything under the directories its head matches; a
// plain pathspec matches the path or anything under it.
func isHistoryPath(p string) bool {
	for _, spec := range historyPathspecs {
		glob, isGlob := strings.CutPrefix(spec, ":(glob)")
		switch {
		case !isGlob:
			if p == spec || strings.HasPrefix(p, spec+"/") {
				return true
			}
		case strings.HasSuffix(glob, "/**"):
			head := strings.TrimSuffix(glob, "/**")
			n := strings.Count(head, "/") + 1
			elems := strings.Split(p, "/")
			if len(elems) > n {
				if ok, _ := path.Match(head, strings.Join(elems[:n], "/")); ok {
					return true
				}
			}
		default:
			if ok, _ := path.Match(glob, p); ok {
				return true
			}
		}
	}
	return false
}

// mapGroups are rule 19's groups in its table's order (the re-anchor apart).
var mapGroups = []struct{ name string }{
	{"rename"}, {"move"}, {"split"}, {"merge"}, {"removal"}, {"body change"},
}

// groups are the map's non-empty rule-19 groups but the re-anchor, in mapGroups' order: a moves entry with a split
// is a split, one without a move; removed is a removal unless every moves entry is a split; literals alone are a
// rename.
func (m *renameMap) groups() []string {
	split := m.allMovesSplit()
	has := map[string]bool{
		"rename": len(m.goNames)+len(m.pyNames)+len(m.files)+len(m.packages)+len(m.reshapes) > 0 ||
			len(m.literals) > 0 && !m.hasGroupKey(),
		"move":        slices.ContainsFunc(m.moves, func(mv testMove) bool { return len(mv.split) == 0 }),
		"split":       slices.ContainsFunc(m.moves, func(mv testMove) bool { return len(mv.split) > 0 }),
		"merge":       len(m.merges) > 0,
		"removal":     len(m.removed) > 0 && !split,
		"body change": len(m.changed) > 0,
	}
	var out []string
	for _, g := range mapGroups {
		if has[g.name] {
			out = append(out, g.name)
		}
	}
	return out
}

// allMovesSplit reports a moves list every entry of which is a split; false for no moves.
func (m *renameMap) allMovesSplit() bool {
	return len(m.moves) > 0 && !slices.ContainsFunc(m.moves, func(mv testMove) bool { return len(mv.split) == 0 })
}

// kindsRefusal is rule 19, in this order: a re-anchor map holds its edits only; a move beside a removal is refused;
// a split removes inherited runs only; then one group per map.
func kindsRefusal(m *renameMap) string {
	if m.isReanchor() {
		if len(m.literals)+len(m.kept)+len(m.scan)+len(m.text)+len(m.checked) > 0 {
			return "a re-anchor map holds gate/nets.json edits only"
		}
		return ""
	}
	if len(m.moves) > 0 && len(m.removed) > 0 && !m.allMovesSplit() {
		return "a move and a removal in one map; split the commit"
	}
	if m.allMovesSplit() {
		for i, r := range m.removed {
			if r.what != "inherited-run" {
				return fmt.Sprintf("removed[%d]: a split removes inherited runs only", i)
			}
		}
	}
	if groups := m.groups(); len(groups) > 1 {
		return fmt.Sprintf("a %s and a %s in one map; split the commit", groups[0], groups[1])
	}
	return ""
}

// literalTestsRefusal is rule 20: each literal's tests are test ids, none twice.
func literalTestsRefusal(m *renameMap) string {
	for i, l := range m.literals {
		seen := map[string]bool{}
		for k, id := range l.tests {
			msg := testIDRefusal(id)
			if msg == "" && seen[id] {
				msg = id + " listed twice"
			}
			if msg != "" {
				return fmt.Sprintf("literals[%d]: test[%d]: %s", i, k, msg)
			}
			seen[id] = true
		}
	}
	return ""
}
