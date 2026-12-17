"""Compares one rename map's plant-backed entries with their plant files and approved exceptions.

    python3 -I -B .github/reproof/plants.py <tools worktree> <parent> <commit> <head> <map> <astequal output file|->
        [<testlist lost lines file|->] [<corrected plant id>,...|->]

Run from the repository. Each group of the map holding a `changed` or `removed` entry (read at <commit>) whose proof
lists plant files is judged once by the tools commit's testledger.plant_findings: changed entries joined as astequal's
changed groups are, each group's old ids its members defined at the parent and its new ids those defined at the commit.
The plants of the harness's new-plants/<map> are judged beside the map's own plant file's. A kept check of a Go test
the commit left as it was needs no plant, though astequal cuts the whole group at one first change. Each plant file's
plants are dealt to the groups listing it: a plant is a group's when its before target is one of the group's old ids
(an added plant: its after target one of the new ids); a plant no listing group owns is judged in each of them, so its
targets are named. Go units are the astequal -renames proof's `touched`/`added`/`kept`/`computation` lines (the file
given); Python units are computed with the tools commit's testledger.assertion_units (the tests' bodies, then the class
methods only the group's tests reach), classify_units and statement_sequence on the parent's and the commit's modules,
a kept unit marked before the first change by the design's cut (a changed helper's kept unit by the same cut within the
helper). A check several groups reach (a shared helper's) counts once for the commit: a group whose plants do not cover
it is fed its units without it when another group reaching it holds a plant covering it, judged there; a shared check
no group plants is a finding in each group. A mutation is judged within each group only: plants of two groups' tests
may share one. A group's lost subtests are the `testlist: lost <old test id>/<sub path>` lines (the file given) of its
old ids. Approved exceptions are the rows of the table `## Owner-approved plant exceptions` in
docs/sprints/s1-1c-13-record.md at <head> and in the harness's .github/reproof/approved-exceptions.md (none when
neither holds the table), each row `| <map> | <file>:<line> | <reason> | <decisions.md#anchor> |`, the anchor a heading
of docs/sprints/decisions.md at <head>. Each corrected plant id given (a plant whose record the harness corrected) must
name, by its place and its successor, a check of a group that owns it: its line says which, and a place that is none is
a finding, as is an id no plant file holds. Prints each finding, then one summary line; exit 0 with no finding, 1 with
findings, 2 when an input cannot be read.
"""

import ast
import collections
import dataclasses
import functools
import json
import os
import re
import subprocess
import sys

RECORD = "docs/sprints/s1-1c-13-record.md"
DECISIONS = "docs/sprints/decisions.md"
TABLE = "## Owner-approved plant exceptions"
# The same table kept beside the harness, read too when present, for approvals the record at <head> does not hold.
HARNESS_TABLE = ".github/reproof/approved-exceptions.md"
# Plants written after the commits, one file per map, each run against its commit by the newplants workflow: it passed
# clean and failed at the check it covers. They are judged beside the plants of the map's own plant file.
NEW_PLANTS = ".github/reproof/new-plants"
_shown: dict[tuple[str, str], str | None] = {}


def show(rev: str, path: str) -> str | None:
    """The file's text at rev, or None when rev has no such file."""
    key = (rev, path)
    if key not in _shown:
        done = subprocess.run(["git", "show", f"{rev}:{path}"], capture_output=True, check=False)
        _shown[key] = None if done.returncode else done.stdout.decode("utf-8", errors="replace")
    return _shown[key]


def go_declarations(rev: str, directory: str) -> dict[str, tuple[str, int, int, str, set[str]]]:
    """Each top-level declaration of the directory's test files at rev, by `<file>:<line>` of its first line: (file,
    first line, last line, text, the names it declares). A declaration runs to the next one's first line, less the
    comment and blank lines before that."""
    listed = subprocess.run(["git", "ls-tree", "--name-only", rev, f"{directory}/"], capture_output=True, check=True)
    found = {}
    for path in listed.stdout.decode("utf-8").split():
        if not path.endswith("_test.go"):
            continue
        lines = (show(rev, path) or "").splitlines()
        starts = [n for n, ln in enumerate(lines) if re.match(r"(func|var|const|type)\b", ln)]
        for start, stop in zip(starts, [*starts[1:], len(lines)], strict=True):
            end = stop
            while end > start + 1 and (not lines[end - 1].strip() or lines[end - 1].startswith("//")):
                end -= 1
            text = "\n".join(lines[start:end])
            head = re.match(r"(?:func(?: \([^)]*\))?|var|const|type) (\w+)", text)
            names = {head.group(1)} if head else set(re.findall(r"^\t(\w+)", text, re.M))
            found[f"{path}:{start + 1}"] = (path, start + 1, end, text, names)
    return found


def untouched_go_checks(testledger, olds: list[str], news: list[str], parent: str, sha: str) -> list[tuple]:
    """(file, first line, last line, test id) at the parent of each Go test the commit left as it was: defined at both
    sides with one text, reaching no declaration of its package's test files whose text differs, in a commit that
    changes no other Go file. astequal cuts a group's bodies at one first change; such a test has none of its own. A
    text with an odd number of back quotes may be cut inside a raw string, so its test is not judged untouched."""
    done = subprocess.run(["git", "diff", "--name-only", "--no-renames", parent, sha], capture_output=True, check=True)
    changed = done.stdout.decode("utf-8").split()
    if any(f.endswith(".go") and not f.endswith("_test.go") for f in changed):
        return []
    kept = []
    for test in sorted(set(olds) & set(news)):
        directory, name = testledger._test_dir(test), test.rpartition(".")[2]
        before, after = go_declarations(parent, directory), go_declarations(sha, directory)
        texts = [collections.Counter(d[3] for d in side.values()) for side in (before, after)]
        differs = {
            n for a, b in ((before, texts[1]), (after, texts[0])) for d in a.values() if d[3] not in b for n in d[4]
        }
        mine = [d for d in before.values() if name in d[4] and d[3].startswith("func ")]
        if len(mine) != 1 or mine[0][3] not in texts[1] or mine[0][3].count("`") % 2:
            continue
        reached, todo = set(), [mine[0][3]]
        while todo:
            for word in set(re.findall(r"\w+", todo.pop())) - reached:
                reached.add(word)
                todo += [d[3] for d in before.values() if word in d[4]]
        if not reached & differs:
            kept.append((mine[0][0], mine[0][1], mine[0][2], test))
    return kept


