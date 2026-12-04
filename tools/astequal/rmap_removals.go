package main

import (
	"fmt"
	"strings"
	"unicode"
)

// plantDir is the directory every plant file a proof names lies under.
const plantDir = "docs/sprints/s1-1c-13-plants/"

// plantsRefusal is rules 17.3 and 18.3's plants: a non-empty array of clean .json paths under plantDir, none twice.
func plantsRefusal(v any) string {
	const notPlants = "plants must be a non-empty array of plant files"
	arr, _ := v.([]any)
	if len(arr) == 0 {
		return notPlants
	}
	for _, e := range arr {
		if p, ok := e.(string); !ok || !isCleanPath(p) || !strings.HasSuffix(p, ".json") {
			return notPlants
		}
	}
	seen := map[string]bool{}
	for _, e := range arr {
		p := e.(string)
		switch {
		case !strings.HasPrefix(p, plantDir):
			return fmt.Sprintf("plant %q is not under %s", p, plantDir)
		case seen[p]:
			return fmt.Sprintf("plant %q listed twice", p)
		}
		seen[p] = true
	}
	return ""
}

// removedRefusal is rule 17, each entry's checks in the written order.
func removedRefusal(m *renameMap) string {
	seen := map[string]bool{}
	for i, r := range m.removed {
		if msg := removedEntryRefusal(r, seen); msg != "" {
			return fmt.Sprintf("removed[%d]: %s", i, msg)
		}
		seen[r.id] = true
	}
	return ""
}

func removedEntryRefusal(r removedTest, seen map[string]bool) string {
	if msg := testIDRefusal(r.id); msg != "" {
		return msg
	}
	switch {
	case r.what != "test" && r.what != "inherited-run":
		return "what must be test or inherited-run"
	case r.what == "inherited-run" && !strings.HasPrefix(r.id, "py:"):
		return "an inherited run is Python's"
	}
	if msg := removedProofRefusal(r.proof); msg != "" {
		return msg
	}
	if seen[r.id] {
		return r.id + " listed twice"
	}
	return ""
}

// removedProofRefusal is rule 17.3: the proof names plants or covered, covered "unchanged", plants plant files.
func removedProofRefusal(proof *jsonObject) string {
	switch {
	case len(proof.keys) != 1 || !proof.has("plants") && !proof.has("covered"):
		return "proof names plants or covered"
	case proof.has("covered"):
		return refusedUnless(proof.vals["covered"] == "unchanged", `covered must be "unchanged"`)
	}
	return plantsRefusal(proof.vals["plants"])
}

// changedRefusal is rule 18, each entry's checks in the written order.
func changedRefusal(m *renameMap) string {
	ids := map[string]bool{}
	for _, c := range m.changed {
		ids[c.id] = true
	}
	removed := map[string]bool{}
	for _, r := range m.removed {
		removed[r.id] = true
	}
	seen := map[string]bool{}
	for i, c := range m.changed {
		if msg := changedEntryRefusal(c, seen, ids, removed); msg != "" {
			return fmt.Sprintf("changed[%d]: %s", i, msg)
		}
		seen[c.id] = true
	}
	return ""
}

func changedEntryRefusal(c changedTest, seen, ids, removed map[string]bool) string {
	if msg := changedIDsRefusal(c); msg != "" {
		return msg
	}
	switch {
	case c.finding == "" || strings.ContainsFunc(c.finding, unicode.IsSpace):
		return "finding must name one finding id"
	case len(c.proof.keys) != 1 || !c.proof.has("plants"):
		return "proof names plants"
	}
	if msg := plantsRefusal(c.proof.vals["plants"]); msg != "" {
		return msg
	}
	switch {
	case seen[c.id]:
		return c.id + " listed twice"
	case removed[c.id]:
		return c.id + " is also removed"
	}
	return intoRefusal(c, ids)
}

// changedIDsRefusal is rule 18.1: the entry's id and each of its into ids is a test id.
func changedIDsRefusal(c changedTest) string {
	if msg := testIDRefusal(c.id); msg != "" {
		return msg
	}
	for k, id := range c.into {
		if msg := testIDRefusal(id); msg != "" {
			return fmt.Sprintf("into[%d]: %s", k, msg)
		}
	}
	return ""
}

// intoRefusal is rule 18.5: into names each successor once, each a changed entry of the map, and more than the
// entry's own id.
func intoRefusal(c changedTest, ids map[string]bool) string {
	seen := map[string]bool{}
	for k, id := range c.into {
		switch {
		case seen[id]:
			return fmt.Sprintf("into[%d]: %s listed twice", k, id)
		case id != c.id && !ids[id]:
			return fmt.Sprintf("into[%d]: %s is not a changed entry of this map", k, id)
		}
		seen[id] = true
	}
	if len(c.into) == 1 && c.into[0] == c.id {
		return fmt.Sprintf("into names only %s; a body change without successors has no into", c.id)
	}
	return ""
}
