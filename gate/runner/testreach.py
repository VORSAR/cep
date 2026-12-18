"""The reach rule: test code reads a test or support module only by importing it under its full name, and loading a
test module only binds names.

The testreach row runs `findings` over the gate's Python, and the move proof (gate/bench/renamecheck.py) runs it on
both sides of a commit. With no finding two things hold, and the proof relies on both: every read of a test module's
name is in the source (`visible_reads` lists them), and loading a test module does nothing else.

Test code is every file in a `tests` directory and every proof driver; the rest of gate/ is product code, which only
clauses 1e and 3 judge. One clause each:

1. imports: none relative, none of `*` (1a), none that binds a package holding test code (1b), no test module reached
   through another module's name for it, and nothing imported that the rule cannot find (1c); a test package's
   `__init__.py` holds a docstring only (1d); product code imports no test code (1e);
2. a test module is never a value: its name stands only before a `.<name>` that is read;
3. nothing finds a module or a namespace at run time (`sys.modules`, `globals()`, an import whose name is computed);
4. a module and a class body only import, define and assign, and no name unittest or Python reads on a module is bound;
5. the values, decorators, defaults and base classes evaluated as the module loads have no effect;
6. a test does not read its own module's name or a docstring;
7. a function changes no value the module's tests share, no module or class holds an iterator, and what a test starts
   or changes for the whole process (a patch, the working directory, a signal's handler) it also ends;
8. no string holds an import of a test or support module that exists: the text of a program a child process runs; and
   no child process is given a test module to run: no command that starts Python holds its name or its file, no
   function that starts Python holds either in any text, and unittest is never left to look for tests by itself.

A name is resolved through the file's imports, then through the bindings of each module of gate/ it names. An import
anywhere in a file counts for all of it, so a shadowed name is refused, never missed. Whatever the rule cannot resolve
it refuses: `Reach.uses` gives each occurrence of a test module as a Read or as a Finding, and as nothing else.

What the rule does not see. Of a program (8):
- the import of a support module in text joined from parts (`" ".join`), filled in by `.format` on a name, or holding a
  local name's value: in a function that starts Python, only a test module's name is looked for in such text;
- a test module whose name is put together where nothing starts Python and handed on by a call's result, changed by a
  string's method, or read from a file or the environment; and a command whose interpreter comes so (`self.python()`),
  when no `-m` stands in it;
- a program in a string that has unittest look for tests (`unittest.main(module=None)`);
- a support module run with `-m`: a program of the tests' own belongs in one.
Of shared values (7):
- one that an object is given and a method of the object changes, `Keep(ROWS).fill()`, where `fill` changes `self.rows`;
  and one a dataclass is made with, `Row(ROWS).items.append(1)`;
- one that goes through a function the rule does not follow: a standard one that no list of testreach_shared.py names, a
  method of an object whose class is not in sight, as of a parameter, and a function taken from a table;
- one handed on by an attribute that one function sets from outside the object's class, and another changes;
- one that a function gives back after it returned for a dict and for a list: it is taken for text or a number;
- a class method that only setUpClass names in its own file, called by a test of another file;
- an iterator that setUpClass or a `:=` gives a class or a module, and a stream a test reads (`OUT.read()`);
- the process's own state changed by a function testreach_shared.PROCESS does not name, as os.putenv,
  signal.pthread_sigmask and sys.path.insert, or by one another call is given, `map(os.chdir, ...)`; a patch or a
  context entered by hand, `.__enter__()`, and a patch taken from a list to be started;
- whether what puts the state back, or stops a patch, runs in every case: only that it is there.
Of look-ups (3):
- another test file opened and read as text;
- a module reached through a traceback's or a task's stack, or by xmlrpc.server.resolve_dotted_attribute;
- `getattr(self, name)` with a computed name, which finds a member of the test's own class.

This module is the rule's face. testreach_files.py reads the files, and the clauses are in testreach_reads.py (1, 2,
3, 6 and 8), testreach_loading.py (1d, 4 and 5) and testreach_shared.py (7).

A listed site (tools/allowlists/testreach.json) waives one lookup of clause 3 in one function, and nothing more. Three
of the listed functions look up what they are given: each call of one is judged by what its reason names
(testreach_reads.ASKED).
"""

import ast
from collections import defaultdict
from collections.abc import Collection, Mapping, Sequence