def module_function(rev: str, place: str) -> str | None:
    """The module-level function of a Python file whose lines hold the place, `<file>:<line>`; None for any other."""
    path, _, line = place.rpartition(":")
    for node in ast.parse(show(rev, path) or "").body if path.endswith(".py") else ():
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)) and node.lineno <= int(line) <= node.end_lineno:
            return node.name
    return None


def approved_rows(record: str | None) -> dict[tuple[str, str], str]:
    """(map path, unit) -> decision link, from the record's table rows `| <map> | <unit> | <reason> | <link> |`."""
    rows: dict[tuple[str, str], str] = {}
    if record is None or TABLE not in record:
        return rows
    for line in record.split(TABLE, 1)[1].splitlines()[1:]:
        if line.startswith("#"):
            break
        cells = [c.strip() for c in line.strip().strip("|").split("|")]
        if len(cells) != 4 or set(cells[0]) <= {"-", ":", " "} or cells[0] == "map":
            continue
        link = re.sub(r"^\[[^\]]*\]\(([^)]*)\)$", r"\1", cells[3])
        rows[cells[0].strip("`"), cells[1].strip("`")] = link
    return rows


def anchors(testledger, decisions: str | None) -> set[str]:
    """The slug of every heading of decisions.md."""
    if decisions is None:
        return set()
    return {testledger.decision_slug(ln.lstrip("#").strip()) for ln in decisions.splitlines() if ln.startswith("#")}


def py_parts(test_id: str) -> tuple[str, str]:
    """(module path, Class.method) of a py: test id."""
    parts = test_id.removeprefix("py:").split(".")
    return "/".join(parts[:-2]) + ".py", ".".join(parts[-2:])


def support_of(rev: str, path: str, text: str) -> dict[str, str]:
    """Each repository module the test module imports (a module or a name in one), path -> text at rev."""
    found: dict[str, str] = {}
    for node in ast.walk(ast.parse(text)):
        names: list[str] = []
        if isinstance(node, ast.Import):
            names = [a.name for a in node.names]
        elif isinstance(node, ast.ImportFrom) and node.module and not node.level:
            names = [node.module, *(f"{node.module}.{a.name}" for a in node.names)]
        for name in names:
            candidate = name.replace(".", "/") + ".py"
            body = None if candidate == path else show(rev, candidate)
            if body is not None:
                found[candidate] = body
    return dict(sorted(found.items()))


NAMES = re.compile(r"(?:id|attr)='(\w+)'")


@functools.cache
def within_reach(rev: str, module: str) -> frozenset[str]:
    """The module and every repository module it imports, directly or through one it imports, at rev."""
    seen, todo = {module}, [module]
    while todo:
        path = todo.pop().replace(".", "/") + ".py"
        text = show(rev, path)
        for found in support_of(rev, path, text) if text is not None else ():
            name = found.removesuffix(".py").replace("/", ".")
            if name not in seen:
                seen.add(name)
                todo.append(name)
    return frozenset(seen)


def body_elements(testledger, body, path: str, loops: tuple[str, ...], in_def: bool, out: list) -> None:
    """The elements of one body as testledger's statement sequence walks it, a bare check included as an element of
    its own (an assertion unit in its source place), each (path, text, line, enclosing loop bodies, in a nested def)."""
    counts: collections.Counter[str] = collections.Counter()
    for node in body:
        kind, bodies = testledger._labelled(node)
        if not kind:
            out.append((path, testledger._text(node), node.lineno, loops, in_def))
            continue
        counts[kind] += 1
        header = testledger._header(node)
        out.append((path, testledger._text(header), node.lineno, loops, in_def))
        for label, inner, clause in bodies:
            where = f"{path}/{kind}#{counts[kind]}:{label}"
            if clause is not None:
                guard = node.cases[int(label.partition("#")[2]) - 1].guard if isinstance(node, ast.Match) else None
                text = testledger._text(clause) + ("" if guard is None else f" if {testledger._text(guard)}")
                out.append((where, text, getattr(clause, "lineno", node.lineno), loops, in_def))
            inner_loops = (*loops, where) if kind in ("for", "while") and label == "body" else loops
            body_elements(testledger, inner, where, inner_loops, in_def or kind in ("func", "class"), out)


def defining(rev: str, path: str, qual: str, text: str) -> tuple[str, str, str]:
    """Where a test method is defined: (module path, Class.method, module text) of the class in the test class's bases
    (depth first, in the module or a module it imports) whose body defines the method, so an inherited run's units are
    its defining method's; the test's own when its class defines it or no base does."""
    cls_name, _, method = qual.partition(".")
    seen: set[str] = set()

    def look(name: str, where: str, body: str) -> tuple[str, str, str] | None:
        modules = {where: body, **support_of(rev, where, body)}
        for module_path, module_text in modules.items():
            cls = next((n for n in ast.parse(module_text).body if isinstance(n, ast.ClassDef) and n.name == name), None)
            if cls is None or f"{module_path}:{name}" in seen:
                continue
            seen.add(f"{module_path}:{name}")
            if any(isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef)) and n.name == method for n in cls.body):
                return module_path, f"{name}.{method}", module_text
            for base in cls.bases:
                base_name = (
                    base.id if isinstance(base, ast.Name) else base.attr if isinstance(base, ast.Attribute) else ""
                )
                if base_name and (found := look(base_name, module_path, module_text)):
                    return found
            return None
        return None

    return look(cls_name, path, text) or (path, qual, text)


