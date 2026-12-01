package main

import (
	"strings"
	"testing"
)

// stringLeftovers are the bare spelling's leftovers on the given lines of the file name.
func stringLeftovers(name string, lines ...string) []string {
	var refused []string
	for _, line := range lines {
		refused = append(refused, "leftover "+name+":"+line+`: "Pending" (string)`)
	}
	return refused
}

// expectLeftovers runs the world and compares its refused lines with want, whatever the needles' report.
func expectLeftovers(t *testing.T, w leftoverWorld, want []string) {
	t.Helper()
	report, refused, _ := w.scan(t)
	if strings.Join(refused, "\n") != strings.Join(want, "\n") {
		t.Errorf("%q: got %q, want %q (%q)", w.otherBefore, refused, want, report)
	}
}

// TestBarePythonCodeNotSearched spells Pending as a Python identifier before the one string on the last line, the
// witness that the file is searched (§2.10: the bare spelling is searched in Python string constants only).
func TestBarePythonCodeNotSearched(t *testing.T) {
	t.Parallel()
	for _, code := range []string{"Pending = 1\n", "def run(Pending): run(Pending=1)\n", "queue.Pending = [0]\n",
		"import Pending as Pending\n", "from queue import Pending\n", "NOTE = 'a' + Pending + 'b'\n",
		"NOTE = 'a' 'it''s' Pending\n", "#: Pending's 'first\n", "'''a''' Pending\n"} {
		expectLeftovers(t, keptFileWorld(keptDriver, code+"NOTE = 'Pending'\n", ""), stringLeftovers(keptDriver, "2"))
	}
	for prefix, text := range map[string]string{"rb": "rb'r, f or b'", "rf": "rf'{rf}'"} {
		w := keptFileWorld(keptDriver, "NOTE = "+text+"\n", "")
		w.goBefore = []string{
			"p/p.go", "package p\n\nfunc " + prefix + "() int { return 1 }\n",
			"q/q.go", "package q\n\nvar " + prefix + " = 2\n",
		}
		w.changed = map[string]string{"p/p.go": "package p\n\nfunc rawBytes() int { return 1 }\n"}
		w.mapJSON = renameMapJSON("p", prefix, "rawBytes")
		expectLeftovers(t, w, nil)
	}
}

// TestBareInPythonStringRefused holds the bare spelling in each kind of string token, a '#' inside one included; the
// token's kept entry names it.
func TestBareInPythonStringRefused(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ before, token, hitLine string }{
		{"NOTE = %\n", `"a Pending b"`, "1"},
		{"NOTE = f(x)  # Pending\nNOTE = %  # 'Pending'\n", `f'{depth} Pending'`, "2"},
		{"NOTE = %\n", `b'Pending'`, "1"},
		{"NOTE = %\n", `Rb"Pending"`, "1"},
		{"DEPTH = 1\nNOTE = %\n", "'''a\nb\nthe Pending one'''", "4"},
		{"def run():\n    %\n    return 1\n", `"""Runs Pending."""`, "2"},
		{"%\n", "\"\"\"D.\n\n# Pending\n\"\"\"", "3"},
		{"NOTE = %\n", `'a # Pending'`, "1"},
		{"NOTE = %\n", "'''it's\na # Pending'''", "2"},
		{"NOTE = %\n", "f'''{depth}\n# Pending {depth}'''", "2"},
	} {
		before := strings.Replace(c.before, "%", c.token, 1)
		expectLeftovers(t, keptFileWorld(keptDriver, before, ""), stringLeftovers(keptDriver, c.hitLine))
		above, _, _ := strings.Cut(before, c.token)
		line := strings.Count(above, "\n") + 1
		expectLeftovers(t, keptFileWorld(keptDriver, before, "", keptEntry(keptDriver, line, 0, c.token)), nil)
	}
}

