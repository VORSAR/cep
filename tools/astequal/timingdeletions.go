package main

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
)

// timingFile is the gate's timing list (gate/runner/timing.py): each go entry names a repo-relative package directory
// (pkg) and one top-level test (test), which the load row runs as -run ^<test>$.
const timingFile = "gate/timing.json"

// timingDeletions judges gate/timing.json in a kind that takes tests away (a removal's removed tests, a body change's
// tests gone after into their successors): the entry of each such test may be deleted with it, and nothing else in
// the file may change.
type timingDeletions struct {
	kind mapKind
	gone map[string]bool // each test taken away, as "<repo-relative package directory> <name>"
}

// newTimingDeletions is kind k's judgement for the go: ids ids it takes away; module is the before side's module path.
func newTimingDeletions(k mapKind, module string, ids []string) timingDeletions {
	t := timingDeletions{kind: k, gone: map[string]bool{}}
	for _, id := range ids {
		if tid, ok := parseTestID(id); ok && tid.lang == "go" {
			t.gone[moduleDir(module, tid.pkg)+" "+tid.name] = true
		}
	}
	return t
}

// judges reports whether the kind judges gate/timing.json: both sides hold it, its bytes differ, and no literals
// entry names it (rule T judges it then, as in a rename). An added or deleted file stays the changed-file table's.
func (t timingDeletions) judges(before, after side, m *renameMap) bool {
	b, inBefore := before.files[timingFile]
	a, inAfter := after.files[timingFile]
	return inBefore && inAfter && !bytes.Equal(b, a) &&
		!slices.ContainsFunc(m.literals, func(l literalEdit) bool { return l.file == timingFile })
}

// judge judges gate/timing.json when judges reports it and then accounts it, so the changed-file table leaves it
// alone. Each go entry the after side lacks (by pkg and test) is deleted: one naming a test taken away is printed,
// any other differs; the before side less its deleted entries must then equal the after side as JSON (numbers as
// written, keys and entries in order), else the file differs. A side that does not decode is refused.
func (t timingDeletions) judge(before, after side, m *renameMap, accounted map[string]bool) (
	printed, differ, refused []string) {
	if !t.judges(before, after, m) {
		return nil, nil, nil
	}
	accounted[timingFile] = true
	b, bRefusal := decodeLawFile(timingFile, before.files[timingFile])
	a, aRefusal := decodeLawFile(timingFile, after.files[timingFile])
	if bRefusal != "" || aRefusal != "" {
		return nil, nil, slices.DeleteFunc([]string{bRefusal, aRefusal}, func(r string) bool { return r == "" })
	}
	held := map[string]bool{}
	for _, e := range timingGoEntries(a) {
		held[timingEntryKey(e)] = true
	}
	var kept []any
	for _, e := range timingGoEntries(b) {
		key := timingEntryKey(e)
		switch {
		case held[key]:
			kept = append(kept, e)
		case t.gone[key]:
			printed = append(printed, fmt.Sprintf("%s: %s: the entry for %s goes with its test", t.kind, timingFile, key))
		default:
			differ = append(differ, fmt.Sprintf("%s: %s: the entry for %s is deleted and the map does not remove "+
				"its test", t.kind, timingFile, key))
		}
	}
	if !bytes.Equal(appendLawJSON(nil, withTimingGoEntries(b, kept)), appendLawJSON(nil, a)) {
		differ = append(differ, fmt.Sprintf("%s: %s: changes other than deleting entries", t.kind, timingFile))
	}
	return printed, differ, nil
}

// timingGoEntries are the go entries of a decoded timing list; none when its top level is not an object holding a
// go array.
func timingGoEntries(v any) []any {
	top, _ := v.(*jsonObject)
	if top == nil {
		return nil
	}
	return top.listAt("go")
}

// timingEntryKey is a go entry's "<pkg> <test>"; an entry that is not an object is keyed by its compact JSON.
func timingEntryKey(e any) string {
	o, _ := e.(*jsonObject)
	if o == nil {
		return string(appendLawJSON(nil, e))
	}
	return o.stringAt("pkg") + " " + o.stringAt("test")
}

// withTimingGoEntries is the decoded timing list v with its go array replaced by entries; v itself when it holds no
// go array.
func withTimingGoEntries(v any, entries []any) any {
	top, _ := v.(*jsonObject)
	if top == nil {
		return v
	}
	if _, isArray := top.vals["go"].([]any); !isArray {
		return v
	}
	vals := maps.Clone(top.vals)
	vals["go"] = entries
	return &jsonObject{keys: top.keys, vals: vals}
}