def helper_units(
    testledger,
    rev: str,
    other: str,
    modules: dict[str, str],
    ids: list[str],
    listed: set[str],
    place: dict[int, str],
    helper_of: dict[int, str],
    other_ids: list[str],
) -> list:
    """The assertion units of the group's helpers, the class methods §2.6.2 item 3 accepts: a method
    rename_pybodies.reached_helpers gives for the group's tests and for no test the map does not list (the tests those
    of the group's modules and of every test module at rev that imports one of the support modules), no test method (a
    test is no helper), and one whose text differs at the other side (other) or that the other side lacks (an
    unchanged helper is no helper of the change); each method's units as testledger.assertion_units gives them (a
    method with no assertion call has none). helper_of takes each unit's helper key, so its cut is the helper's."""
    own = {py_parts(i)[0] for i in ids}
    every = dict(modules)
    for support in sorted(set(modules) - own):
        word = support.removesuffix(".py").rpartition("/")[2]
        done = subprocess.run(
            ["git", "grep", "-l", "-w", word, rev, "--", ":(glob)**/test_*.py"], capture_output=True, check=False
        )
        for hit in sorted(done.stdout.decode("utf-8", errors="replace").split()):
            path = hit.partition(":")[2]
            text = show(rev, path) if path not in every else every[path]
            if text is not None and support in support_of(rev, path, text):
                every.setdefault(path, text)
                every.update({p: t for p, t in support_of(rev, path, text).items() if p not in every})
    index = testledger.rename_scopes.index_modules(dict(every))
    reach = testledger.rename_pybodies.reached_helpers(every, ids)
    others = (
        {
            o
            for module in sorted(
                p.removesuffix(".py").replace("/", ".") for p in every if os.path.basename(p).startswith("test_")
            )
            for o in testledger.rename_pybodies._test_ids(index, module)
        }
        - set(ids)
        - listed
    )
    if others:
        reach -= testledger.rename_pybodies.reached_helpers(every, sorted(others))
    # A test method is no helper: a use of its class (a borrowed `Base.method`) reaches every member of the class,
    # its tests too, and reached_helpers leaves only its own roots out.
    reach -= {testledger.rename_pybodies.root_key(index, t) for t in [*others, *ids, *listed]}
    out = []
    for key in sorted(reach):
        module, _, qual = key.partition(":")
        node = testledger.rename_pybodies.object_node(index, key)
        text = every.get(module.replace(".", "/") + ".py")
        if text is None or qual.count(".") != 1 or not isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            continue
        if method_text(testledger, rev, key) == method_text(testledger, other, key):
            continue  # an unchanged helper is not one of the group's: only a differing, added or absent one is
        if moved_from(testledger, rev, other, key, other_ids) is not None:
            continue  # nor is one moved with its class, its text the other side's method's byte for byte
        support = {p: t for p, t in every.items() if p != module.replace(".", "/") + ".py"}
        for u in testledger.assertion_units(text, qual, support):
            if not u.mark:
                place[id(u)] = f"{module.replace('.', '/')}.py:{u.line}"
                helper_of[id(u)] = key
                out.append(u)
    return out


def method_node(rev: str, key: str):
    """A class method's def node at rev, <module>:<Class>.<method>; None when rev's module has no such method."""
    module, _, qual = key.partition(":")
    cls_name, _, method = qual.partition(".")
    text = show(rev, module.replace(".", "/") + ".py")
    if text is None:
        return None
    cls = next((n for n in ast.parse(text).body if isinstance(n, ast.ClassDef) and n.name == cls_name), None)
    return next(
        (
            n
            for n in (cls.body if cls else [])
            if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef)) and n.name == method
        ),
        None,
    )


def moved_from(testledger, rev: str, other: str, key: str, other_ids: list[str]) -> str | None:
    """The method a helper absent at the other side was moved from with the group's test: the same module's method of
    the same name in the class of one of the other side's group tests, whose text there is the helper's at rev; None
    when the other side defines the helper itself or no such method is there."""
    if method_text(testledger, other, key) is not None:
        return None
    module, _, qual = key.partition(":")
    mine = method_text(testledger, rev, key)
    method = qual.partition(".")[2]
    for test_id in other_ids:
        path, test_qual = py_parts(test_id)
        twin = f"{path.removesuffix('.py').replace('/', '.')}:{test_qual.partition('.')[0]}.{method}"
        if twin.partition(":")[0] == module and twin != key and method_text(testledger, other, twin) == mine:
            return twin
    return None


def object_text(rev: str, key: str) -> str | None:
    """An object's definition text at rev, positions out: the module's top-level (or a class's, for a dotted name)
    def, class or assignment of the name a statement_sequence object key (helper:<module>:<qual> or
    pkg:<module>:<qual>) names; None when rev's module has none or the key has another form."""
    kind, _, rest = key.partition(":")
    module, _, qual = rest.partition(":")
    if kind not in ("helper", "pkg") or not qual:
        return None
    text = show(rev, module.replace(".", "/") + ".py")
    if text is None:
        return None
    body = ast.parse(text).body
    *outer, name = qual.split(".")
    for part in outer:
        cls = next((n for n in body if isinstance(n, ast.ClassDef) and n.name == part), None)
        if cls is None:
            return None
        body = cls.body
    found = [
        n
        for n in body
        if (isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)) and n.name == name)
        or (isinstance(n, ast.Assign) and any(isinstance(t, ast.Name) and t.id == name for t in n.targets))
        or (isinstance(n, ast.AnnAssign) and isinstance(n.target, ast.Name) and n.target.id == name)
    ]
    return "\n".join(ast.dump(n) for n in found) or None


def method_text(testledger, rev: str, key: str) -> str | None:
    """A class method's text at rev, <module>:<Class>.<method>, positions and its docstring out; None when rev's
    module has no such method."""
    node = method_node(rev, key)
    if node is None:
        return None
    body = testledger.renamecheck.without_docstring(node.body)
    return "\n".join([ast.dump(node.args), *(ast.dump(d) for d in node.decorator_list), *(ast.dump(b) for b in body)])