// TestBareInPythonFieldStringRefused holds an f-string's replacement fields, whose code the bare spelling is not
// searched in, its strings, its format spec and a self-documenting field (its text is a constant of the f-string) are.
func TestBareInPythonFieldStringRefused(t *testing.T) {
	t.Parallel()
	for _, code := range []string{`f"{Pending}"`, `f'{Pending!r:>4}'`, `F"{d['a']}{queue.Pending}b"`, `f"{d["a"]:{Pending}}"`,
		`f"{Pending == 1}"`, `f"{f'{Pending}'}"`, `rf"\N{Pending}"`, `f"\\N{Pending}"`, `f"{ {'a': Pending}['a'] }"`, `f"{a:>{b:c}}{Pending}"`} {
		expectLeftovers(t, keptFileWorld(keptDriver, "NOTE = "+code+"\nNOTE = 'Pending'\n", ""),
			stringLeftovers(keptDriver, "2"))
	}
	for _, text := range []string{`f"{Pending} Pending"`, `f"Pending {Pending}"`, `f"{a}Pending{b}"`, `f"{d['Pending']}"`,
		`f"{d["Pending"]}"`, `f"{x:Pending}"`, `f"{x:{y}Pending}"`, `f"{{Pending}}"`, `f"{Pending=}"`, `f"{Pending = !r:>4}"`,
		`f"{f'Pending'}"`, `f"\N{Pending}"`, `t"{Pending}"`} {
		expectLeftovers(t, keptFileWorld(keptDriver, "NOTE = "+text+"\n", ""), stringLeftovers(keptDriver, "1"))
	}
	lines := keptFileWorld(keptDriver, "NOTE = f'''{Pending}\nPending {\nPending}\nPending'''\n", "")
	expectLeftovers(t, lines, stringLeftovers(keptDriver, "2", "4"))
	// fields the reader cannot read: the whole token is searched
	for _, text := range []string{`f"{Pending"`, `f"{Pending:>4"`, `f"{a)}{Pending}"`, `f"\N{Pending"`,
		`f'''{Pending'''`, `f'''{Pending:>4'''`} {
		expectLeftovers(t, keptFileWorld(keptDriver, "NOTE = "+text+"\n", ""), stringLeftovers(keptDriver, "1"))
	}
}

// TestQualifiedInPythonTextRefused holds a qualified spelling in a Python file's code, comment and strings, and a
// distinctive one in the code and the comment the rename adds: both are searched in the whole text.
func TestQualifiedInPythonTextRefused(t *testing.T) {
	t.Parallel()
	const lines = "x = p.Pending\n# p.Pending\ny = 'p.Pending'\nz = f'{p.Pending} and'\n# p.Pending\n"
	var want []string
	for _, line := range []string{"1", "2", "3", "4", "5"} {
		want = append(want, "leftover "+keptDriver+":"+line+`: "p.Pending" (qualified)`)
	}
	expectLeftovers(t, keptFileWorld(keptDriver, lines, ""), want)
	w := keptFileWorld(keptDriver, "DEPTH = 1\n", "Pending = 1  # 1\n# Pending\nz = 'Pending'\n")
	w.goBefore = w.goBefore[:2]
	expectScan(t, w, []string{"distinctive: Pending"}, []string{`leftover ` + keptDriver + `:1: "Pending" (distinctive)`,
		`leftover ` + keptDriver + `:2: "Pending" (distinctive)`, `leftover ` + keptDriver + `:3: "Pending" (distinctive)`}, nil)
}

// TestUnreadablePythonSearchedByLine: a Python file the string reader cannot read (a carriage return, a string left
// open) is searched line by line before '#', its code included.
func TestUnreadablePythonSearchedByLine(t *testing.T) {
	t.Parallel()
	for _, before := range []string{"x = 1\r\nPending = 1  # Pending\r\n", "x = 'it\nPending = 1  # Pending\n",
		"x = 1  # '\nPending = \"\"\"a # b\n"} {
		expectLeftovers(t, keptFileWorld(keptDriver, before, ""), stringLeftovers(keptDriver, "2"))
	}
	expectLeftovers(t, keptFileWorld(keptDriver, "x = 1  # Pending\r\n", ""), nil)
}

// TestEditScopePythonLiteral holds literals entries on a driver in p's fixed set: one inside a string token is covered,
// the bare spelling in Python code, an f-string's field included, is outside the leftover scan.
func TestEditScopePythonLiteral(t *testing.T) {
	t.Parallel()
	const refusal = `literals[0]: ` + keptDriver + `:2: "table" → "isComposite" is outside the leftover scan of table ` +
		`(not qualified, not distinctive, ` + keptDriver + ` not in its fixed set)`
	for _, c := range []struct {
		line, from string
		want       []string
	}{
		{`NOTE = "see table"`, "table", nil},
		{`NOTE = "see table"`, `\"see table\"`, nil},
		{`NOTE = f"see table"`, `\"see table\"`, nil},
		{`NOTE = f"{depth} table"`, " table", nil},
		{`NOTE = f"{depth['table']}"`, "'table'", nil},
		{`NOTE = p.table`, "p.table", nil},
		{`table = 1`, "table", []string{refusal}},
		{`NOTE = 'a' + table`, "table", []string{refusal}},
		{`NOTE = f"{table}"`, "table", []string{refusal}},
		{`NOTE = f"{table}"`, `\"{table}\"`, []string{refusal}},
	} {
		to := strings.Replace(c.from, "table", "isComposite", 1)
		w := editScopeWorld{
			goBefore:    []string{"p/p.go", tableDecl, "q/q.go", otherTable},
			otherBefore: map[string]string{keptDriver: "TARGET = \"p/p.go\"\n" + c.line + "\n"},
			mapJSON: renameMapJSON("p", "table", "isComposite",
				`"literals": [{"file": "`+keptDriver+`", "line": 2, "from": "`+c.from+`", "to": "`+to+`"}]`),
		}
		expectEditScope(t, w, c.want)
	}
}
