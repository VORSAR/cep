package main

import (
	"slices"
	"testing"
)

// TestPythonStringsOutsideDocstrings: the bodies of a Python file's string tokens, comments and docstrings left out
// (FIX-ROUND F-MD-PY). The wanted bodies are read off each source by hand.
func TestPythonStringsOutsideDocstrings(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		{"single quotes", "T = 'a.md'\n", []string{"a.md"}},
		{"double quotes", "T = \"a.md\"\n", []string{"a.md"}},
		{"triple quotes", "T = '''a.md\n'b' ''' + \"\"\"c.md \"d\" \"\"\"\n", []string{"a.md\n'b' ", "c.md \"d\" "}},
		{"prefixes", "T = [r'a', b'b', f'c', u'd', Rb'e', fR'f', t'g']\n", []string{"a", "b", "c", "d", "e", "f", "g"}},
		{"a comment", "T = 1  # 'a.md'\n# \"b.md\"\n", nil},
		{"a # inside a string", "T = 'a # b.md'  # 'c'\n", []string{"a # b.md"}},
		{"an escaped quote", `T = 'a\'b' + r'c\'d'` + "\n", []string{`a\'b`, `c\'d`}},
		{"empty strings", "T = ['', \"\", '''''', 'a']\n", []string{"", "", "", "a"}},
		{"an unclosed string ends with its line", "T = 'a\nU = 'b'\n", []string{"a", "b"}},
		{"an unclosed triple quote runs to the end", "T = '''a\nb", []string{"a\nb"}},
		{"a module docstring", "#!/usr/bin/env python3\n\n\"\"\"a.md\"\"\"\nT = 'b'\n", []string{"b"}},
		{"a module docstring after a byte order mark", "\ufeff'''a.md'''\nT = 'b'\n", []string{"b"}},
		{"a second statement string", "'a'\n'b'\n", []string{"b"}},
		{"a class docstring", "class C(B):  # why: not\n    'a'\n    x = 'b'\n", []string{"b"}},
		{"a def docstring under a long header", "@d('z')\ndef f(\n    a: int = 1,\n) -> dict[str, int]:\n\n" +
			"    # note\n    r\"\"\"a\"\"\"  # more\n    return 'b'\n", []string{"z", "b"}},
		{"an async def docstring", "async def f():\n    'a'\n    'b'\n", []string{"b"}},
		{"an if body's first string", "if x:\n    'a'\n", []string{"a"}},
		{"an f-string first", "def f():\n    f'a'\n", []string{"a"}},
		{"a bytes first", "def f():\n    b'a'\n", []string{"a"}},
		{"a docstring on the header's line", "def f(a: int = {1: 2}[1]) -> int: 'a'\n", nil},
		{"a second statement on the header's line", "class C: x = 1; 'a'\n", []string{"a"}},
		{"strings joined as a docstring", "'a' r'b' \\\n  u'c'\n", nil},
		{"a docstring joined with an f-string", "'a' f'b'\n", []string{"a", "b"}},
		{"a docstring in brackets", "(('a'\n 'b'))\n", nil},
		{"a docstring in brackets, called", "('a')('b')\n", []string{"a", "b"}},
		{"a docstring before a semicolon", "'a'; T = 'b'\n", []string{"b"}},
		{"a string after a one-line body", "def f(): 'a'\n'b'\n", []string{"b"}},
		{"a lambda as the result's annotation", "def f() -> lambda: 1: 'a'\n", []string{"a"}},
		{"a method called on the first string", "'a'.strip()\n", []string{"a"}},
		{"a string in a tuple first", "('a',\n 'b')\n", []string{"a", "b"}},
		{"a string in brackets after a header", "def f():\n    x = [\n        'a',\n    ]\n", []string{"a"}},
		{"a backslash joins the lines", "def f():\n    x = \\\n        'a'\n", []string{"a"}},
		{"a one-line def, then a string", "def f(): pass\n'a'\n", []string{"a"}},
		{"a def keyword as a prefix of a name", "default:\n    'a'\n", []string{"a"}},
		{"a nested quote in an f-string field", `T = f"{d["a.md"]}/b" + 'c'` + "\n", []string{`{d["a.md"]}/b`, "c"}},
		{"doubled braces in an f-string", `T = f"{{" + 'a'` + "\n", []string{"{{", "a"}},
		{"a brace in a plain string", `T = "{" + 'a'` + "\n", []string{"{", "a"}},
		{"a quote as a field's fill character", `T = f"{x:'>5}/a"` + "\n" + `U = "b"` + "\n", []string{`{x:'>5}/a`, "b"}},
		{"a field with an escape before it", `T = f"\"{x}"` + " + 'a'\n", []string{`\"{x}`, "a"}},
		{"a name ending in a prefix letter", "T = bar\"a\"\n", []string{"a"}},
	} {
		if got := pythonStringsOutsideDocstrings([]byte(c.src)); !slices.Equal(got, c.want) {
			t.Errorf("%s: pythonStringsOutsideDocstrings(%q) = %q, want %q", c.name, c.src, got, c.want)
		}
	}
}

// TestIsReadablePython: a Python file the reader cannot tell apart into strings, comments and code is none it reads
// (FIX-ROUND D-MD); the rows are Python's own rules, by hand.
func TestIsReadablePython(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		src  string
		want bool
	}{
		{"", true},
		{"A = {'a': [(1)]}  # (\r\n", true},
		{"A = f\"{d[\"k\"]}\" + '''(''' + r'\\''\n", true},
		{"def (\n", false},
		{"A = 1)\n", false},
		{"A = (1]\n", false},
		{"A = 'x\n", false},
		{"A = \"\"\"x\n\"\"\n", false},
		{"\ufeffA = 1\n", false},
		{"A = 1\rB = 2\n", false},
		{"A = '\x00'\n", false},
	} {
		if got := isReadablePython([]byte(c.src)); got != c.want {
			t.Errorf("isReadablePython(%q) = %t, want %t", c.src, got, c.want)
		}
	}
}

// TestChangedMarkdownReadByPythonIsRuleT: a changed .md whose repo path a .py file holds in a string that is not a
// docstring is rule T; one named only in a comment or a docstring is still read by the reviewers.
func TestChangedMarkdownReadByPythonIsRuleT(t *testing.T) {
	t.Parallel()
	source := "\"\"\"Reads docs/y/module.md.\"\"\"\nPATH = \"docs/x/table.md\"  # not docs/y/comment.md\n\n\n" +
		"def read(root):\n    '''Reads docs/y/function.md.'''\n    return f'{root}/docs/x/joined.md'\n"
	want := map[string]changedFileKind{
		"docs/x/table.md":    changedFileRuleT,
		"docs/x/joined.md":   changedFileRuleT,
		"docs/y/module.md":   changedFileReadByReviewers,
		"docs/y/function.md": changedFileReadByReviewers,
		"docs/y/comment.md":  changedFileReadByReviewers,
	}
	var changed []string
	tracked := map[string]bool{"gate/reader.py": true}
	for p := range want {
		changed = append(changed, p)
		tracked[p] = true
	}
	before := side{files: map[string][]byte{"gate/reader.py": []byte(source)}, changed: changed, tracked: tracked}
	after := side{files: map[string][]byte{}, changed: changed, tracked: tracked}
	got := changedFileRules(changed, &renameMap{}, "", before, after)
	for p, kind := range want {
		if got[p] != kind {
			t.Errorf("changedFileRules: %s is kind %d, want %d", p, got[p], kind)
		}
	}
}