def helper_elements(testledger, rev: str, key: str) -> list:
    """A helper method's elements at rev as a test body's are walked, its def line (arguments and decorators) the
    first, so a changed signature is a change before every check: each (path, text, place, enclosing loop bodies, in
    a nested def); none when rev's module has no such method."""
    node = method_node(rev, key)
    if node is None:
        return []
    path = key.partition(":")[0].replace(".", "/") + ".py"
    found: list = []
    body_elements(testledger, testledger.renamecheck.without_docstring(node.body), "helper", (), False, found)
    header = testledger._text(testledger._header(node))
    return [
        ("helper", header, f"{path}:{node.lineno}", (), False),
        *cleanups_last([(p, t, f"{path}:{line}", loops, in_def) for p, t, line, loops, in_def in found]),
    ]


CLEANUP = re.compile(r"^Expr\(value=Call\(func=(?:Attribute\(value=Name\(id='self'\), attr|Name\(id)='addCleanup'")


def cleanups_last(elements: list) -> list:
    """The elements with each cleanup registration (a bare `self.addCleanup(...)` call) moved to the end, in order, as
    astequal moves cleanup literals: a cleanup runs after the body, so neither its place nor what it names (a changed
    helper it registers) changes a check of the body."""
    return [e for e in elements if not CLEANUP.match(e[1])] + [e for e in elements if CLEANUP.match(e[1])]


def rooted(path: str, k: int) -> str:
    """An element path of the group's k-th test body (test#k...) as its body's own, rooted at `test`."""
    root = f"test#{k}"
    return "test" + path.removeprefix(root) if path == root or path.startswith(root + "/") else path


def first_change(el_before: list, el_after: list, hot_before: set[str], hot_after: set[str]) -> int:
    """The cut's d over one body's elements (a test group's bodies, or one helper's): the first index where the
    elements' (path, text) differ, past both ends when they agree, or, earlier, the first element of a side naming
    one of that side's hot names (a changed helper or object, or one reaching it)."""
    n = min(len(el_before), len(el_after))
    d = next((i for i in range(n) if el_before[i][:2] != el_after[i][:2]), n)
    if len(el_before) == len(el_after) and d == n:
        d = len(el_before)
    for hot, elements in ((hot_before, el_before), (hot_after, el_after)):
        d = min(d, next((i for i, e in enumerate(elements[:d]) if set(NAMES.findall(e[1])) & hot), d))
    return d


def before_the_cut(elements: list, i: int | None, d: int) -> bool:
    """Whether the element at i lies before the cut d: below d, in no nested def or lambda body and in no loop whose
    body holds an element at or after d."""
    if i is None or i >= d:
        return False
    _, _, _, loops, in_def = elements[i]
    if in_def:
        return False
    return not any(p == loop or p.startswith(loop + "/") for loop in loops for p, *_ in elements[d:])