from gate.runner import allowlists
from gate.runner.testreach_files import (
    DEFINITIONS,
    Finding,
    Tree,
    constant_text,
    in_scope,
    is_main_block,
    is_test_code,
    module_name,
)
from gate.runner.testreach_loading import Effects, SetUp
from gate.runner.testreach_reads import Reach, Read, Starters
from gate.runner.testreach_shared import Shared, Values

__all__ = [
    "LIST",
    "Code",
    "Finding",
    "constant_text",
    "findings",
    "in_scope",
    "is_main_block",
    "is_test_code",
    "module_name",
    "sites",
    "visible_reads",
    "waived",
]
RULE = "testreach"
LIST = f"tools/allowlists/{RULE}.json"


class Code:
    """The files of a scope, read once. It needs the whole scope: what a name stands for, and what a call does, is read
    from the other files. A SyntaxError, naming the file, when one does not parse."""

    def __init__(self, texts: Mapping[str, str]) -> None:
        self._tree = Tree(texts)
        self._reaches = {module: Reach(self._tree, file) for module, file in self._tree.files.items()}
        self._reads: dict[tuple[str, str], list[tuple[str, int]]] | None = None

    def findings(self) -> list[Finding]:
        """Every breach of the rule, sorted."""
        found: set[Finding] = set()
        for reach in self._reaches.values():
            found |= {use for use in reach.uses() if isinstance(use, Finding)} | set(reach.lookups())
            found |= set(reach.asked())
        sites = (f.site.partition(" ")[0].partition("::") for f in found if f.site)
        finders = {f"{module_name(path)}.{name}" for path, _, name in sites}
        values = Values(self._tree, self._reaches)
        effects = Effects(self._tree, self._reaches)
        starters = self._starters()
        for reach in self._reaches.values():
            setup = SetUp(reach)
            if reach.file.package and reach.file.test:
                found |= set(setup.package())
            elif reach.file.test:
                found |= {*reach.given_to_finders(finders), *reach.own_names(), *reach.strings()}
                found |= set(reach.programs(starters))
                found |= {
                    *setup.module_names(),
                    *setup.statements(reach.file.tree.body),
                    *Shared(reach, values).shared(),
                }
                found |= set(effects.module(reach.file))
        return sorted(found | set(values.too_far()))

    def _starters(self) -> Starters:
        """The functions of test code that put what they are given in a command that starts Python, themselves or
        through another."""
        tests = [reach for reach in self._reaches.values() if reach.file.test]
        known: Starters = {}
        while True:
            found: Starters = defaultdict(set)
            for reach in tests:
                for name, ends in reach.starters(known).items():
                    found[name] |= ends
            if found == known:
                return known
            known = found

    def visible_reads(self) -> dict[tuple[str, str], list[tuple[str, int]]]:
        """(module, name) -> each (path, line) that reads a test module's name: a from-import of it, or an attribute
        of a name an import binds. With no finding in the files these are all such reads."""
        if self._reads is None:
            reads: dict[tuple[str, str], set[tuple[str, int]]] = defaultdict(set)
            for reach in self._reaches.values():
                for use in reach.uses():
                    if isinstance(use, Read):
                        reads[use.module, use.name].add((use.path, use.line))
            self._reads = {key: sorted(reads[key]) for key in sorted(reads)}
        return self._reads

    def function(self, path: str, qualname: str) -> ast.AST | None:
        """The function or class of a file at a site's qualname; None when the file or the function is not there."""
        file = self._tree.files.get(module_name(path))
        nodes = file.nodes if file is not None else []
        return next((n for n in nodes if isinstance(n, DEFINITIONS) and file.qualname(n) == qualname), None)


def findings(texts: Mapping[str, str]) -> list[Finding]:
    """Every breach of the rule in `texts` (path -> source), sorted."""
    return Code(texts).findings()


def visible_reads(texts: Mapping[str, str]) -> dict[tuple[str, str], list[tuple[str, int]]]:
    """(module, name) -> each (path, line) of `texts` that reads a test module's name."""
    return Code(texts).visible_reads()


def sites(text: str) -> list[str]:
    """The listed sites: the targets of tools/allowlists/testreach.json's text. A ValueError when it is malformed."""
    return [entry.target for entry in allowlists.load(text, RULE).entries]


def waived(found: Sequence[Finding], listed: Collection[str]) -> tuple[list[Finding], list[str]]:
    """(the findings no listed site waives, the listed sites that waive nothing)."""
    live = [f for f in found if not f.site or f.site not in listed]
    used = {f.site for f in found}
    return live, sorted(site for site in set(listed) if site not in used)