def py_units(testledger, kind: str, olds: list[str], news: list[str], listed: set[str], parent: str, sha: str):
    """A Python entry's GroupUnits: the old tests' units at the parent against the new tests' at the commit, by
    canonical text, each kept unit marked before the first change as the design's cut and astequal's beforeTheCut
    take it. d is the first index where the group's test-body elements differ (the bodies in the group's order, each
    rooted test#k, a bare check an element of its own), or, earlier, the first element naming a helper or module
    object whose sequence differs, or one reaching it through other reached helpers (names matched by identifier, so
    more elements reach than call). A kept unit needs no plant when its element lies below d, in no nested def or
    lambda body and in no loop whose body holds an element at or after d. computation is the multiset difference of
    the sequences of (path, text), at least 1 when they differ in order only. A changed helper's kept unit is cut the
    same way within the helper: its d the first index where the helper's elements (its def line first) differ at the
    two sides, or, earlier, its first element naming another changed or reaching object."""
    place: dict[int, str] = {}
    helper_of: dict[int, str] = {}

    def side(rev: str, other: str, ids: list[str], other_ids: list[str]):
        out, seq, elements, objects, modules, bodies = [], [], [], {}, {}, {}
        for k, test_id in enumerate(ids, 1):
            path, qual = py_parts(test_id)
            text = show(rev, path)
            if text is None:
                raise testledger.Unreadable(f"{path} does not exist at {rev[:12]}")
            path, qual, text = defining(rev, path, qual, text)
            support = support_of(rev, path, text)
            for u in testledger.assertion_units(text, qual, support):
                place[id(u)] = f"{path}:{u.line}"
                out.append(u)
            # A helper or object two tests of the group reach is one object, taken from the first.
            known = set(objects)
            for p, t in testledger.statement_sequence(text, qual, support, path=path):
                root = f"test#{k}" if p == "test" or p.startswith("test/") else ""
                seq.append((root + p.removeprefix("test") if root else p, t))
                if not root and p.split("/", 1)[0] not in known:
                    objects.setdefault(p.split("/", 1)[0], []).append((p, t))
            cls_name, _, method = qual.partition(".")
            tree = ast.parse(text)
            cls = next((n for n in tree.body if isinstance(n, ast.ClassDef) and n.name == cls_name), None)
            test = next(
                n for n in cls.body if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef)) and n.name == method
            )
            found: list = []
            body_elements(
                testledger, testledger.renamecheck.without_docstring(test.body), f"test#{k}", (), False, found
            )
            mine = cleanups_last([(p, t, f"{path}:{line}", loops, in_def) for p, t, line, loops, in_def in found])
            elements += mine
            bodies[test_id] = [
                (rooted(p, k), t, where, tuple(rooted(x, k) for x in loops), in_def)
                for p, t, where, loops, in_def in mine
            ]
            modules[path] = text
            modules.update(support)
        out += helper_units(testledger, rev, other, modules, ids, listed, place, helper_of, other_ids)
        return out, seq, elements, objects, bodies

    before, seq_before, el_before, obj_before, bodies_before = side(parent, sha, olds, news)
    if kind == "removed":
        return testledger.GroupUnits(tuple(place[id(u)] for u in before), (), (), 0)
    after, seq_after, el_after, obj_after, bodies_after = side(sha, parent, news, olds)
    split = testledger.classify_units(before, after)
    differ = collections.Counter(seq_before)
    differ.subtract(collections.Counter(seq_after))
    computation = sum(abs(n) for n in differ.values()) or int(seq_before != seq_after)
    # The changed helpers and objects of each side, and those reaching one: an element naming one is a change.
    keys = set(obj_before) | set(obj_after)
    changed = {k for k in keys if obj_before.get(k) != obj_after.get(k)}
    # Only an object whose definition differs at the two revisions is changed: one the walks collect differently (one
    # side's walk reaches it and the other's does not, or reaches it in another order) but whose text is the same at
    # both is not, so a check before the body's first change that names it needs no plant.
    for k in sorted(changed):
        if (text := object_text(parent, k)) is not None and text == object_text(sha, k):
            changed.discard(k)
    # A helper moved with its class, byte for byte, is unchanged at both of its keys.
    for k in sorted(changed):
        rev, other, other_ids = (parent, sha, news) if k in obj_before else (sha, parent, olds)
        if k.startswith("helper:") and (twin := moved_from(testledger, rev, other, k[7:], other_ids)):
            changed -= {k, f"helper:{twin}"}
    word = {k: k.rpartition(":")[2].rpartition(".")[2] for k in keys}
    reaching_of = []
    for rev, objects in ((parent, obj_before), (sha, obj_after)):
        uses = {k: set(NAMES.findall("\n".join(t for _, t in objects[k]))) for k in objects}
        reaching = set(changed)
        # An object reaches only what its own module or one it imports holds: a product module's constant is not the
        # test module's of the same name.
        home = {k: k.split(":")[1] for k in {*uses, *changed}}
        near = {k: within_reach(rev, home[k]) for k in uses}
        while more := {
            k for k in uses if k not in reaching and uses[k] & {word[c] for c in reaching if home[c] in near[k]}
        }:
            reaching |= more
        reaching_of.append(reaching)
    # d: the first textual difference of the test bodies' elements, or earlier an element naming a hot object.
    d = first_change(el_before, el_after, *({word[k] for k in r} for r in reaching_of))
    index = {}
    for i, e in enumerate(el_before):
        index.setdefault(e[2], i)
    # The cut is each test body's own: a test the group holds at both sides is cut at its body's first change (a
    # successor whose body the commit did not touch, past its end), its elements against its own at the commit.
    hot = [{word[k] for k in r} for r in reaching_of]
    body_cut: dict[str, tuple[list, dict[str, int], int]] = {}
    for test_id in sorted(set(bodies_before) & set(bodies_after)):
        b_before, b_after = bodies_before[test_id], bodies_after[test_id]
        b_index: dict[str, int] = {}
        for i, e in enumerate(b_before):
            b_index.setdefault(e[2], i)
        body_cut[f"test#{olds.index(test_id) + 1}"] = (b_before, b_index, first_change(b_before, b_after, *hot))
    # Each changed helper's own cut: its elements at both sides, its hot names those of the objects other than it.
    helper_cut: dict[str, tuple[list, dict[str, int], int]] = {}
    for key in sorted(set(helper_of.values())):
        h_before, h_after = helper_elements(testledger, parent, key), helper_elements(testledger, sha, key)
        own = f"helper:{key}"
        hot = [{word[k] for k in r if k != own} for r in reaching_of]
        h_index: dict[str, int] = {}
        for i, e in enumerate(h_before):
            h_index.setdefault(e[2], i)
        helper_cut[key] = (h_before, h_index, first_change(h_before, h_after, *hot))

    def before_cut(unit) -> bool:
        if unit.mark:
            return False
        if id(unit) in helper_of:
            h_before, h_index, h_d = helper_cut[helper_of[id(unit)]]
            return before_the_cut(h_before, h_index.get(place[id(unit)]), h_d)
        i = index.get(place[id(unit)])
        root = None if i is None else el_before[i][0].split("/", 1)[0]
        if root in body_cut:
            b_before, b_index, b_d = body_cut[root]
            return before_the_cut(b_before, b_index.get(place[id(unit)]), b_d)
        return before_the_cut(el_before, i, d)

    return testledger.GroupUnits(
        tuple(place[id(u)] for u in split.touched),
        tuple(place[id(u)] for u in split.added),
        tuple((place[id(b)], tuple(place[id(a)] for a in afters), before_cut(b)) for b, afters in split.kept),
        computation,
    )


def test_exists(testledger, test_id: str, rev: str) -> bool:
    """Whether the test is defined at rev: a Go test function in its package's test files, or a Python test class of
    the module whose body or a base class's (in the module or a module it imports) defines the method."""
    if test_id.startswith("go:"):
        directory = testledger._test_dir(test_id)
        name = test_id.rpartition(".")[2]
        spec = "*_test.go" if directory == "." else f"{directory}/*_test.go"
        done = subprocess.run(
            ["git", "grep", "-q", "-E", rf"^func {re.escape(name)}\(", rev, "--", f":(glob){spec}"],
            capture_output=True,
            check=False,
        )
        return done.returncode == 0
    path, qual = py_parts(test_id)
    text = show(rev, path)
    if text is None:
        return False
    if not any(isinstance(n, ast.ClassDef) and n.name == qual.partition(".")[0] for n in ast.parse(text).body):
        return False
    # The method of the class itself or of a base: another class of the module defining the name is not it.
    _, where, body = defining(rev, path, qual, text)
    cls_name, _, method = where.partition(".")
    cls = next((n for n in ast.parse(body).body if isinstance(n, ast.ClassDef) and n.name == cls_name), None)
    return cls is not None and any(
        isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef)) and n.name == method for n in cls.body
    )


def mutation_key(testledger, mutate, plant, rev: str) -> str:
    """The plant's mutated files' text at rev, each in canonical form for Python (ast.dump) and as written for Go."""
    if plant.file is not None:
        hunks = [(plant.file, None)]
    else:
        hunks = [(p, h) for p, h in mutate.parse_patch(plant.patch or "")]
    parts = []
    for path, patch_hunks in hunks:
        text = show(rev, path)
        if text is None:
            raise testledger.Unreadable(f"plant {plant.id}: {path} does not exist at {rev[:12]}")
        if patch_hunks is None:
            if text.count(plant.find) != 1:
                raise testledger.Unreadable(
                    f"plant {plant.id}: its find text occurs {text.count(plant.find)} times in {path} at {rev[:12]}"
                )
            mutated = text.replace(plant.find, plant.replace, 1)
        else:
            mutated = mutate.apply(path, text, patch_hunks)
        parts.append(f"{path}\n{ast.dump(ast.parse(mutated)) if path.endswith('.py') else mutated}")
    return "\0".join(parts)


def groups(data: dict) -> list[tuple[str, list[dict]]]:
    """The map's groups that hold a plant-backed entry, each judged once: a removed entry alone; changed entries
    joined, as astequal's changed groups are, when one's id is another's `into` or two share an `into` id (a split's
    or a merge's successors listed as entries too), whether or not each lists plant files."""
    out: list[tuple[str, list[dict]]] = [
        ("removed", [e]) for e in data.get("removed", []) if "plants" in (e.get("proof") or {})
    ]
    changed = list(data.get("changed", []))
    root = list(range(len(changed)))

    def find(k: int) -> int:
        while root[k] != k:
            k = root[k]
        return k

    owner: dict[str, int] = {}
    for k, e in enumerate(changed):
        for test_id in [e["id"], *(e.get("into") or [])]:
            if test_id in owner:
                root[find(k)] = find(owner[test_id])
            else:
                owner[test_id] = k
    joined: dict[int, list[dict]] = {}
    for k, e in enumerate(changed):
        joined.setdefault(find(k), []).append(e)
    backed = [g for _, g in sorted(joined.items()) if any("plants" in (e.get("proof") or {}) for e in g)]
    return [*(("changed", g) for g in backed), *out]


def group_ids(testledger, group: list[dict], parent: str, sha: str) -> tuple[list[str], list[str]]:
    """A changed group's old and new ids as astequal's changed groups take them: every member id (each entry's id and
    its `into` ids, in map order) defined at the parent is old, every one defined at the commit new. So a split whose
    old id survives among its successors keeps that id on both sides."""
    members = list(dict.fromkeys(i for e in group for i in [e["id"], *(e.get("into") or [])]))
    olds = [i for i in members if test_exists(testledger, i, parent)]
    news = [i for i in members if test_exists(testledger, i, sha)]
    return olds, news


def owns(testledger, plant, olds: list[str], news: list[str]) -> bool:
    """Whether the plant is the group's: its before target one of the old ids, or, for an added plant (no before),
    its after target one of the new ids. A plant file one map lists for several entries holds each entry's plants."""
    if plant.before is not None:
        return testledger.plant_target_id(plant.before) in olds
    return testledger.plant_target_id(plant.after) in news


def shared_checks(units_of: list, dealt: list[list]) -> tuple[list, list[list[tuple[str, str, int]]]]:
    """Each group's units as plant_findings is fed them, a check several groups reach (a shared helper's) counted
    once for the commit: a before-side place (touched or kept) among more than one group's before places, or an
    after-side place (added) among more than one group's added places, that the group's own plants do not cover, is
    taken out of the group's units when another group with that place holds a plant covering it, so the check is
    judged once, in that group, with the plant's targets and mutation. A shared check no group plants stays in each
    group's units, a finding in each. Also returns each group's (place, plant id, covering group index) taken out."""
    before = [set(u.touched) | {b for b, _, _ in u.kept} for u in units_of]
    after = [set(u.added) for u in units_of]
    cover_before = [{p.assertion: p.id for p in reversed(ps) if not p.added} for ps in dealt]
    cover_after = [
        {
            **{p.successor: p.id for p in reversed(ps) if p.successor},
            **{p.assertion: p.id for p in reversed(ps) if p.added},
        }
        for ps in dealt
    ]
    out, borrowed = [], []
    for k, units in enumerate(units_of):
        # A place is keyed by its side too: a before place and an after place may share a file and line.
        taken: dict[tuple[str, str], tuple[str, int]] = {}
        for side, places, cover in (("before", before, cover_before), ("after", after, cover_after)):
            for where in sorted(places[k]):
                if where in cover[k]:
                    continue
                by = next(
                    (g for g in range(len(units_of)) if g != k and where in places[g] and where in cover[g]), None
                )
                if by is not None:
                    taken[side, where] = (cover[by][where], by)
        out.append(
            dataclasses.replace(
                units,
                touched=tuple(p for p in units.touched if ("before", p) not in taken),
                kept=tuple(e for e in units.kept if ("before", e[0]) not in taken),
                added=tuple(p for p in units.added if ("after", p) not in taken),
            )
        )
        borrowed.append([(where, plant, by) for (_, where), (plant, by) in sorted(taken.items())])
    return out, borrowed


def check_head(rev: str, place: str) -> str | None:
    """The check statement's head at rev: the place's source line up to its first `(` (the whole line when it has
    none), whitespace collapsed; None when rev has no such line."""
    file, _, line = place.rpartition(":")
    text = show(rev, file)
    if text is None or not line.isdigit() or not 0 < int(line) <= len(text.splitlines()):
        return None
    return " ".join(text.splitlines()[int(line) - 1].partition("(")[0].split())


def exempt_twins(
    units, plants: list, exceptions: list, approved: dict, map_path: str, parent: str, sha: str
) -> tuple[object, list, list[tuple[str, str]]]:
    """An approved exception covers its added twin: an added unit no plant names (as an added plant's assertion or a
    successor) whose group holds exactly one touched unit of the same file and check head (check_head at the parent
    and at the commit) that no plant covers and whose exception the record approves. Each such added unit is fed to
    plant_findings without itself, and a map exception naming it (the twin's exception written on the after side) is
    fed without it too, as its before twin's exception carries it. Returns the units, the exceptions and each
    (added place, its before twin) so paired."""
    named = {p.assertion for p in plants if p.added} | {p.successor for p in plants if p.successor}
    covered = {p.assertion for p in plants if not p.added}
    exempt = {e.unit for e in exceptions}
    twins = [t for t in units.touched if t not in covered and t in exempt and approved.get((map_path, t)) is not None]
    paired: list[tuple[str, str]] = []
    for place in sorted(set(units.added) - named):
        head = check_head(sha, place)
        match = [
            t
            for t in twins
            if t.rpartition(":")[0] == place.rpartition(":")[0] and head is not None and check_head(parent, t) == head
        ]
        if len(match) == 1:
            paired.append((place, match[0]))
    taken = {a for a, _ in paired}
    units = dataclasses.replace(units, added=tuple(p for p in units.added if p not in taken))
    # A place that is a touched check's too keeps its exception: places have no side, and that one is the check's own.
    exceptions = [e for e in exceptions if e.unit not in taken or e.unit in twins]
    return units, exceptions, paired


# Findings the owner decided on in this exact shape, each (map, finding text after the entry prefix): an exception on
# a check a plant covers too, the plant run red by hand because mutate runs Test functions only, not Benchmarks.
DECIDED = {
    (
        "docs/sprints/s1-1c-13-renames/G4-3.json",
        "exception internal/event/decode_bench_test.go:186 is not a kept or touched unit without a plant",
    ),
}


def decided(finding: str, map_path: str, approved: dict, decision_anchors: set[str]) -> str | None:
    """The decision link of a finding DECIDED lists, the one the record's approval row of its unit names when that
    link is a heading of decisions.md; None for any other finding, which stays a finding."""
    text = finding.partition(": ")[2]
    if (map_path, text) not in DECIDED:
        return None
    link = approved.get((map_path, text.split()[1]))
    if link is None or not link.startswith("decisions.md#") or link.partition("#")[2] not in decision_anchors:
        return None
    return link


def own_test(testledger, plant) -> str:
    """The test a plant's fault is planted for: its before target, or an added plant's after target."""
    return testledger.plant_target_id(plant.before if plant.before is not None else plant.after)


def corrected_lines(wanted: list[str], judged: list, dealt: list[list], units_of: list, lost_all: list[str]):
    """(lines, findings) for the plants whose record was corrected: each names a check on its own side, its place a
    touched, kept or lost one of the group's old tests (an added plant's: an added one) and its successor, when it has
    one, an added one."""
    lines: list[str] = []
    findings: list[str] = []
    for plant_id in wanted:
        held = [(k, p) for k, plants in enumerate(dealt) for p in plants if p.id == plant_id]
        if not held:
            findings.append(f"corrected plant {plant_id}: no plant file of the map holds it")
        for k, p in held:
            units, entry_id, olds = units_of[k], judged[k][2], judged[k][3]
            before = {
                **{f"subtest:{x}": "lost" for x in lost_all if any(x.startswith(f"{o}/") for o in olds)},
                **{b: "kept" for b, _, _ in units.kept},
                **dict.fromkeys(units.touched, "touched"),
            }
            added = dict.fromkeys(units.added, "added")
            for where, side in ((p.assertion, added if p.added else before), (p.successor, added)):
                if where is None:
                    continue
                if where in side:
                    lines.append(f"corrected {plant_id}: {where} is a {side[where]} check of {entry_id}")
                else:
                    findings.append(f"corrected plant {plant_id}: {where} is no check of {entry_id} on its side")
    return lines, findings


def main(argv: list[str]) -> int:
    proof, parent, sha, head, map_path, go_file = argv[1:7]
    lost_path = argv[7] if len(argv) > 7 else "-"
    corrected = argv[8].split(",") if len(argv) > 8 and argv[8] != "-" else []
    sys.path.insert(0, proof)
    from gate.bench import mutate, rename_map, testledger

    go_text = ""
    if go_file != "-":
        with open(go_file, encoding="utf-8", errors="replace") as f:
            go_text = f.read()
    try:
        data = json.loads(show(sha, map_path) or "null")
        if not isinstance(data, dict):
            raise testledger.Unreadable(f"{map_path} does not exist at {sha[:12]}")
        approved = approved_rows(show(head, RECORD))
        if os.path.exists(HARNESS_TABLE):
            with open(HARNESS_TABLE, encoding="utf-8") as f:
                approved |= approved_rows(f.read())
        decision_anchors = anchors(testledger, show(head, DECISIONS))
        removed_ids = {e.get("id") for e in data.get("removed", [])}
        # Every test the map lists: a helper only these reach is a helper of each group whose tests reach it.
        listed = {
            i
            for e in [*data.get("changed", []), *data.get("removed", [])]
            for i in [e.get("id"), *(e.get("into") or [])]
        } - {None}
        lines = testledger.parse_proof_lines(go_text)
        lost_all: list[str] = []
        if lost_path != "-":
            with open(lost_path, encoding="utf-8", errors="replace") as f:
                lost_all = sorted(ln.removeprefix("testlist: lost ") for ln in f.read().splitlines() if ln.strip())
        findings: list[str] = []
        settled: list[str] = []
        entries = 0
        # Each group's ids and plant files, then each plant file's plants dealt to the groups listing it.
        judged = []
        for kind, group in groups(data):
            entry_id = next((e["id"] for e in group if e.get("into")), group[0]["id"])
            if kind == "changed":
                olds, news = group_ids(testledger, group, parent, sha)
            else:
                olds, news = [entry_id], []
            files = sorted({p for e in group for p in (e.get("proof") or {}).get("plants", [])})
            judged.append((kind, group, entry_id, olds, news, files))
        by_file: dict[str, list] = {}
        for plant_path in sorted({f for *_, files in judged for f in files}):
            text = show(sha, plant_path)
            if text is not None:
                by_file[plant_path] = list(testledger.parse_plants(plant_path, text))
        new_path = f"{NEW_PLANTS}/{os.path.basename(map_path)}"
        if os.path.exists(new_path):
            own = [f for f in by_file if os.path.basename(f) == os.path.basename(map_path)]
            if len(own) != 1:
                raise testledger.Unreadable(f"{new_path}: the map lists no plant file of its own to add it to")
            with open(new_path, encoding="utf-8") as f:
                added_plants = list(testledger.parse_plants(own[0], f.read()))
            known = {p.id for p in by_file[own[0]]}
            if any(p.id in known for p in added_plants):
                raise testledger.Unreadable(f"{new_path}: an id is already in {own[0]}")
            print(f"new plants beside {own[0]}: {', '.join(p.id for p in added_plants)}")
            for n, p in enumerate(added_plants):
                if p.successor and (function := module_function(sha, p.successor)):
                    # The checker reads assertions in class methods only, so it holds no unit for this place.
                    added_plants[n] = dataclasses.replace(p, successor=None)
                    print(
                        f"new plant {p.id} was seen failing at {p.successor}, in the module function {function}, whose"
                        " checks are no units of the checker's: it is judged by the old check it names"
                    )
            by_file[own[0]] += added_plants
        dealt: list[list] = [[] for _ in judged]
        for plant_path, plants_of_file in by_file.items():
            listing = [k for k, j in enumerate(judged) if plant_path in j[5]]
            for p in plants_of_file:
                mine = [k for k in listing if owns(testledger, p, judged[k][3], judged[k][4])]
                # A plant no listing group owns is judged in each of them, so its targets are named.
                for k in mine or listing:
                    dealt[k].append(p)
        mutations: dict[str, str] = {}
        # Each group's units first: a check several groups reach (a shared helper's) is judged across them.
        units_of: list = []
        news_of: list[list[str]] = []
        for k, (kind, _, test_id, olds, news, _) in enumerate(judged):
            if kind == "removed":
                # A removed test's plants run on a test present at the commit, not removed, of its directory.
                where = testledger._test_dir(test_id)
                news = sorted(
                    {
                        a
                        for a in (testledger.plant_target_id(p.after) for p in dealt[k])
                        if a not in removed_ids and testledger._test_dir(a) == where and test_exists(testledger, a, sha)
                    }
                )
            if test_id.startswith("go:"):
                units = testledger.units_from_lines(lines, olds, news)
                still = untouched_go_checks(testledger, olds, news, parent, sha)
                kept = []
                for place, kept_as, before in units.kept:
                    path, _, line = place.rpartition(":")
                    whole = [x[3] for x in still if x[0] == path and x[1] <= int(line) <= x[2]]
                    if whole and not before:
                        print(f"kept {place} is a check of {whole[0]}, which the commit left as it was")
                    kept.append((place, kept_as, before or bool(whole)))
                units_of.append(dataclasses.replace(units, kept=tuple(kept)))
            else:
                units_of.append(py_units(testledger, kind, olds, news, listed, parent, sha))
            news_of.append(news)
        said, none = corrected_lines(corrected, judged, dealt, units_of, lost_all)
        print("".join(f"{ln}\n" for ln in said), end="")
        findings += none
        units_of, borrowed = shared_checks(units_of, dealt)
        for k, (kind, group, test_id, olds, _, files) in enumerate(judged):
            entries += len(group)
            plants, units, news = dealt[k], units_of[k], news_of[k]
            for plant_path in files:
                if plant_path not in by_file:
                    findings.append(f"{kind} {test_id}: plant file {plant_path} does not exist at {sha[:12]}")
            exceptions = [
                rename_map.PlantException(x.get("unit", ""), x.get("reason", ""))
                for e in group
                for x in (e.get("proof") or {}).get("exceptions", [])
            ]
            lost = [x for x in lost_all if any(x.startswith(f"{o}/") for o in olds)]
            units, exceptions, paired = exempt_twins(units, plants, exceptions, approved, map_path, parent, sha)
            for p in plants:
                if p.id not in mutations:
                    mutations[p.id] = mutation_key(testledger, mutate, p, sha)
            got = testledger.plant_findings(
                test_id,
                kind,
                olds,
                news,
                units,
                lost,
                plants,
                exceptions,
                approved,
                decision_anchors,
                testledger._is_test_or_support,
                map_path=map_path,
                # A mutation is judged within one original test: two tests' checks may share one planted fault even
                # when the map joins the tests into one group.
                mutations={p.id: f"{own_test(testledger, p)}\0{mutations[p.id]}" for p in plants},
            )
            members = "" if len(group) == 1 else f" (with {', '.join(e['id'] for e in group if e['id'] != test_id)})"
            shared = "".join(f"; {where} planted by {by} in group {judged[g][2]}" for where, by, g in borrowed[k])
            shared += "".join(f"; added {a} is the twin of exempt {t}, its exception covering it" for a, t in paired)
            print(
                f"{kind} {test_id}{members}: olds {len(olds)} news {len(news)}; units touched {len(units.touched)}"
                f" added {len(units.added)} kept {len(units.kept)} computation {units.computation}; lost"
                f" {len(lost)}; plants"
                f" {len(plants)}; exceptions {len(exceptions)}; findings {len(got)}{shared}"
            )
            for f in got:
                anchor = decided(f, map_path, approved, decision_anchors)
                if anchor is None:
                    findings.append(f)
                else:
                    settled.append(f"{f}: decided, {anchor}")
    except (testledger.Unreadable, mutate.Refused, LookupError, ValueError, TypeError, AttributeError, OSError) as e:
        print(f"plants {map_path}: unreadable: {type(e).__name__}: {e}")
        return 2
    for f in findings:
        print(f)
    for f in settled:
        print(f)
    told = f", {len(settled)} decided by the owner" if settled else ""
    print(f"plants {map_path}: {entries} entries, {len(findings)} findings{told}")
    return 1 if findings else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
