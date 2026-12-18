"""gate/runner/testreach.py: the rule's cases, each a small package of test code judged whole.

Every case is source text with the findings it must give, written by hand from the rule's messages. The world is one
product module, support modules that import each other, and a test module; a case adds or replaces files, most often
gate/x/tests/test_t.py, whose first two lines import unittest and mock. An allowed shape gives no finding, and its
witness is a refused twin in the same file, so silence is the rule's judgement.
"""

import ast
import faulthandler
import os
import unittest

from gate.runner import testreach, testreach_files, testreach_loading
from gate.runner.tests import support

PACKAGE = "gate.x.tests"
T = "gate/x/tests/test_t.py"
C = "gate/x/tests/support_c.py"
PROD = "gate/x/prod.py"
WORLD = {
    "gate/__init__.py": "",
    "gate/x/__init__.py": "",
    "gate/x/tests/__init__.py": '"""The package\'s tests."""\n',
    PROD: (
        "import importlib\nimport os\nimport sys\n\nROOT = '/r'\n\n\n"
        "def run():\n    return os.sep, sys.argv, importlib.abc\n"
    ),
    "gate/x/tests/support_a.py": "ROOT = '/r'\nPATH = '/p'\n",
    "gate/x/tests/support_b.py": (
        "from gate.x.tests.support_a import ROOT\n\nPATH = '/p'\nSEEN = []\n\n\ndef use():\n    return ROOT\n"
    ),
    "gate/x/tests/support_h.py": "from gate.x.tests import support_b\n\n\ndef target():\n    return support_b.PATH\n",
    "gate/x/tests/test_a.py": "ROOT = '/r'\n",
}
HEAD = "import unittest\nfrom unittest import mock\n"
BODY = 3  # the first line of a case's own text
A, B, H = (f"from {PACKAGE} import {name}\n" for name in ("test_a", "support_b", "support_h"))


def method(body: str) -> str:
    """A test method around `body`, which starts on the second line."""
    return "def test(self):\n    " + body.replace("\n", "\n    ") + "\n"


def as_value(name: str, module: str) -> str:
    return f"{name} is the test module {PACKAGE}.{module} used as a value; read its names as {name}.<attribute>"


def through(holder: str, name: str, module: str) -> str:
    module = f"{PACKAGE}.{module}"
    return f"{PACKAGE}.{holder}.{name} is the test module {module}; import {module} itself"


def unbound(module: str, name: str) -> str:
    return f"{PACKAGE}.{module} binds no {name} the check can see"


def lookup(call: str) -> str:
    return f"{call} finds a module or its names at run time; import what is read"


def whole_module(name: str) -> str:
    return f"{name} is set-up for the whole module; put it in the test's class"


def effect(name: str, why: str) -> str:
    return f"{name}'s value has an effect as the module loads: {why}"


def own(what: str) -> str:
    return f"{what} is the module's own name; a moved test would read another"


def shared(name: str) -> str:
    return f"{name} is shared by the module's tests; each test owns its world (testing.md rule 3)"


STATEMENT = "this statement runs as the module loads; move it into a test or a class's setUp"
READS_FILES = "reads the file system; read it in a test, setUp or setUpClass, or a function a test calls"
ITERATOR = "holds an iterator, which the first test that reads it uses up; make it a list or a tuple"
TOO_DEEP = (
    "the rule follows a changed value through 120 values at most, and this one lies further; it refuses what it "
    "cannot follow: make the chain shorter"
)


class Rule(unittest.TestCase):
    """What every case class shares: a world, and the rule's lines over it."""

    maxDiff = None

    def found(self, files: dict[str, str]) -> list[str]:
        return [str(f) for f in testreach.findings({**WORLD, **files})]

    def assertEach(self, cases: dict[str, tuple[str, int, str]], path: str = T) -> None:
        """Each case's text, after the two import lines, gives its one finding at the case's own line."""
        for name, (text, line, want) in cases.items():
            with self.subTest(name):
                self.assertEqual(self.found({path: HEAD + text}), [f"{path}:{BODY - 1 + line}: {want}"])

    def assertAllowed(self, cases: dict[str, str]) -> None:
        """Each case's text gives no finding; with a star import after it, that one finding."""
        for name, text in cases.items():
            with self.subTest(name):
                self.assertEqual(self.found({T: HEAD + text}), [])
                last = (HEAD + text).count("\n") + 1
                witness = f"{T}:{last}: star import from os; import each name"
                self.assertEqual(self.found({T: HEAD + text + "from os import *\n"}), [witness])


class Scope(unittest.TestCase):
    """Which files the rule judges, and as what."""

    def test_the_scope_is_the_gates_python_without_its_fixtures(self):
        judged = ("gate/a.py", "gate/x/tests/test_a.py", "gate/proofs/drivers/support.py")
        # The semantics checks are the one real test module outside gate/; docs/x stands for any other.
        checks = "docs/language/checks/test_semantics.py"
        left_out = ("gate/x/testdata/a.py", "gate/a.json", checks, "docs/x/checks/test_a.py", "tools/a.py")
        self.assertEqual([p for p in (*judged, *left_out) if testreach.in_scope(p)], list(judged))

    def test_test_code_is_what_a_tests_directory_or_the_drivers_hold(self):
        tests = (
            "gate/tests/test_a.py",
            "gate/x/tests/support.py",
            "gate/x/tests/__init__.py",
            "gate/x/tests/deep/b.py",
            "gate/proofs/drivers/test_a.py",
            "gate/x/test_stray.py",
            "gate/x/support_stray.py",
        )
        product = (
            "gate/x/a.py",
            "gate/x/supports.py",
            "gate/x/testdata/tests/test_a.py",
            "gate/proofs/row.py",
            "docs/tests/test_a.py",
        )
        self.assertEqual([p for p in (*tests, *product) if testreach.is_test_code(p)], list(tests))


class Imports(Rule):
    """Clause 1: test code is imported by its full name, and reached through nothing else."""

    def test_an_import_in_another_form_is_refused(self):
        relative = "relative import; name the module in full"
        holds = "which holds test code; import the module itself"
        self.assertEach(
            {
                "relative name": ("from .support_b import PATH\n", 1, relative),
                "relative module": ("from . import support_b\n", 1, relative),
                "relative in a function": ("def f():\n    from ..tests import support_b\n", 2, relative),
                "star": (
                    f"from {PACKAGE}.support_b import *\n",
                    1,
                    f"star import from {PACKAGE}.support_b; import each name",
                ),
                "product star": ("from gate.x.prod import *\n", 1, "star import from gate.x.prod; import each name"),
                "package": ("from gate import x\n", 1, f"binds the package gate.x, {holds}"),
                "package under an alias": ("import gate.x as y\n", 1, f"binds the package gate.x, {holds}"),
                "tests package": ("from gate.x import tests\n", 1, f"binds the package gate.x.tests, {holds}"),
                "dotted with no alias": (f"import {PACKAGE}.test_a\n", 1, f"binds the package gate, {holds}"),
                "dotted product": ("import gate.x.prod\n", 1, f"binds the package gate, {holds}"),
            }
        )

    def test_a_test_module_reached_through_another_is_refused(self):
        b = through("support_h", "support_b", "support_b")
        self.assertEach(
            {
                "getattr on it": (H + method('getattr(support_h.support_b, "ROOT", None)'), 3, b),
                "its attribute": (H + method("support_h.support_b.ROOT"), 3, b),
                "patch.object on it": (H + method('mock.patch.object(support_h.support_b, "ROOT")'), 3, b),
                "imported from the holder": (f"from {PACKAGE}.support_h import support_b\n", 1, b),
                "imported under an alias": (f"from {PACKAGE}.support_h import support_b as s\n", 1, b),
            }
        )

    def test_a_name_the_module_does_not_bind_is_refused(self):
        self.assertEach(
            {
                "read": (B + method("support_b.GONE"), 3, unbound("support_b", "GONE")),
                "imported": (f"from {PACKAGE}.support_b import GONE\n", 1, unbound("support_b", "GONE")),
                "from the package": (f"from {PACKAGE} import gone\n", 1, f"{PACKAGE} binds no gone the check can see"),
                "a module that is not there": (
                    "import gate.gone as g\n",
                    1,
                    "gate.gone is no module the check can see",
                ),
                "a path edit's module": ("import test_a\n", 1, "test_a is no module the check can see"),
            }
        )

    def test_a_name_bound_in_a_comprehension_or_deleted_is_not_bound(self):
        holder = {C: "KEYS = [key for key in 'ab']\nGONE = 1\ndel GONE\n"}
        for name in ("key", "GONE"):
            with self.subTest(name):
                text = HEAD + f"from {PACKAGE}.support_c import {name}\n"
                self.assertEqual(self.found({**holder, T: text}), [f"{T}:3: {unbound('support_c', name)}"])

    def test_a_test_packages_init_holds_a_docstring_only(self):
        init = "gate/x/tests/__init__.py"
        text = "a test package's __init__.py holds only a docstring"
        self.assertEqual(self.found({init: '"""Tests."""\n'}), [])
        self.assertEqual(self.found({init: '"""Tests."""\nROOT = 1\n'}), [f"{init}:2: {text}"])
        self.assertEqual(self.found({init: f"from {PACKAGE} import support_b\n"})[0], f"{init}:1: {text}")

    def test_product_code_importing_test_code_is_refused(self):
        for text, module in (
            (f"from {PACKAGE} import support_b\n", f"{PACKAGE}.support_b"),
            (f"from {PACKAGE}.support_b import PATH\n", f"{PACKAGE}.support_b"),
            (f"from {PACKAGE}.support_b import *\n", f"{PACKAGE}.support_b"),
            (f"import {PACKAGE}.support_b\n", f"{PACKAGE}.support_b"),
            (f"def f():\n    import {PACKAGE}.test_a as a\n", f"{PACKAGE}.test_a"),
            ("from gate.x import tests\n", PACKAGE),
            ("from .tests import support_b\n", f"{PACKAGE}.support_b"),
            ("from . import tests\n", PACKAGE),
        ):
            with self.subTest(text):
                line = text.count("\n")
                self.assertEqual(
                    self.found({PROD: text}), [f"{PROD}:{line}: product code imports the test code {module}"]
                )


class ModuleAsAValue(Rule):
    """Clause 2: a test module's name stands only before an attribute that is read."""

    def test_a_test_module_used_as_a_value_is_refused(self):
        a, b = as_value("test_a", "test_a"), as_value("support_b", "support_b")
        self.assertEach(
            {
                "vars": (B + method("for n, v in vars(support_b).items():\n    pass"), 3, b),
                "dir": (A + method("dir(test_a)"), 3, a),
                "a helper": (A + method('patched(test_a, ROOT="/q")'), 3, a),
                "match": (A + method("match test_a:\n    case object(ROOT=r):\n        pass"), 3, a),
                "hasattr": (A + method("self.assertFalse(hasattr(test_a, 'os'))"), 3, a),
                "getattr": (A + method('getattr(test_a, "ROOT")'), 3, a),
                "patch.object": (A + method('mock.patch.object(test_a, "ROOT", "/q")'), 3, a),
                "stored": (B + method("self.mod = support_b"), 3, b),
                "a name's value": (B + "OTHER = support_b\n", 2, b),
                "in a container": (B + "ALL = [support_b]\n", 2, b),
                "returned": (B + "def f():\n    return support_b\n", 3, b),
                "a default": (B + "def f(m=support_b):\n    pass\n", 2, b),
                "an attribute set": (B + method("support_b.PATH = 1"), 3, b),
                "an attribute deleted": (B + method("del support_b.PATH"), 3, b),
                "its namespace": (B + method("support_b.__dict__"), 3, b),
                "its name": (B + method("support_b.__name__"), 3, b),
                "a type alias": (B + "type M = support_b\n", 2, b),
                "an import in a class body": ("class K:\n    from gate.x.tests import support_b\n", 2, b),
                "a local of the same name": (B + "def f(support_b):\n    return support_b\n", 3, b),
                "imported in a function": (
                    f"def f():\n    import {PACKAGE}.support_b as s\n    g(s)\n",
                    3,
                    as_value("s", "support_b"),
                ),
            }
        )

    def test_a_helper_that_returns_a_module_is_refused_at_the_helper(self):
        holder = "gate/x/tests/support_h.py"
        text = f"from {PACKAGE} import support_b\n\n\ndef target():\n    return support_b\n"
        self.assertEqual(self.found({holder: text}), [f"{holder}:5: {as_value('support_b', 'support_b')}"])


class Lookups(Rule):
    """Clause 3: nothing finds a module or a namespace at run time, in test code or in product code."""

    def test_a_lookup_is_refused_wherever_it_is_named(self):
        self.assertEach(
            {
                "sys.modules": ("import sys\n" + method("sys.modules['x']"), 3, lookup("sys.modules")),
                "from sys import modules": (
                    "from sys import modules\n" + method("modules['x']"),
                    3,
                    lookup("sys.modules"),
                ),
                "under an alias": ("import sys as s\n" + method("s.modules.get('x')"), 3, lookup("sys.modules")),
                "a frame": ("import sys\n" + method("sys._getframe()"), 3, lookup("sys._getframe")),
                "a frame's globals": (method("self.frame.f_globals"), 2, lookup("f_globals")),
                "a function's globals": (method("type(self).setUp.__globals__"), 2, lookup("__globals__")),
                "globals": (method("globals().get('os')"), 2, lookup("globals")),
                "globals at module level": ("ALL = list(globals)\n", 1, lookup("globals")),
                "locals": (method("locals()"), 2, lookup("locals")),
                "vars of nothing": (method("vars()"), 2, lookup("vars()")),
                "dir of nothing": ("NAMES = dir()\n", 1, lookup("dir()")),
                "dir as a value": (method("map(dir, self.all)"), 2, lookup("dir()")),
                "eval": (method("eval(\"ROOT + ''\")"), 2, lookup("eval")),
                "exec": (method("exec('X = 1')"), 2, lookup("exec")),
                "__import__": (method('__import__("gate.x.prod")'), 2, lookup("__import__")),
                "through builtins": ("import builtins\n" + method('builtins.eval("1")'), 3, lookup("builtins.eval")),
                "the loader": (method("unittest.TestLoader().discover('.')"), 2, lookup("discover")),
                "the loader by name": (
                    method("unittest.defaultTestLoader.loadTestsFromName('x')"),
                    2,
                    lookup("loadTestsFromName"),
                ),
                "unittest's program": (method("unittest.TestProgram(module='x')"), 2, lookup("TestProgram")),
                "unittest.main in a test": (method("unittest.main(module='x')"), 2, lookup("unittest.main")),
                "attrgetter": (
                    "import operator\n" + method('operator.attrgetter("a.b")(self)'),
                    3,
                    lookup("operator.attrgetter"),
                ),
                "a class's subclasses": (method("unittest.TestCase.__subclasses__()"), 2, lookup("__subclasses__")),
                "annotations evaluated": (
                    "import typing\n" + method("typing.get_type_hints(self)"),
                    3,
                    lookup("typing.get_type_hints"),
                ),
                "a module's loader": (method("__spec__.loader"), 2, lookup("__spec__")),
            }
        )

    def test_a_module_that_finds_others_is_refused_whole(self):
        # imp and the frozen two are modules under a `_` only, and no test package is installed with the pinned Python.
        for module in sorted(
            testreach_files.FINDERS - {"frozen_importlib", "frozen_importlib_external", "imp", "test"}
        ):
            with self.subTest(module):
                text = HEAD + f"import {module} as m\n" + method("m.anything(1)")
                self.assertEqual(self.found({T: text}), [f"{T}:5: {lookup(module + '.anything')}"])

    def test_a_finder_module_s_function_that_finds_by_name_stays_refused(self):
        """timeit.default_timer is the clock time.perf_counter, and passes; the rest of timeit runs program text.
        inspect.signature reads a module's names out of sys.modules for a `__text_signature__`, and imports for
        `eval_str=True`; pickle imports the module its bytes, or an object's `__module__`, name."""
        self.assertEach(
            {
                "timeit.timeit": ("import timeit\n" + method("timeit.timeit('1')"), 3, lookup("timeit.timeit")),
                "inspect.signature": (
                    "import inspect\n" + method("inspect.signature(len)"),
                    3,
                    lookup("inspect.signature"),
                ),
                "pickle.loads": ("import pickle\n" + method("pickle.loads(b'')"), 3, lookup("pickle.loads")),
                "pickle.dumps": ("import pickle\n" + method("pickle.dumps(1)"), 3, lookup("pickle.dumps")),
            }
        )

    def test_a_lookup_reached_through_another_module_is_refused(self):
        self.assertEach(
            {
                "a product module's sys": (
                    "from gate.x import prod\n" + method("prod.sys.modules"),
                    3,
                    lookup("sys.modules"),
                ),
                "imported from it": (
                    "from gate.x.prod import sys as s\n" + method("s.modules"),
                    3,
                    lookup("sys.modules"),
                ),
                "a standard module's": ("import os\n" + method("os.sys.modules"), 3, lookup("sys.modules")),
                "a private one": ("import tempfile\n" + method("tempfile._sys.modules"), 3, lookup("sys.modules")),
                "mock's own": (method('mock.pkgutil.resolve_name("x")'), 2, lookup("pkgutil.resolve_name")),
                "mock's importer": (method('mock._importer("x")'), 2, lookup("unittest.mock._importer")),
                "from an unknown value": (method("self.git.sys.modules"), 2, lookup("sys.modules")),
                "a C twin": ("import _pickle\n" + method("_pickle.loads(b'')"), 3, lookup("pickle.loads")),
            }
        )

    def test_a_module_that_holds_a_lookup_is_no_value(self):
        self.assertEach(
            {
                "sys": ("import sys\n" + method("getter(sys)"), 3, lookup("sys as a value")),
                "a computed attribute": (
                    "import sys\n" + method("getattr(sys, self.name)"),
                    3,
                    lookup("sys as a value"),
                ),
                "renamed": ("import sys\nS = sys\n", 2, lookup("sys as a value")),
                "mock": ("M = mock\n", 1, lookup("unittest.mock as a value")),
                "unittest": (method("f(unittest)"), 2, lookup("unittest as a value")),
                "builtins": ("import builtins\n" + method("vars(builtins)"), 3, lookup("builtins as a value")),
                "importlib": ("import importlib\n" + method("f(importlib)"), 3, lookup("importlib as a value")),
                "a product module's": (
                    "from gate.x import prod\n" + method("f(prod.sys)"),
                    3,
                    lookup("sys as a value"),
                ),
                "in a class body": ("class K:\n    import sys as s\n", 2, lookup("sys as a value")),
                "its function in a class body": ("class K:\n    from sys import modules\n", 2, lookup("sys.modules")),
            }
        )

    def test_a_constant_name_is_an_attribute(self):
        self.assertEach(
            {
                "getattr": ("import sys\n" + method('getattr(sys, "mod" + "ules")'), 3, lookup("sys.modules")),
                "patch.object": (
                    "import sys\n" + method('mock.patch.object(sys, "modules", {})'),
                    3,
                    lookup("sys.modules"),
                ),
                "a frame's": (method('getattr(self.frame, "f_globals")'), 2, lookup("f_globals")),
                "a judged one": (
                    "import importlib\n" + method('getattr(importlib, "import_module")("x")'),
                    3,
                    lookup("importlib.import_module"),
                ),
            }
        )

    def test_a_name_read_out_of_a_namespace_is_an_attribute(self):
        prod = "from gate.x import prod\n"
        self.assertEach(
            {
                "vars": (prod + method('vars(prod)["sys"]'), 3, lookup("sys as a value")),
                "its namespace": (prod + method('prod.__dict__["sys"]'), 3, lookup("sys as a value")),
                "get": (prod + method('vars(prod).get("sys").modules'), 3, lookup("sys as a value")),
                "getattr handed on": (
                    "import functools\n" + prod + method("functools.reduce(getattr, self.path, prod)"),
                    4,
                    lookup("getattr as a value"),
                ),
                "getattr": (prod + method('getattr(prod, "sys").modules'), 3, lookup("sys as a value")),
                "sys's own": ("import sys\n" + method('sys.__dict__["argv"]'), 3, lookup("sys.__dict__")),
                "a match": (prod + method("match prod:\n    case object(sys=s):\n        s.modules"), 4, lookup("sys")),
            }
        )

    def test_a_listed_product_lookup_is_not_given_test_code(self):
        """A product function that looks up what it is given is a lookup itself, judged by the constants it gets."""
        prod = {PROD: "import importlib\n\n\ndef load(name):\n    return importlib.import_module(name)\n"}
        site = testreach.Finding(
            PROD, 5, "3", lookup("importlib.import_module"), f"{PROD}::load importlib.import_module"
        )
        for text, want in (
            ('prod.load("gate.x.tests.test_a")', ["gate.x.prod.load('gate.x.tests.test_a')"]),
            ('prod.load(name="gate.x.tests")', ["gate.x.prod.load('gate.x.tests')"]),
            ('prod.load("json")', []),
            ("prod.load(self.name)", []),
        ):
            with self.subTest(text):
                files = {**prod, T: HEAD + "from gate.x import prod\n" + method(text)}
                found = testreach.findings({**WORLD, **files})
                self.assertIn(site, found)
                lines = [str(f) for f in found if f != site]
                self.assertEqual(
                    lines, [f"{T}:5: {call} finds a module at run time; import what is read" for call in want]
                )

    def test_a_judged_lookup_naming_test_code_or_computed_is_refused(self):
        module, patch = lookup("importlib.import_module"), lookup("unittest.mock.patch")
        location, loader = (
            lookup("importlib.util.spec_from_file_location"),
            lookup("importlib.machinery.SourceFileLoader"),
        )
        path, run = lookup("runpy.run_path"), lookup("runpy.run_module")
        imp = "import importlib.machinery\nimport importlib.util\nimport runpy\n"
        cases = {
            "a test module": ('importlib.import_module("gate.x.tests.test_a")', module),
            "joined": ('importlib.import_module("gate.x.tests." + "test" + "_a")', module),
            "computed": ('importlib.import_module(f"gate.x.tests.support_{k}")', module),
            "computed below a product package": ('importlib.import_module(f"gate.x.{k}")', module),
            "computed below a standard module": ('importlib.import_module(f"os.{k}")', module),
            "a variable": ("importlib.import_module(name)", module),
            "relative": ('importlib.import_module(".test_a", "gate.x.tests")', module),
            "by its bare name": ('importlib.import_module("test_a")', module),
            "a package": ('importlib.import_module("gate.x")', module),
            "a finder": ('importlib.import_module("pickle")', module),
            "no argument": ("importlib.import_module(**kw)", module),
            "not called": ("f(importlib.import_module)", module),
            "run as a module": ('runpy.run_module("gate.x.tests.test_a")', run),
            "a path": ('runpy.run_path("gate/x/tests/test_a.py")', path),
            "a directory": ('runpy.run_path("gate/x")', path),
            "a computed path": ("runpy.run_path(PATH)", path),
            "a joined path": ('importlib.util.spec_from_file_location("b", os.path.join(d, "support_b.py"))', location),
            "a loader": ('importlib.machinery.SourceFileLoader("b", "gate/x/tests/support_b.py")', loader),
            "a patch": ('mock.patch("gate.x.tests.test_a.ROOT", "/q")', patch),
            "a patch by keyword": ('mock.patch(target="gate.x.tests.test_a.ROOT")', patch),
            "a computed patch": ('mock.patch(f"gate.x.tests.test_{k}.ROOT")', patch),
            "a name": ("mock.patch(TARGET)", patch),
            "a patch of a lookup": ('mock.patch("sys.modules", {})', patch),
            "a patch of a module's lookup": ('mock.patch("gate.x.prod.sys.modules", {})', patch),
            "patch.dict of a string": (
                'mock.patch.dict("gate.x.tests.support_b.SEEN")',
                lookup("unittest.mock.patch.dict"),
            ),
            "patch.dict of an unknown": ("mock.patch.dict(self.where)", lookup("unittest.mock.patch.dict")),
            "patch.multiple of a string": (
                'mock.patch.multiple("gate.x.tests.test_a", ROOT=1)',
                lookup("unittest.mock.patch.multiple"),
            ),
            "patch.multiple of a module's lookup": (
                'mock.patch.multiple("gate.x.prod.sys", modules={})',
                lookup("unittest.mock.patch.multiple"),
            ),
            "patch as a value": ("f(mock.patch)", patch),
        }
        self.assertEach({k: (imp + method(text), 5, want) for k, (text, want) in cases.items()})

    def test_a_string_that_goes_through_a_test_module_is_refused(self):
        """What a test module imported is read from that module: `patch` sets the name there."""
        holder = {C: "import os\nimport re as r\n\nSEP = os.sep\n"}
        for target in ("os.sep", "os", "r.compile"):
            for call in (
                f'mock.patch("{PACKAGE}.support_c.{target}", 1)',
                f'mock.patch.dict("{PACKAGE}.support_c.{target}")',
            ):
                with self.subTest(call):
                    name = call.partition("(")[0].replace("mock", "unittest.mock")
                    got = self.found({**holder, T: HEAD + method(call)})
                    self.assertEqual(got, [f"{T}:4: {lookup(name)}"])

    def test_product_code_is_judged_too(self):
        for text, line, want in (
            ("import sys\n\nMODULES = sys.modules\n", 3, "sys.modules"),
            (
                "import importlib\n\n\ndef f(name):\n    return importlib.import_module(name)\n",
                5,
                "importlib.import_module",
            ),
            ("import runpy\n\nload = runpy.run_path\n", 3, "runpy.run_path"),
            ("def f():\n    return globals()\n", 2, "globals"),
            ("from inspect import getmodule as g\n\nM = g(1)\n", 3, "inspect.getmodule"),
            ("from sys import *\n", 1, "sys.*"),
        ):
            with self.subTest(text):
                self.assertEqual(self.found({PROD: text}), [f"{PROD}:{line}: {lookup(want)}"])

    def test_product_code_may_hold_a_module_as_a_value(self):
        self.assertEqual(self.found({PROD: "import builtins\nimport sys\n\nNAMES = vars(builtins)\nS = sys\n"}), [])

    def test_a_lookup_renamed_in_product_code_is_followed(self):
        text = HEAD + "from gate.x import prod\n" + method("prod.S.modules")
        self.assertEqual(self.found({PROD: "import sys\n\nS = sys\n", T: text}), [f"{T}:5: {lookup('sys.modules')}"])

    def test_a_parameter_named_dir_is_not_the_builtin(self):
        self.assertAllowed({"a parameter": "def f(dir, files):\n    return files.get(dir)\n"})

    def test_a_method_named_run_module_is_not_runpy(self):
        self.assertAllowed({"a method": method('self.run_module("gate.x.tests.test_a")\nself.patch()')})


class ModuleSetUp(Rule):
    """Clause 4: a module and a class body only import, define and assign."""

    def test_a_name_unittest_or_python_reads_on_the_module_is_refused(self):
        prepare = "def prepare():\n    pass\n"
        for name in ("setUpModule", "tearDownModule", "load_tests", "__getattr__", "__dir__", "__all__"):
            with self.subTest(name):
                self.assertEach(
                    {
                        "def": (f"def {name}():\n    pass\n", 1, whole_module(name)),
                        "assigned": (prepare + f"{name} = prepare\n", 3, whole_module(name)),
                        "annotated": (prepare + f"{name}: object = prepare\n", 3, whole_module(name)),
                        "in a tuple": (prepare + f"{name}, X = prepare, 1\n", 3, whole_module(name)),
                        "a lambda": (f"{name} = lambda: None\n", 1, whole_module(name)),
                        "imported": (f"from gate.x.prod import run as {name}\n", 1, whole_module(name)),
                        "a walrus": (f"X = ({name} := 1)\n", 1, whole_module(name)),
                        "a walrus in a comprehension": (f"X = [({name} := k) for k in 'ab']\n", 1, whole_module(name)),
                    }
                )

    def test_a_nested_binding_is_refused_with_its_statement(self):
        for text, line in (
            ("if True:\n    def setUpModule(): pass\n", 4),
            ("try:\n    from gate.x.prod import run as setUpModule\nexcept ImportError:\n    pass\n", 4),
            ("with open('x') as setUpModule:\n    pass\n", 3),
            ("for setUpModule in (1, 2):\n    pass\n", 3),
        ):
            with self.subTest(text):
                want = sorted([(3, STATEMENT), (line, whole_module("setUpModule"))])
                self.assertEqual(self.found({T: HEAD + text}), [f"{T}:{n}: {text}" for n, text in want])

    def test_module_wide_set_up_from_inside_a_test_is_refused(self):
        self.assertEach(
            {
                "a clean-up": (method("unittest.addModuleCleanup(print)"), 2, whole_module("addModuleCleanup")),
                "a context": (method("unittest.enterModuleContext(x)"), 2, whole_module("enterModuleContext")),
            }
        )

    def test_a_statement_that_does_something_is_refused(self):
        self.assertEach(
            {
                "a call": ("print('x')\n", 1, STATEMENT),
                "if": ("if True:\n    X = 1\n", 1, STATEMENT),
                "try": ("try:\n    X = 1\nexcept ValueError:\n    X = 2\n", 1, STATEMENT),
                "for": ("for x in ():\n    pass\n", 1, STATEMENT),
                "with": ("with open('x'):\n    pass\n", 1, STATEMENT),
                "assert": ("assert True\n", 1, STATEMENT),
                "an item": ("X = {}\nX['a'] = 1\n", 2, STATEMENT),
                "an attribute": ("class K:\n    pass\n\n\nK.a = 1\n", 5, STATEMENT),
                "an item deleted": ("X = {}\ndel X['a']\n", 2, STATEMENT),
                "a class body": ("class K:\n    print('x')\n", 2, STATEMENT),
                "a nested class body": ("class K:\n    class L:\n        print('x')\n", 3, STATEMENT),
                "while": ("while False:\n    pass\n", 1, STATEMENT),
                "a main block that does more": (
                    "if __name__ == '__main__':\n    print('x')\n    unittest.main()\n",
                    1,
                    STATEMENT,
                ),
                "a main block with an else": (
                    "if __name__ == '__main__':\n    unittest.main()\nelse:\n    pass\n",
                    1,
                    STATEMENT,
                ),
            }
        )

    def test_the_environment_set_at_module_level_is_refused(self):
        text = HEAD + 'import os\nos.environ["X"] = "1"\n'
        self.assertEqual(self.found({T: text}), [f"{T}:4: {STATEMENT}"])


class Initialisers(Rule):
    """Clause 5: what is evaluated as the module loads only makes a value."""

    def test_an_initialiser_that_sets_the_environment_is_refused(self):
        text = 'import os\ndef prepare():\n    os.environ["X"] = "1"\nDONE = prepare()\n'
        why = "stores os.environ['X'] in gate.x.tests.test_t.prepare"
        want = [f"{T}:5: {shared('os')}", f"{T}:6: {effect('DONE', why)}"]
        self.assertEqual(self.found({T: HEAD + text}), want)

    def test_a_bare_decorator_is_judged_as_a_call(self):
        seen = "SEEN = []\ndef reg(f):\n    SEEN.append(f)\n    return f\n"
        why = "SEEN.append changes a value made elsewhere in gate.x.tests.test_t.reg"
        called = (
            "SEEN = []\ndef reg(name):\n    def keep(f):\n        SEEN.append(f)\n        return f\n    return keep\n"
        )
        for name, text, line in (
            ("bare", seen + "@reg\ndef f():\n    pass\n", 5),
            ("on a class", seen + "@reg\nclass K:\n    pass\n", 5),
            ("on a method", seen + "class K:\n    @reg\n    def f(self):\n        pass\n", 6),
            ("called", called + "@reg('x')\ndef f():\n    pass\n", 7),
        ):
            with self.subTest(name):
                lines = self.found({T: HEAD + text})
                decorated = "K" if name == "on a class" else "f"
                self.assertEqual(lines[-1], f"{T}:{BODY - 1 + line}: {effect(decorated, why)}")

    def test_an_effect_is_found_wherever_the_module_evaluates_it(self):
        go = "def go(*a):\n    print(*a)\n"
        why = "print in gate.x.tests.test_t.go"
        self.assertEach(
            {
                "assigned": (go + "X = go()\n", 3, effect("X", why)),
                "annotated": (go + "X: int = go()\n", 3, effect("X", why)),
                "deep in a value": (go + "X = {'a': [1, (go(),)]}\n", 3, effect("X", why)),
                "a default": (go + "def f(x=go()):\n    pass\n", 3, effect("f", why)),
                "a keyword default": (go + "def f(*, x=go()):\n    pass\n", 3, effect("f", why)),
                "a lambda's default": (go + "X = lambda a=go(): a\n", 3, effect("X", why)),
                "a base": (go + "class K(go()):\n    pass\n", 3, effect("K", why)),
                "a class's value": (go + "class K:\n    X = go()\n", 4, effect("X", why)),
                "a class's method default": (
                    go + "class K:\n    def f(self, x=go()):\n        pass\n",
                    4,
                    effect("f", why),
                ),
                "a function given to a standard one": (go + "X = list(map(go, [1]))\n", 3, effect("X", why)),
                "a lambda given to one": (go + "X = sorted([1], key=lambda k: go(k))\n", 3, effect("X", why)),
                "an f-string": (go + "X = f'{go()}'\n", 3, effect("X", why)),
                "added": (go + "X = 1\nX += go()\n", 4, effect("X", why)),
            }
        )

    def test_what_a_followed_function_does_is_refused_by_name(self):
        where = " in gate.x.tests.test_t.go"
        for body, why in (
            ("open('x', 'w')", "open for writing"),
            ("open('x', mode=m)", "open for writing"),
            ("open('x', opener=m)", "open for writing"),
            ("os.remove('x')", "os.remove"),
            ("os.environ.update(a=1)", "os.environ.update"),
            ("pathlib.Path('x').replace('y')", "pathlib.Path('x').replace()"),
            ("pathlib.Path('x').write_text('y')", "pathlib.Path('x').write_text()"),
            ("pathlib.Path.unlink('x')", "pathlib.Path.unlink"),
            ("subprocess.run(['x'])", "subprocess.run"),
            ("global X", "global X"),
            ("m['a'] = 1", "stores m['a']"),
            ("m.append(1)", "m.append changes a value made elsewhere"),
            ("m += [1]", "changes m in place"),
            ("m -= {1}", "changes m in place"),
            ("s = SEEN\n    s.append(1)", "s.append changes a value made elsewhere"),
            ("for s in SEEN:\n        s['a'] = 1", "stores s['a']"),
            ("s = [SEEN]\n    s[0].append(1)", "s[0].append changes a value made elsewhere"),
            ("m()", "calls m, which it was given"),
            ("(lambda: 1)()", "calls lambda: 1"),
            ("getattr(os, 'remove')('x')", "calls getattr(os, 'remove')"),
            ("type('T', (), {})", "type"),
            ("zipfile.ZipFile('x', 'w')", "zipfile.ZipFile"),
            ("with lock:\n        pass", "with lock"),
            ("input()", "input"),
        ):
            with self.subTest(body):
                text = (
                    "import os, pathlib, subprocess, zipfile\nSEEN = [{}]\n" + f"def go(m):\n    {body}\nX = go([])\n"
                )
                lines = [line for line in self.found({T: HEAD + text}) if "'s value has" in line]
                self.assertEqual(
                    lines, [f"{T}:{HEAD.count(chr(10)) + text.count(chr(10))}: {effect('X', why + where)}"]
                )

    def test_a_function_a_standard_callable_calls_is_judged(self):
        self.assertEach(
            {
                "map of a builtin": ("X = list(map(print, 'ab'))\n", 1, effect("X", "print")),
                "map of a standard one": ("import os\nX = list(map(os.remove, 'ab'))\n", 2, effect("X", "os.remove")),
                "a key": ("import os\nX = sorted(['a'], key=os.remove)\n", 2, effect("X", "os.remove")),
                "a substitution": ("import os, re\nX = re.sub('a', os.remove, 'a')\n", 2, effect("X", "os.remove")),
                "a pattern's": (
                    "import os, re\nX = re.compile('a').sub(os.remove, 'a')\n",
                    2,
                    effect("X", "os.remove"),
                ),
                "a bound method": (
                    "import json\n" + B + "X = json.loads('{}', object_hook=support_b.SEEN.append)\n",
                    3,
                    effect("X", "support_b.SEEN.append changes a value made elsewhere"),
                ),
                "next of a shared one": (
                    B + "X = next(support_b.SEEN)\n",
                    2,
                    effect("X", "next(support_b.SEEN) changes a value made elsewhere"),
                ),
                "a renamed builtin": ("Y = print\nX = Y('x')\n", 2, effect("X", "gate.x.tests.test_t.Y")),
                "a renamed standard one": ("import os\nY = os.remove\nX = Y('x')\n", 3, effect("X", "os.remove")),
                "a field's factory": (
                    "import dataclasses, os\n@dataclasses.dataclass\nclass K:\n"
                    "    a: int = dataclasses.field(default_factory=lambda: os.remove('x'))\n",
                    4,
                    effect("a", "os.remove"),
                ),
            }
        )

    def test_a_walk_that_does_not_end_soon_is_an_effect(self):
        """A chain of names, each given the one before it twice, has more ways through it than can be walked, and two
        functions that give each other's value have no end: what is not followed is not known to be the module's own."""
        faulthandler.dump_traceback_later(60, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)

        def chain(length: int) -> str:
            lines = ["a0 = []", *(f"a{n + 1} = a{n} or a{n}" for n in range(length)), f"a{length}.append(1)"]
            return "def go():\n    " + "\n    ".join(lines) + "\nX = go()\n"

        why = "a40.append changes a value made elsewhere in gate.x.tests.test_t.go"
        mutual = (
            "def f():\n    return g()\ndef g():\n    return f()\ndef go():\n    a = f()\n    a.append(1)\nX = go()\n"
        )
        self.assertEach(
            {
                "a chain": (chain(40), 44, effect("X", why)),
                "two functions": (
                    mutual,
                    8,
                    effect("X", "a.append changes a value made elsewhere in gate.x.tests.test_t.go"),
                ),
            }
        )
        self.assertAllowed({"a short chain": chain(4)})

    def test_what_a_name_stood_for_first_is_not_guessed(self):
        mine = "gate.x.tests.test_t.go"
        self.assertEach(
            {
                "a name bound again": ("def go():\n    pass\ngo = print\nX = go()\n", 4, effect("X", mine)),
                "a function defined again": (
                    "def go():\n    print(1)\nX = go()\ndef go():\n    pass\n",
                    3,
                    effect("X", mine),
                ),
            }
        )

    def test_what_a_followed_function_defines_is_judged_as_it_is_made(self):
        where = " in gate.x.tests.test_t.go"
        meta = "class M(type):\n    pass\n"
        self.assertEach(
            {
                "a bare decorator": (
                    "def go():\n    @print\n    def g():\n        pass\nX = go()\n",
                    5,
                    effect("X", "print" + where),
                ),
                "a metaclass": (
                    meta + "def go():\n    class L(metaclass=M):\n        pass\nX = go()\n",
                    6,
                    effect("X", "a metaclass" + where),
                ),
            }
        )

    def test_an_annotation_is_judged_because_the_floor_python_evaluates_it(self):
        self.assertEach(
            {
                "a parameter's": ("def f(x: print('a')):\n    pass\n", 1, effect("f", "print")),
                "a return's": ("def f() -> print('a'):\n    pass\n", 1, effect("f", "print")),
                "a name's": ("X: print('a') = 1\n", 1, effect("X", "print")),
                "a class's": ("class K:\n    X: print('a')\n", 2, effect("X", "print")),
            }
        )

    def test_a_shared_value_put_in_an_own_one_stays_shared(self):
        where = " changes a value made elsewhere in gate.x.tests.test_t.go"
        for body, why in (
            ("s = {}\n    s['a'] = SEEN\n    s['a'].append(1)", "s['a'].append"),
            ("s = []\n    s.append(SEEN)\n    s[0].append(1)", "s[0].append"),
            ("s = {}\n    s.setdefault('a', SEEN).append(1)", "s.setdefault('a', SEEN).append"),
            ("s = list(SEEN)\n    s[0].append(1)", "s[0].append"),
            ("s = []\n    t = s\n    t.append(SEEN)\n    s[0].append(1)", "s[0].append"),
        ):
            with self.subTest(body):
                text = f"SEEN = [[]]\ndef go():\n    {body}\nX = go()\n"
                self.assertEqual(self.found({T: HEAD + text})[-1].partition(": ")[2], effect("X", why + where))

    def test_an_effect_is_followed_into_other_modules_and_classes(self):
        prod = (
            "import os\n\n\ndef clean():\n    os.remove('x')\n\n\nclass K:\n    def __init__(self):\n        clean()\n"
        )
        base = "class Base:\n    def __init_subclass__(cls):\n        print(cls)\n"
        why = "os.remove in gate.x.prod.clean"
        for name, files, line, want in (
            ("a function", {PROD: prod, T: HEAD + "from gate.x import prod\nX = prod.clean()\n"}, 4, effect("X", why)),
            ("a class", {PROD: prod, T: HEAD + "from gate.x.prod import K\nX = K()\n"}, 4, effect("X", why)),
            (
                "a subclass",
                {PROD: prod, T: HEAD + "from gate.x.prod import K\nclass L(K):\n    pass\nX = L()\n"},
                6,
                effect("X", why),
            ),
            (
                "a base's hook",
                {PROD: base, T: HEAD + "from gate.x.prod import Base\nclass L(Base):\n    pass\n"},
                4,
                effect("L", "__init_subclass__ of gate.x.prod.Base"),
            ),
        ):
            with self.subTest(name):
                self.assertEqual(self.found({**files}), [f"{T}:{line}: {want}"])

    def test_code_a_class_runs_by_itself_is_refused(self):
        self.assertEach(
            {
                "a metaclass": ("class K(metaclass=type):\n    pass\n", 1, effect("K", "a metaclass")),
                "__init_subclass__": (
                    "class K:\n    def __init_subclass__(cls):\n        pass\n",
                    2,
                    effect("__init_subclass__", "runs as a class that uses it is made"),
                ),
                "__set_name__": (
                    "class K:\n    def __set_name__(self, o, n):\n        pass\n",
                    2,
                    effect("__set_name__", "runs as a class that uses it is made"),
                ),
                "an operator": (
                    "class K:\n    def __add__(self, o):\n        print(o)\nX = K() + 1\n",
                    4,
                    effect("X", "print in gate.x.tests.test_t.K.__add__"),
                ),
                "a property": (
                    "class K:\n    @property\n    def p(self):\n        print(1)\nX = K().p\n",
                    5,
                    effect("X", "print in gate.x.tests.test_t.K.p"),
                ),
                "a standard base with an effect": (
                    "import subprocess\nclass K(subprocess.Popen):\n    pass\nX = K(['x'])\n",
                    4,
                    effect("X", "base class subprocess.Popen in gate.x.tests.test_t.K"),
                ),
            }
        )

    def test_a_value_of_another_module_changed_in_place_is_refused(self):
        text = f"from {PACKAGE}.support_b import SEEN\nSEEN += [1]\n"
        self.assertEach({"added to": (text, 2, effect("SEEN", "changes a value made elsewhere"))})

    def test_every_listed_standard_callable_is_allowed(self):
        calls = {
            "ast.literal_eval": "ast.literal_eval('1')",
            "ast.parse": "ast.parse('1')",
            "base64.b64decode": "base64.b64decode('YQ==')",
            "base64.b64encode": "base64.b64encode(b'a').decode()",
            "calendar.timegm": "calendar.timegm((2026, 1, 1, 0, 0, 0))",
            "contextlib.contextmanager": "contextlib.contextmanager(len)",
            "copy.copy": "copy.copy([1])",
            "copy.deepcopy": "copy.deepcopy([1])",
            "decimal.Decimal": "decimal.Decimal('1.5')",
            "enum.auto": "enum.auto()",
            "functools.cache": "functools.cache(len)",
            "functools.lru_cache": "functools.lru_cache(len)",
            "functools.partial": "functools.partial(len)",
            "hashlib.md5": "hashlib.md5(b'a').hexdigest()",
            "hashlib.sha1": "hashlib.sha1(b'a').hexdigest()",
            "hashlib.sha256": "hashlib.sha256(b'').hexdigest()",
            "hashlib.sha384": "hashlib.sha384(b'a').digest()",
            "hashlib.sha512": "hashlib.sha512(b'a').hexdigest()",
            "html.escape": "html.escape('<')",
            "html.unescape": "html.unescape('&lt;')",
            "io.BytesIO": "io.BytesIO(b'')",
            "io.StringIO": "io.StringIO('')",
            "json.dumps": "json.dumps({})",
            "json.loads": "json.loads('{}')",
            "operator.itemgetter": "sorted([(1, 2)], key=operator.itemgetter(1))",
            "os.cpu_count": "os.cpu_count() or 1",
            "os.environ.get": "os.environ.get('X')",
            "pathlib.Path": "pathlib.Path('x').with_suffix('.y')",
            "pathlib.PurePath": "pathlib.PurePath('x') / 'y'",
            "pathlib.PurePosixPath": "pathlib.PurePosixPath('x').as_posix()",
            "platform.system": "platform.system() == 'Darwin'",
            "shlex.join": "shlex.join(['a b'])",
            "shlex.quote": "shlex.quote('a b')",
            "shlex.split": "shlex.split('a \"b c\"')",
            "string.Template": "string.Template('$a')",
            "struct.Struct": "struct.Struct('>I').size",
            "struct.calcsize": "struct.calcsize('>I')",
            "struct.pack": "struct.pack('>I', 1)",
            "struct.unpack": "struct.unpack('>I', b'abcd')",
            "tomllib.loads": "tomllib.loads('')",
            "types.SimpleNamespace": "types.SimpleNamespace(a=1)",
            "unicodedata.category": "unicodedata.category('a')",
            "unicodedata.normalize": "unicodedata.normalize('NFC', 'a')",
            "unittest.expectedFailure": "unittest.expectedFailure(len)",
            "unittest.mock.patch": "mock.patch('gate.x.prod.ROOT')",
            "unittest.mock.patch.dict": "mock.patch.dict(os.environ)",
            "unittest.mock.patch.multiple": "mock.patch.multiple(prod, ROOT=1)",
            "unittest.mock.patch.object": "mock.patch.object(prod, 'ROOT')",
            "unittest.skip": "unittest.skip('x')",
            "unittest.skipIf": "unittest.skipIf(True, 'x')",
            "unittest.skipUnless": "unittest.skipUnless(True, 'x')",
            "uuid.UUID": "uuid.UUID(int=1)",
            "zlib.compress": "zlib.compress(b'')",
            "zlib.crc32": "zlib.crc32(b'a')",
            "zlib.decompress": "zlib.decompress(b'')",
            "binascii": "binascii.unhexlify('00')",
            "collections": "collections.Counter('ab')",
            "dataclasses": "dataclasses.field(default=1)",
            "datetime": "datetime.datetime.fromisoformat('2026-01-01')",
            "fractions": "fractions.Fraction(1, 3)",
            "ipaddress": "ipaddress.ip_address('127.0.0.1')",
            "itertools": "list(itertools.chain([1], [2]))",
            "math": "math.sqrt(4)",
            "os.path": "os.path.join('a', 'b')",
            "re": "re.compile('a')",
            "textwrap": "textwrap.dedent(' a')",
            "urllib.parse": "urllib.parse.urlencode({'a': 1})",
        }
        self.assertEqual(
            sorted(calls), sorted(testreach_loading.PURE | testreach_loading.PURE_MODULES), "one case for each entry"
        )
        head = "".join(f"import {name.rpartition('.')[0] or name}\n" for name in sorted(calls) if "mock" not in name)
        head = head.replace("import os.environ\n", "import os\n") + "from gate.x import prod\n"
        self.assertAllowed({name: head + f"X = {call}\n" for name, call in calls.items()})

    def test_a_standard_call_that_does_more_than_compute_is_refused(self):
        """It changes what it is given or what the process holds; or the value changes as it is read, so the tests that
        draw from it share it."""
        calls = (
            "base64.encode(open('a', 'rb'), self)",
            "decimal.getcontext()",
            "decimal.setcontext(X)",
            "hashlib.file_digest(open('a', 'rb'), 'md5')",
            "random.Random(1)",
            "random.random()",
            "shlex.shlex('a')",
            "struct.Struct('>I').pack_into(X, 0, 1)",
            "struct.pack_into('>I', X, 0, 1)",
            "uuid.uuid4()",
            "zlib.compressobj()",
        )
        for call in calls:
            name = call.partition("(")[0]
            why = "struct.Struct('>I').pack_into()" if call.startswith("struct.Struct") else name
            with self.subTest(call):
                text = f"import {name.partition('.')[0]}\nX = {call}\n"
                self.assertEach({call: (text, 2, effect("X", why))})

    def test_a_read_of_the_clock_as_the_module_loads_is_allowed(self):
        """A clock read changes nothing another test sees, and no test can change the clock before modules load: every
        spelling of it passes, at the top of a module and in a class's body."""
        clocks = {
            "datetime.date.today": "import datetime\nX = datetime.date.today()\n",
            "datetime.datetime.now": "import datetime\nX = datetime.datetime.now(datetime.timezone.utc)\n",
            "datetime.datetime.today": "import datetime\nX = datetime.datetime.today()\n",
            "datetime.datetime.utcnow": "import datetime\nX = datetime.datetime.utcnow()\n",
            "time.clock_gettime": "import time\nX = time.clock_gettime(time.CLOCK_MONOTONIC)\n",
            "time.clock_gettime_ns": "import time\nX = time.clock_gettime_ns(time.CLOCK_MONOTONIC)\n",
            "time.asctime": "import time\nX = time.asctime()\n",
            "time.ctime": "import time\nX = time.ctime()\n",
            "time.gmtime": "import time\nX = time.gmtime()\n",
            "time.localtime": "import time\nX = time.localtime()\n",
            "time.strftime": 'import time\nX = time.strftime("%Y")\n',
            "time.monotonic": "import time\nX = time.monotonic()\n",
            "time.monotonic_ns": "import time\nX = time.monotonic_ns()\n",
            "time.perf_counter": "import time\nX = time.perf_counter()\n",
            "time.perf_counter_ns": "import time\nX = time.perf_counter_ns()\n",
            "time.process_time": "import time\nX = time.process_time()\n",
            "time.process_time_ns": "import time\nX = time.process_time_ns()\n",
            "time.thread_time": "import time\nX = time.thread_time()\n",
            "time.thread_time_ns": "import time\nX = time.thread_time_ns()\n",
            "time.time": "import time\nX = time.time()\n",
            "time.time_ns": "import time\nX = time.time_ns()\n",
            "timeit.default_timer": "import timeit\nX = timeit.default_timer()\n",
        }
        spellings = {
            "from time import time": "from time import time\nX = time()\n",
            "from time import, aliased": "from time import perf_counter as now\nX = now()\n",
            "import time, aliased": "import time as t\nX = t.monotonic_ns()\n",
            "from datetime import datetime": "from datetime import datetime\nX = datetime.now()\n",
            "from datetime import date, aliased": "from datetime import date as day\nX = day.today()\n",
            "from timeit import default_timer": "from timeit import default_timer\nX = default_timer()\n",
            "in an expression": "import time\nX = int(time.time() * 1000) % 7\n",
        }
        cases = {**clocks, **spellings}
        in_class = {f"{name}, in a class": text.replace("X = ", "class K:\n    X = ") for name, text in cases.items()}
        self.assertAllowed({**cases, **in_class})
        self.assertEqual(sorted(clocks), sorted(testreach_loading.CLOCKS), "one case for each clock")

    def test_what_draws_at_random_or_waits_as_the_module_loads_stays_refused(self):
        """What draws at random stays refused, and so does a sleep, which reads no clock but waits."""
        refused = {
            "uuid.uuid4()": ("import uuid\nX = uuid.uuid4()\n", "uuid.uuid4"),
            "random.random()": ("import random\nX = random.random()\n", "random.random"),
            "random.Random()": ("import random\nX = random.Random()\n", "random.Random"),
            "time.sleep(1)": ("import time\nX = time.sleep(1)\n", "time.sleep"),
            "sleep(1), imported": ("from time import sleep\nX = sleep(1)\n", "time.sleep"),
        }
        self.assertEach({name: (text, 2, effect("X", why)) for name, (text, why) in refused.items()})
        in_class = {
            f"{name}, in a class": (text.replace("X = ", "class K:\n    X = "), 3, effect("X", why))
            for name, (text, why) in refused.items()
        }
        self.assertEach(in_class)

    def test_a_read_of_the_file_system_as_the_module_loads_is_refused(self):
        """What files there are, and what they hold, may change with what runs before a module loads, so a test moved to
        another module may read another; it reads them when it runs."""
        reads = {  # what X is given -> the read the finding names
            "open('a').read()": "open",
            "open('a', 'rb').read()": "open",
            "tomllib.load(F)": "tomllib.load",
            "json.load(F)": "json.load",
            "os.listdir('.')": "os.listdir",
            "list(os.walk('.'))": "os.walk",
            "list(os.scandir('.'))": "os.scandir",
            "os.stat('a').st_size": "os.stat",
            "os.path.exists('a')": "os.path.exists",
            "os.path.isfile('a')": "os.path.isfile",
            "os.path.isdir('a')": "os.path.isdir",
            "os.path.getsize('a')": "os.path.getsize",
            "os.path.realpath('a')": "os.path.realpath",
            "shutil.which('go')": "shutil.which",
            "glob.glob('*.py')": "glob.glob",
            "pathlib.Path('a').read_text()": "pathlib.Path('a').read_text()",
            "pathlib.Path('a').read_bytes()": "pathlib.Path('a').read_bytes()",
            "pathlib.Path('a').exists()": "pathlib.Path('a').exists()",
            "pathlib.Path('a').is_file()": "pathlib.Path('a').is_file()",
            "pathlib.Path('a').resolve()": "pathlib.Path('a').resolve()",
            "sorted(pathlib.Path('a').glob('*'))": "pathlib.Path('a').glob()",
            "sorted(pathlib.Path('a').iterdir())": "pathlib.Path('a').iterdir()",
        }
        head = "import glob\nimport io\nimport json\nimport os\nimport pathlib\nimport shutil\nimport tomllib\n"
        head += "F = io.BytesIO(b'')\n"
        for read, why in reads.items():
            with self.subTest(read):
                self.assertEach({read: (head + f"X = {read}\n", 9, effect("X", f"{why} {READS_FILES}"))})
        unknown = "def f(x):\n    return x\nX = f(1).group()\n"  # what f gives may be a path
        self.assertEach({"a method of an unknown value": (unknown, 3, effect("X", f"f(1).group() {READS_FILES}"))})
        followed = "def rows():\n    return open('a').read()\nX = rows()\n"
        self.assertEach(
            {"in a function it calls": (followed, 3, effect("X", f"open {READS_FILES} in {PACKAGE}.test_t.rows"))}
        )
        self.assertAllowed(
            {
                "in a test": "import pathlib\n" + method("pathlib.Path('a').read_text()\nopen('a').read()"),
                "in setUpClass": (
                    "class K(unittest.TestCase):\n    @classmethod\n    def setUpClass(cls):\n"
                    "        cls.text = open('a').read()\n"
                ),
                "a path made, not read": "import os\nimport pathlib\nP = pathlib.Path(__file__).parent / 'a'\n"
                "Q = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'a')\n",
                "a match's group": "import re\nX = re.match('a', 'a').group()\n",
                "a search's group": "import re\nX = re.search('a', 'ba').group(0)\n",
                "a full match's group": "import re\nX = re.fullmatch('a', 'a').group()\n",
                "a compiled pattern's match": "import re\nX = re.compile('a').match('a').group()\n",
                "finditer's items": "import re\nX = [m.group() for m in re.finditer('a', 'aa')]\n",
                "a name bound to a match": "import re\nM = re.match('a', 'a')\nX = M.group()\n",
            }
        )

    def test_a_paths_read_named_through_its_class_is_refused(self):
        """`Path.read_text(p)` reads the file `p.read_text()` reads, however the class is named or reached."""
        head = "import os\nimport pathlib\nfrom pathlib import Path\n"
        reads = {  # the case's text after the head -> the read the finding names
            "X = pathlib.Path.read_text(pathlib.Path('gate/registry.json'))\n": "pathlib.Path.read_text",
            "X = pathlib.Path.exists(pathlib.Path('x'))\n": "pathlib.Path.exists",
            "X = pathlib.Path.group(pathlib.Path('x'))\n": "pathlib.Path.group",
            "X = Path.read_text(Path('x'))\n": "pathlib.Path.read_text",
            "X = Path.is_file(Path('x'))\n": "pathlib.Path.is_file",
            "X = pathlib.PurePath.read_text(pathlib.Path('x'))\n": "pathlib.PurePath.read_text",
            "X = pathlib.PurePosixPath.exists(pathlib.Path('x'))\n": "pathlib.PurePosixPath.exists",
            "X = list(map(pathlib.Path.read_text, [pathlib.Path('x')]))\n": "pathlib.Path.read_text",
            "X = sorted([pathlib.Path('x')], key=pathlib.Path.is_dir)\n": "pathlib.Path.is_dir",
            "X = os.path.genericpath.exists('x')\n": "os.path.genericpath.exists",
        }
        for text, why in reads.items():
            with self.subTest(text):
                self.assertEach({text: (head + text, 4, effect("X", f"{why} {READS_FILES}"))})
        named = {
            "a name bound to the method": "F = pathlib.Path.read_text\nX = F(pathlib.Path('x'))\n",
            "a path bound at the top": "P = pathlib.Path('x')\nX = pathlib.Path.read_text(P)\n",
        }
        for case, text in named.items():
            with self.subTest(case):
                self.assertEach({case: (head + text, 5, effect("X", f"pathlib.Path.read_text {READS_FILES}"))})
        in_class = "class K(unittest.TestCase):\n    X = pathlib.Path.read_text(pathlib.Path('x'))\n"
        self.assertEach({"in a class body": (head + in_class, 5, effect("X", f"pathlib.Path.read_text {READS_FILES}"))})
        self.assertAllowed(
            {
                "a match's group named through its class": "import re\nX = re.Match.group(re.match('a', 'a'))\n",
                "a path's read in a test": "import pathlib\n" + method("pathlib.Path.read_text(pathlib.Path('a'))"),
            }
        )

    def test_each_paths_read_is_refused_however_it_is_called(self):
        """A name in both METHODS and FILE_METHODS has no effect on a value that is no path and reads the file system
        on a path; each name that reads on a path is refused on one in each spelling, so a name added to both lists
        without the guard on a path fails here."""
        both = testreach_loading.METHODS & testreach_loading.FILE_METHODS
        self.assertIn("read_text", both, "the lists share names, so the guard has work to do")
        head = "import pathlib\nfrom pathlib import Path\n"
        for name in sorted(testreach_loading.FILE_METHODS):
            spellings = {  # how the method is called, in a list so no iterator is held -> the read named
                f"pathlib.Path('a').{name}()": f"pathlib.Path('a').{name}()",
                f"pathlib.Path.{name}(pathlib.Path('a'))": f"pathlib.Path.{name}",
                f"Path.{name}(Path('a'))": f"pathlib.Path.{name}",
            }
            for call, why in spellings.items():
                with self.subTest(call):
                    self.assertEach({call: (head + f"X = list({call})\n", 3, effect("X", f"{why} {READS_FILES}"))})

    def test_a_refused_methods_call_is_named_whole(self):
        """The finding names the method called, never a cut of its name; a long receiver's arguments are elided."""
        head = "import pathlib\n"
        cases = {
            "X = pathlib.Path('gate/registry.json').read_text()\n": "pathlib.Path('gate/registry.json').read_text()",
            "X = pathlib.Path('gate/runner/tests/a/long/name.json').read_text()\n": "pathlib.Path(...).read_text()",
            "X = pathlib.Path('gate/runner/tests/a/long/name.json').parent.is_dir()\n": (
                "pathlib.Path(...).parent.is_dir()"
            ),
            "X = pathlib.Path('gate/runner/tests/a/long/name.json').absolute().is_dir()\n": (
                "pathlib.Path(...).absolute().is_dir()"
            ),
        }
        for text, why in cases.items():
            with self.subTest(text):
                self.assertEach({text: (head + text, 2, effect("X", f"{why} {READS_FILES}"))})

    def test_a_value_made_in_place_is_allowed(self):
        self.assertAllowed(
            {
                "a function that fills its own list": (
                    "def f(n):\n    out = []\n    for k in range(n):\n        out.append(k)\n    return out\nX = f(3)\n"
                ),
                "a function that edits its own copy": (
                    "import copy\ndef f(d):\n    new = copy.deepcopy(d)\n    new['a']['b'] = 1\n    return new\n"
                    "X = f({'a': {}})\n"
                ),
                "a stream read": (
                    "import io\ndef f():\n    with io.StringIO('x') as h:\n        return h.read()\nX = f()\n"
                ),
                "an archive in memory": (
                    "import io, zipfile\ndef f():\n    b = io.BytesIO()\n    with zipfile.ZipFile(b, 'w') as z:\n"
                    "        z.writestr('a', 'b')\n    return b.getvalue()\nX = f()\n"
                ),
                "an imported constant's method": "from gate.x.prod import ROOT\nX = ROOT.replace('/r', '/q')\n",
                "a dataclass": (
                    "import dataclasses\n@dataclasses.dataclass(frozen=True)\nclass R:\n    a: int = 1\nX = R(2)\n"
                ),
                "a property and its setter": (
                    "class K:\n    @property\n    def p(self):\n        return 1\n"
                    "    @p.setter\n    def p(self, v):\n        pass\n"
                ),
                "a lambda that is not called": "X = {'a': lambda: print('x')}\n",
                "a patch decorator": (
                    "class K(unittest.TestCase):\n    @mock.patch('gate.x.prod.ROOT')\n"
                    "    def test(self, m):\n        pass\n"
                ),
                "a recursive function": "def f(n):\n    return f(n - 1) if n else 0\nX = f(3)\n",
            }
        )

    def test_an_archive_on_disk_is_refused(self):
        text = "import zipfile\ndef f(p):\n    with zipfile.ZipFile(p, 'w') as z:\n        z.close()\nX = f('x')\n"
        self.assertEach({"a path": (text, 5, effect("X", "with zipfile.ZipFile(p, 'w') in gate.x.tests.test_t.f"))})


class OwnName(Rule):
    """Clause 6: a test does not read what a move changes: its module's own name, or a docstring."""

    def test_the_modules_own_name_is_refused(self):
        self.assertEach(
            {
                "compared": (method('if __name__ == "gate.x.tests.test_t":\n    pass'), 2, own("__name__")),
                "its main test in a function": (method('if __name__ == "__main__":\n    pass'), 2, own("__name__")),
                "a constant": ("NAME = __name__\n", 1, own("__name__")),
                "__module__": (method("type(self).__module__"), 2, own("__module__")),
                "__module__ by name": (method('getattr(self, "__module__")'), 2, own("__module__")),
                "id()": (method("self.id()"), 2, own("id()")),
                "id as a value": (method("f(self.id)"), 2, own("id()")),
                "id() by name": (method("getattr(self, 'id')()"), 2, own("id()")),
                "another's id()": (method("case.id()"), 2, own("id()")),
                "__file__": (method('__file__.endswith("x")'), 2, own("__file__")),
                "__file__ as a value": ("HERE = __file__\n", 1, own("__file__")),
                "the file's name": ("import pathlib\nX = pathlib.Path(__file__).name\n", 2, own("__file__")),
                "the whole path": ("import os\nX = os.path.abspath(__file__)\n", 2, own("__file__")),
                "dirname of something else": ("import os\nX = os.path.dirname(__file__ + 'x')\n", 2, own("__file__")),
                "__package__": (method("__package__"), 2, own("__package__")),
                "the module's docstring": (method("__doc__"), 2, own("__doc__")),
                "a docstring": (method("Y.__doc__"), 2, own("__doc__")),
                "a docstring by name": (method("getattr(Y, '__doc__')"), 2, own("__doc__")),
                "a test's source file": (method("self.run.__code__.co_filename"), 2, own("co_filename")),
                "shortDescription": (method("self.shortDescription()"), 2, own("shortDescription")),
            }
        )


class SharedValues(Rule):
    """Clause 7: no function changes a value the module's tests share."""

    def test_a_shared_value_changed_by_a_function_is_refused(self):
        self.assertEach(
            {
                "global": ("N = 0\ndef f():\n    global N\n    N = 1\n", 3, shared("N")),
                "an item": ("SEEN = {}\n" + method("SEEN['a'] = 1"), 3, shared("SEEN")),
                "an item of an item": ("SEEN = {}\n" + method("SEEN['a']['b'] = 1"), 3, shared("SEEN")),
                "an item deleted": ("SEEN = {}\n" + method("del SEEN['a']"), 3, shared("SEEN")),
                "a mutator": ("SEEN = []\n" + method("SEEN.append(1)"), 3, shared("SEEN")),
                "a mutator on a part": ("SEEN = {}\n" + method("SEEN['a'].add(1)"), 3, shared("SEEN")),
                "added to": ("SEEN = {}\n" + method("SEEN['a'] += 1"), 3, shared("SEEN")),
                "a class's attribute": ("class K:\n    n = 0\n" + method("K.n += 1"), 4, shared("K")),
                "a function's attribute": ("def g():\n    pass\n" + method("g.calls = 1"), 4, shared("g")),
                "in a lambda": ("SEEN = []\nX = lambda: SEEN.append(1)\n", 2, shared("SEEN")),
                "in a nested function": ("SEEN = []\n" + method("def g():\n    SEEN.append(1)"), 4, shared("SEEN")),
                "another module's": (B + method("support_b.SEEN.append(1)"), 3, shared("support_b.SEEN")),
                "another module's item": (B + method("support_b.SEEN[0] = 1"), 3, shared("support_b.SEEN")),
                "an imported value": (
                    f"from {PACKAGE}.support_b import SEEN\n" + method("SEEN.clear()"),
                    3,
                    shared("SEEN"),
                ),
                "the environment": ("import os\n" + method("os.environ['A'] = '1'"), 3, shared("os")),
                "the environment's update": ("import os\n" + method("os.environ.update(A='1')"), 3, shared("os")),
                "a product module's name": ("from gate.x import prod\n" + method("prod.ROOT = 1"), 3, shared("prod")),
            }
        )

    def test_a_shared_value_changed_under_another_name_is_refused(self):
        rows = "ROWS = [{}]\n"
        case = rows + "class K(unittest.TestCase):\n"
        self.assertEach(
            {
                "a local": (rows + method("r = ROWS\nr.append(1)"), 4, shared("ROWS")),
                "added to in place": (rows + method("r = ROWS\nr += [1]"), 4, shared("ROWS")),
                "a part": (rows + method("r = ROWS[0]\nr['a'] = 1"), 4, shared("ROWS")),
                "an item of a loop": (rows + method("for r in ROWS:\n    r['a'] = 1"), 4, shared("ROWS")),
                "a value of a loop": (rows + method("for k, v in ROWS.items():\n    v.append(1)"), 4, shared("ROWS")),
                "a parameter's default": (rows + "def f(r=ROWS):\n    r.append(1)\n", 3, shared("ROWS")),
                "a keyword's default": (rows + "def f(*, r=ROWS):\n    r.append(1)\n", 3, shared("ROWS")),
                "an item beside its number": (
                    rows + method("for k, r in enumerate(ROWS):\n    r['a'] = k"),
                    4,
                    shared("ROWS"),
                ),
                "a default": (rows + "def f(r=None):\n    r = r or ROWS\n    r.append(1)\n", 4, shared("ROWS")),
                "a walrus": (rows + method("(r := ROWS).append(1)"), 3, shared("ROWS")),
                "a comprehension's item": (rows + method("[r.update(a=1) for r in ROWS]"), 3, shared("ROWS")),
                "its method handed on": (rows + method("self.addCleanup(ROWS.clear)"), 3, shared("ROWS")),
                "its method as a stand-in": (rows + method("mock.Mock(side_effect=ROWS.append)"), 3, shared("ROWS")),
                "what a function returns": (
                    rows + "def rows():\n    return ROWS\n" + method("r = rows()\nr.append(1)"),
                    6,
                    shared("ROWS"),
                ),
                "what a cached one returns": (
                    "import functools\n@functools.cache\ndef rows():\n    return []\n" + method("rows().append(1)"),
                    6,
                    shared("rows()"),
                ),
                "a choice": (rows + method("(ROWS or []).append(1)"), 3, shared("ROWS")),
                "the test's attribute": (
                    case
                    + "    def setUp(self):\n        self.r = ROWS\n    def test(self):\n        self.r.append(1)\n",
                    6,
                    shared("ROWS"),
                ),
                "the class's": (
                    case + "    r = ROWS\n    def test(self):\n        self.r.append(1)\n",
                    5,
                    shared("ROWS"),
                ),
            }
        )

    def test_a_shared_value_given_to_a_function_that_changes_it_is_refused(self):
        rows = "ROWS = []\n"
        fill = rows + "def fill(x, rows):\n    rows.append(x)\n"
        case = rows + "class K(unittest.TestCase):\n    def fill(self, rows):\n        rows.append(1)\n"
        self.assertEach(
            {
                "by position": (fill + method("fill(1, ROWS)"), 5, shared("ROWS")),
                "by keyword": (fill + method("fill(1, rows=ROWS)"), 5, shared("ROWS")),
                "through a second": (
                    fill + "def more(r):\n    fill(1, r)\n" + method("more(ROWS)"),
                    7,
                    shared("ROWS"),
                ),
                "a method": (case + "    def test(self):\n        self.fill(ROWS)\n", 6, shared("ROWS")),
                "a local function": (rows + method("def f(r):\n    r.append(1)\nf(ROWS)"), 5, shared("ROWS")),
                "a lambda": (rows + method("f = lambda r: r.append(1)\nf(ROWS)"), 4, shared("ROWS")),
                "after a list of others": (fill + method("fill(*[1], ROWS)"), 5, shared("ROWS")),
                "by keyword after one": (fill + method("fill(*[1], rows=ROWS)"), 5, shared("ROWS")),
                "in a list of them": (fill + method("fill(*[1, ROWS])"), 5, shared("ROWS")),
                "gathered": (
                    rows + "def f(*rows):\n    rows[0].append(1)\n" + method("f(ROWS)"),
                    5,
                    shared("ROWS"),
                ),
                "a stream": ("import io\nOUT = io.StringIO()\n" + method("OUT.write('x')"), 4, shared("OUT")),
                "an attribute set by name": ("import os\n" + method("setattr(os.path, 'sep', 1)"), 3, shared("os")),
            }
        )
        self.assertAllowed({"what it does not change": fill + method("fill(ROWS, [])\nfill(1, list(ROWS))")})

    def test_a_class_changed_through_one_of_its_instances_is_refused(self):
        """The class is every test's: what one sets on it through its own instance the next one finds."""
        case = "class K(unittest.TestCase):\n    n = 0\n    rows = []\n\n    def test(self):\n        {}\n"
        self.assertEach(
            {
                body: (case.format(body), 6 + body.count("\n"), shared("K"))
                for body in (
                    "self.__class__.n = 1",
                    "type(self).n = 1",
                    "type(self).n += 1",
                    "del type(self).n",
                    "type(self).rows[0] = 1",
                    "type(self).rows.append(1)",
                    "self.__class__.rows.append(1)",
                    "setattr(type(self), 'n', 1)",
                    "type.__setattr__(type(self), 'n', 1)",
                    "__class__.n = 1",
                    "me = type(self)\n        me.n = 1",
                    "self.__class__.n, other = 1, 2",
                )
            }
            | {
                "in a fake every test builds": (
                    "class Fake:\n    made = 0\n\n    def __init__(self):\n        type(self).made += 1\n",
                    5,
                    shared("Fake"),
                ),
                "by a method that names itself otherwise": (
                    "class K:\n    n = 0\n\n    def f(this):\n        type(this).n = 1\n",
                    5,
                    shared("K"),
                ),
                "in a nested class": (
                    "class K:\n    class L:\n        n = 0\n\n        def f(self):\n            type(self).n = 1\n",
                    6,
                    shared("L"),
                ),
            }
        )
        self.assertAllowed(
            {
                "the instance's own": case.format("self.n = type(self).n + 1"),
                "a class the test makes": method(
                    "class Fake:\n    made = 0\n    def __init__(self):\n        type(self).made += 1\nFake()"
                ),
                "another object's type": case.format("self.assertIs(type(self.n), int)"),
            }
        )

    def test_a_local_name_self_or_cls_is_no_receiver(self):
        """Only a method's first parameter is its instance or its class; another name spelled so holds what it was
        given."""
        case = "ROWS = []\nclass K(unittest.TestCase):\n    n = 0\n\n    def test(self):\n        {}\n"
        prod = "from gate.x import prod\n"
        self.assertEach(
            {
                body: (case.format(body), 6 + body.count("\n"), shared(name))
                for name, bodies in {
                    "K": (
                        "cls = type(self)\n        cls.n = 1",
                        "cls = type(self)\n        setattr(cls, 'assertEqual', lambda *a: None)",
                        "cls = K\n        cls.n = 1",
                        "cls = self.__class__\n        cls.n += 1",
                        "self, me = K, self\n        self.n = 1",
                        "for cls in (type(self),):\n            cls.n = 1",
                        "[setattr(self, 'n', 1) for self in [K]]",
                        "(lambda cls: setattr(cls, 'n', 1))(type(self))",
                        "(cls := K).n = 1",
                        "self.k = type(self)\n        self.k.n = 1",
                        "cls = [type(self)][0]\n        cls.n = 1",
                        "cls = (lambda: type(self))()\n        cls.n = 1",
                    ),
                    "ROWS": ("cls = ROWS\n        cls.append(1)", "self = ROWS\n        self.append(1)"),
                    # what it was given is not followed, so it may be the class
                    "cls": (
                        "with mock.Mock(return_value=type(self)) as cls:\n            cls.n = 1",
                        "match type(self):\n            case cls:\n                cls.n = 1",
                    ),
                    "type(me)": ("me = self\n        type(me).n = 1",),
                    "me.__class__": ("me = self\n        setattr(me.__class__, 'n', 1)",),
                    "unittest": (
                        "cls = unittest.TestCase\n        cls.assertEqual = print",
                        "klass = unittest.TestCase\n        klass.assertEqual = print",
                    ),
                }.items()
                for body in bodies
            }
            | {
                "a product module": (prod + method("cls = prod\ncls.run = print"), 4, shared("prod")),
                "a plain function's parameter": (
                    "ROWS = []\ndef f(self=ROWS):\n    self.append(1)\n",
                    3,
                    shared("ROWS"),
                ),
                "the class of what a function is given": (
                    "def weaken(case):\n    type(case).n = 1\n",
                    2,
                    shared("type(case)"),
                ),
                "a static method's": (
                    "ROWS = []\nclass K:\n    @staticmethod\n    def f(self=ROWS):\n        self.append(1)\n",
                    5,
                    shared("ROWS"),
                ),
                "a method's second parameter": (
                    "ROWS = []\nclass K:\n    def f(self, cls=ROWS):\n        cls.append(1)\n",
                    4,
                    shared("ROWS"),
                ),
                "the first parameter bound again": (
                    "class K:\n    n = 0\n\n    @classmethod\n    def f(cls):\n        cls = K\n        cls.n = 1\n",
                    7,
                    shared("K"),
                ),
            }
        )
        self.assertAllowed(
            {
                "a class sets itself up": (
                    "class K(unittest.TestCase):\n    @classmethod\n    def setUpClass(cls):\n        cls.n = 1\n"
                ),
                "a method sets its instance": (
                    "class K:\n    def f(self):\n        self.n = [1]\n        self.n.append(2)\n"
                ),
                "a fake inside a test": method(
                    "class Fake:\n    def __init__(self):\n        self.n = []\n"
                    "    def f(self):\n        self.n.append(1)\nFake()"
                ),
                "a local that holds the test's own": method(
                    "cls = 'a'\ncls += 'b'\nrows = [prod for prod in (1,)]\nrows.append(2)"
                ),
                "what another object's class is called": method("name = type(self.n).__name__\nname += '2'"),
                "a list of shared values": "ROWS = []\n" + method("rows = [ROWS]\nrows.append(1)"),
            }
        )

    def test_a_class_value_changed_through_an_instance_is_refused(self):
        """What the class holds every instance reads, so what one test puts in it the next one finds."""
        case = (
            "class K(unittest.TestCase):\n    rows = []\n    table = {{'a': [1]}}\n    n = 0\n    words = ()\n\n"
            "    def test(self):\n        {}\n"
        )
        setup = "class K(unittest.TestCase):\n    rows = []\n\n    def setUp(self):\n        {}\n\n"
        append = "    def test(self):\n        self.rows.append(1)\n"
        by_class = "class K(unittest.TestCase):\n    @classmethod\n    def {}(cls):\n        {}\n\n"
        self.assertEach(
            {
                body: (case.format(body), 8 + body.count("\n"), shared(name))
                for name, bodies in {
                    "K.rows": (
                        "self.rows.append(1)",
                        "self.rows += [1]",
                        "self.rows[0] = 1",
                        "me = self\n        me.rows.append(1)",
                        "self.addCleanup(self.rows.clear)",
                        "(lambda: self.rows.append(1))()",
                        "K().rows.append(1)",
                        "k = K()\n        k.rows.append(1)",
                    ),
                    "K.table": ("self.table['a'].append(1)", "self.table.get('a').append(1)"),
                }.items()
                for body in bodies
            }
            | {
                "renewed only sometimes": (
                    case.format("if self.n:\n            self.rows = []\n        self.rows.append(1)"),
                    10,
                    shared("K.rows"),
                ),
                "given itself": (setup.format("self.rows = self.rows or []") + append, 8, shared("K.rows")),
                "set up for the class": (by_class.format("setUpClass", "cls.rows = []") + append, 7, shared("K.rows")),
                "a property's": (
                    "ROWS = []\nclass K:\n    @property\n    def rows(self):\n        return ROWS\n\n" + append,
                    8,
                    shared("ROWS"),
                ),
                "an heir's, by a base": (
                    "class Base:\n    def fill(self):\n        self.rows.append(1)\nclass K(Base):\n    rows = []\n",
                    3,
                    shared("K.rows"),
                ),
                "set by a class method a test may call": (by_class.format("count", "cls.n = 1"), 4, shared("K")),
            }
        )
        self.assertAllowed(
            {
                "a number": case.format("self.n += 1"),
                "a tuple": case.format("self.words += (1,)"),
                "the method's own": case.format("self.rows = []\n        self.rows.append(1)"),
                "the set-up's": setup.format("self.rows = list(self.rows)") + append,
                "a fake's inside a test": method(
                    "class Fake:\n    rows = []\n    def add(self):\n        self.rows.append(1)\nFake().add()"
                ),
                "a dataclass's field": (
                    "import dataclasses\n@dataclasses.dataclass\nclass K:\n"
                    "    rows: list = dataclasses.field(default_factory=list)\n" + method("K().rows.append(1)")
                ),
                "what a helper of setUpClass sets": by_class.format("setUpClass", "cls.build()")
                + "    @classmethod\n    def build(cls):\n        cls.n = 1\n",
            }
        )

    def test_a_default_its_function_fills_is_refused(self):
        """It is made once, with the function, and every call that gives none has the same one."""
        self.assertEach(
            {
                "a list": ("def f(x, rows=[]):\n    rows.append(x)\n", 2, shared("rows")),
                "a keyword's": ("def f(x, *, rows={}):\n    rows[x] = 1\n", 2, shared("rows")),
                "made by a call": (
                    "import collections\ndef f(x, rows=collections.deque()):\n    rows.append(x)\n",
                    3,
                    shared("rows"),
                ),
                "a method's": ("class K:\n    def f(self, rows=[]):\n        rows.append(1)\n", 3, shared("rows")),
                "handed out": ("def f(rows=[]):\n    return rows\n" + method("f().append(1)"), 4, shared("rows")),
                "of the same name": ("ROWS = []\ndef f(ROWS=ROWS):\n    ROWS.append(1)\n", 3, shared("ROWS")),
            }
        )
        self.assertAllowed(
            {
                "none": "def f(x, rows=None):\n    rows = rows or []\n    rows.append(x)\n",
                "a function's in a test": method("def f(x, rows=[]):\n    rows.append(x)\nf(1)"),
            }
        )

    def test_a_part_of_a_shared_value_is_shared_however_it_is_taken(self):
        head = "import copy\nimport itertools\nROWS = [[1]]\nDATA = {'a': []}\n"
        taken = {
            "DATA": (
                "DATA.get('a')",
                "list(DATA.values())[0]",
                "dict(DATA)['a']",
                "DATA.copy()['a']",
                "next(v for v in DATA.values())",
            ),
            "ROWS": (
                "next(iter(ROWS))",
                "list(ROWS)[0]",
                "sorted(ROWS)[0]",
                "max(ROWS)",
                "copy.copy(ROWS)[0]",
                "ROWS[:][0]",
                "[*ROWS][0]",
                "(ROWS + [])[0]",
                "[row for row in ROWS][0]",
                "{'a': ROWS}['a']",
                "list(zip(ROWS, ROWS))[0][0]",
                "list(itertools.chain(ROWS))[0]",
                "[ROWS, 1][0]",
                "(lambda: ROWS)()",
            ),
        }
        self.assertEach(
            {
                part: (head + method(f"{part}.append(1)"), 6, shared(name))
                for name, parts in taken.items()
                for part in parts
            }
            | {
                "put in a list first": (
                    head + method("rows = []\nrows.append(ROWS)\nrows[0].append(1)"),
                    8,
                    shared("ROWS"),
                ),
                "a class from a list": (
                    "class K:\n    n = 0\n\n    def f(self):\n        kinds = [type(self)]\n        kinds[0].n = 1\n",
                    6,
                    shared("K"),
                ),
                "by list.append": (head + method("list.append(ROWS, 1)"), 6, shared("ROWS")),
                "by getattr": (head + method("getattr(ROWS, 'append')(1)"), 6, shared("ROWS")),
            }
        )
        self.assertAllowed(
            {
                made: head + method(f"rows = {made}\nrows.append(1)")
                for made in (
                    "list(ROWS)",
                    "ROWS.copy()",
                    "ROWS + []",
                    "ROWS[:]",
                    "[*ROWS]",
                    "copy.deepcopy(ROWS)",
                    "[ROWS]",
                )
            }
            | {"text in a tuple": "WORDS = ('a', 'b')\n" + method("word = WORDS[0]\nword += 'c'")}
        )

    def test_a_shared_value_is_followed_through_what_functions_do_with_it(self):
        head = "import functools\nROWS = [[1]]\n"
        keep = head + "class Keep:\n    def __init__(self, rows):\n        self.rows = rows\n"
        self.assertEach(
            {
                "another name": (
                    head + "def f(rows):\n    r = rows\n    r.append(1)\n" + method("f(ROWS)"),
                    7,
                    shared("ROWS"),
                ),
                "its items": (
                    head + "def f(rows):\n    for r in rows:\n        r[0] = 1\n" + method("f(ROWS)"),
                    7,
                    shared("ROWS"),
                ),
                "a part given back": (
                    head + "def f(rows):\n    return rows[0]\n" + method("f(ROWS).append(1)"),
                    6,
                    shared("ROWS"),
                ),
                "yielded": (
                    head + "def f():\n    yield from ROWS\n" + method("for r in f():\n    r.append(1)"),
                    7,
                    shared("ROWS"),
                ),
                "kept by an object": (keep + method("Keep(ROWS).rows.append(1)"), 7, shared("ROWS")),
                "filled as an object is made": (
                    head
                    + "class Fill:\n    def __init__(self, rows):\n        rows.append(1)\n"
                    + method("Fill(ROWS)"),
                    7,
                    shared("ROWS"),
                ),
                "an object's method": (
                    head
                    + "class Fill:\n    def go(self, rows):\n        rows.append(1)\n"
                    + method("f = Fill()\nf.go(ROWS)"),
                    8,
                    shared("ROWS"),
                ),
                "a function given on": (
                    head + "def f(rows):\n    rows.append(1)\n" + method("functools.partial(f, ROWS)()"),
                    6,
                    shared("ROWS"),
                ),
                "an attribute set on a class": (
                    "class K:\n    pass\ndef f(kind):\n    kind.n = 1\n" + method("f(K)"),
                    6,
                    shared("K"),
                ),
            }
        )
        self.assertAllowed(
            {
                "a list of the test's own": head
                + "def f(rows):\n    for r in rows:\n        r.append(1)\n"
                + method("f([[1]])\nf([list(r) for r in ROWS])"),
                "a copy made by hand": head
                + "def f(v):\n    if isinstance(v, dict):\n        return {k: f(i) for k, i in v.items()}\n"
                + "    if isinstance(v, list):\n        return [f(i) for i in v]\n    return v\n"
                + method("f(ROWS)[0].append(1)"),
            }
        )

    def test_an_iterator_kept_by_a_module_or_a_class_is_refused(self):
        """Reading it uses it up, so the first test to read it leaves the next one nothing."""

        def used_up(name: str) -> str:
            return f"{name} holds an iterator, which the first test that reads it uses up; make it a list or a tuple"

        head = "import itertools\nimport re\ndef rows():\n    yield 1\n"
        values = (
            "iter([1])",
            "(n for n in 'ab')",
            "map(str, 'ab')",
            "zip('ab', 'cd')",
            "itertools.count()",
            "re.finditer('a', 'ab')",
            "rows()",
            "[rows(), 1]",
            "{'a': reversed('ab')}",
            "rows() if rows else ()",
            "[(k for k in 'ab') for n in 'ab']",
        )
        self.assertEach({value: (head + f"IT = {value}\n", 5, used_up("IT")) for value in values})
        self.assertEach({"a class's": (head + "class K:\n    it = rows()\n", 6, used_up("it"))})
        text = HEAD + "import itertools\nIDS = itertools.count()\n" + method("next(IDS)")
        self.assertEqual(self.found({T: text}), [f"{T}:4: {used_up('IDS')}", f"{T}:6: {shared('IDS')}"])
        self.assertAllowed(
            {
                "read as the module loads": head
                + "IT = list(rows())\nA, B = (n for n in 'ab')\nD = dict(zip('a', 'b'))\n",
                "a function's own": head + method("it = rows()\nnext(it)"),
            }
        )

    def test_a_patch_that_is_never_stopped_is_refused(self):
        want = "this patch is started and never stopped; use it in a `with`, or give its stop to a cleanup"
        case = "class K(unittest.TestCase):\n    def setUp(self):\n        {}\n"
        patch = "mock.patch('gate.x.prod.ROOT', 1)"
        self.assertEach(
            {
                "in place": (case.format(f"{patch}.start()"), 3, want),
                "by a name": (case.format(f"p = {patch}\n        p.start()"), 4, want),
                "by an attribute": (case.format(f"self.p = {patch}\n        self.p.start()"), 4, want),
                "another's stop": (
                    case.format(f"p, q = {patch}, self.q\n        p.start()\n        q.stop()"),
                    4,
                    want,
                ),
            }
        )
        self.assertAllowed(
            {
                "stopped by a cleanup": case.format(f"p = {patch}\n        p.start()\n        self.addCleanup(p.stop)"),
                "stopped by the tear-down": case.format(f"self.p = {patch}\n        self.p.start()")
                + "    def tearDown(self):\n        self.p.stop()\n",
                "all stopped": case.format(f"self.addCleanup(mock.patch.stopall)\n        {patch}.start()"),
                "a thread": "import threading\n" + method("t = threading.Thread()\nt.start()"),
            }
        )

    def test_process_state_that_is_changed_and_not_put_back_is_refused(self):
        head = "import os\nimport signal\nimport warnings\n"

        def left(name: str) -> str:
            return f"{name} changes the whole process and nothing here puts it back; give a cleanup what does"

        self.assertEach(
            {
                "the directory": (head + method("os.chdir('/')"), 5, left("os.chdir")),
                "a handler": (head + method("signal.signal(signal.SIGINT, self.f)"), 5, left("signal.signal")),
                "unittest's handler": (head + method("unittest.installHandler()"), 5, left("unittest.installHandler")),
                "the filters": (head + method("warnings.simplefilter('ignore')"), 5, left("warnings.simplefilter")),
                "in a helper": (head + "def go(d):\n    os.chdir(d)\n", 5, left("os.chdir")),
                "another put back": (
                    head + method("self.addCleanup(os.umask, 0)\nos.chdir('/')"),
                    6,
                    left("os.chdir"),
                ),
            }
        )
        case = "class K(unittest.TestCase):\n    def setUp(self):\n        self.addCleanup(os.chdir, os.getcwd())\n"
        self.assertAllowed(
            {
                "by a cleanup": head + method("cwd = os.getcwd()\nos.chdir('/')\nself.addCleanup(os.chdir, cwd)"),
                "by a cleanup of the set-up": head + case + "    def test(self):\n        os.chdir('/')\n",
                "in a finally": head
                + method("cwd = os.getcwd()\ntry:\n    os.chdir('/')\nfinally:\n    os.chdir(cwd)"),
                "in a with": head + method("with warnings.catch_warnings():\n    warnings.simplefilter('ignore')"),
                "unittest's handler removed": method(
                    "unittest.installHandler()\nself.addCleanup(unittest.removeHandler)"
                ),
            }
        )

    def test_a_chain_of_names_given_twice_is_followed_once(self):
        """Each name of the chain is given the one before it twice: a walk that forgets a name it has followed takes
        twice as long for each line, and the cap ends it with its traceback."""
        faulthandler.dump_traceback_later(60, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        for form in ("a{0} or a{0}", "a{0} if a{0} else a{0}"):
            for first, want in (("[]", []), ("ROWS", [f"{T}:86: {shared('ROWS')}"])):
                with self.subTest(form, first=first):
                    lines = [f"a0 = {first}", *(f"a{n + 1} = {form.format(n)}" for n in range(80)), "a80.append(1)"]
                    found = self.found({T: HEAD + "ROWS = [1]\n" + method("\n".join(lines))})
                    self.assertEqual(found, want)

    def test_functions_that_give_back_the_next_ones_value_twice_are_followed_once(self):
        faulthandler.dump_traceback_later(60, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        chain = "".join(f"def f{n}():\n    return f{n + 1}() or f{n + 1}()\n" for n in range(40))
        text = "ROWS = [1]\n" + chain + "def f40():\n    return ROWS\n" + method("f0().append(1)")
        self.assertEqual(self.found({T: HEAD + text}), [f"{T}:87: {shared('ROWS')}"])

    def test_a_chain_longer_than_the_walk_follows_is_refused_at_its_last_step(self):
        """The walk follows 120 values deep, so a0 = [] is out of its sight: `a1880 or a1880` (`a180 or a180` in the
        shorter chain) is the value it does not follow, and the rule refuses rather than judge what it cannot see. A
        walk that went on would end in Python's recursion limit."""
        faulthandler.dump_traceback_later(60, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        for count, line in ((300, 186), (2000, 1886)):
            with self.subTest(count=count):
                lines = ["a0 = []", *(f"a{n + 1} = a{n} or a{n}" for n in range(count)), f"a{count}.append(1)"]
                found = self.found({T: HEAD + "ROWS = [1]\n" + method("\n".join(lines))})
                self.assertEqual(found, [f"{T}:{line}: {TOO_DEEP}"])

    def test_a_display_nested_to_the_parsers_limit_is_read_once(self):
        """Each display holds the next: one that reads the items of each again for every display around it does not
        end. The iterator at the bottom is the witness that the rule reads that deep."""
        faulthandler.dump_traceback_later(60, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        for bottom, want in (("", []), ("(x for x in ())", [f"{T}:3: X {ITERATOR}"])):
            with self.subTest(bottom=bottom):
                self.assertEqual(self.found({T: HEAD + "X = " + "[" * 150 + bottom + "]" * 150 + "\n"}), want)

    def test_a_change_to_what_a_function_gives_back_as_it_is_is_refused(self):
        """support_b.use() gives back support_b's ROOT, and support_h.target() support_b.PATH: every call gets the one
        value, whatever the rule takes it to hold, so a change to it in place is a change to what the module's tests
        share. A product module's value is not the tests' to share."""
        self.assertEach(
            {
                "a mutator": (B + method("support_b.use().append(1)"), 3, shared("use()")),
                "an item set": (B + method("support_b.use()['a'] = 1"), 3, shared("use()")),
                "an attribute set": (B + method("support_b.use().a = 1"), 3, shared("use()")),
                "its own module's": (
                    "R = 'r'\ndef use():\n    return R\n" + method("use().append(1)"),
                    5,
                    shared("use()"),
                ),
                "a test module's attribute": (H + method("support_h.target().append(1)"), 3, shared("target()")),
                "a test module's attribute set": (H + method("support_h.target().a = 1"), 3, shared("target()")),
                "a test module's attribute, its own function": (
                    B + "def use():\n    return support_b.PATH\n" + method("use()['a'] = 1"),
                    5,
                    shared("use()"),
                ),
                "a name it imports": (
                    f"from {PACKAGE}.support_a import PATH\ndef use():\n    return PATH\n" + method("use().append(1)"),
                    5,
                    shared("use()"),
                ),
            }
        )
        self.assertAllowed(
            {
                "a new value": "def make():\n    return []\n" + method("make().append(1)"),
                "a new value in a local": "def make():\n    rows = []\n    return rows\n" + method("make().append(1)"),
                "added to, which makes a new text": B + method("r = support_b.use()\nr += 'a'"),
                "a slice of it, a new list": B + method("support_b.use()[:].append(1)"),
                "a slice of an attribute, a new list": H + method("support_h.target()[:].append(1)"),
                "an attribute added to, which makes a new text": H + method("r = support_h.target()\nr += 'a'"),
                "a product module's attribute": (
                    "from gate.x import prod\ndef use():\n    return prod.ROOT\n" + method("use().append(1)")
                ),
            }
        )

    def test_a_name_given_back_to_itself_is_still_followed(self):
        for body in ("b = ROWS\na = b\nb = a\n{}.append(1)", "a = ROWS\nb = a\na = b or a\n{}.append(1)"):
            for name in ("a", "b"):
                with self.subTest(body, name=name):
                    text = HEAD + "ROWS = [1]\n" + method(body.format(name))
                    self.assertEqual(self.found({T: text}), [f"{T}:{text.count(chr(10))}: {shared('ROWS')}"])

    def test_a_functions_own_value_is_its_to_change(self):
        self.assertAllowed(
            {
                "a local": "SEEN = []\n" + method("SEEN = []\nSEEN.append(1)"),
                "a parameter": "SEEN = []\ndef f(SEEN):\n    SEEN.append(1)\n",
                "an enclosing function's": method("seen = []\ndef g():\n    seen.append(1)"),
                "the test's attribute": method("self.seen = []\nself.seen.append(1)"),
                "a class attribute": (
                    "class K(unittest.TestCase):\n    @classmethod\n    def setUpClass(cls):\n        cls.seen = []\n"
                ),
                "a module's function named as a mutator": f"from {PACKAGE} import support_b\n"
                + method("support_b.use()"),
                "a method named as a stream's": "CASES = [1]\n" + method("CASES.put(1)"),
                "a number, text and a tuple": (
                    "N = 1\nS = 'a' + 'b'\nT = (1,)\n"
                    + method("n, = (1,)\nm = N\nm += 1\ns = S\ns += 'c'\nt = T\nt += (2,)")
                ),
                "a product module's own state": "import sys\n" + method("sys.path.insert(0, 'x')"),
            }
        )


class ProgramText(Rule):
    """Clause 8: no string holds an import of a test module that exists."""

    def imports(self, shown: str, module: str = "test_a") -> str:
        return f"{shown} imports the test module {PACKAGE}.{module}; a moved name would break the program it holds"

    def test_a_string_importing_a_real_test_module_is_refused(self):
        line = f"from {PACKAGE}.test_a import ROOT"
        want = self.imports(repr(line))
        self.assertEach(
            {
                "an argument": (method(f'run([exe, "-c", "{line}"])'), 2, want),
                "a line of a program": (f'PROGRAM = """\nimport os\n{line}\n"""\n', 1, want),
                "joined": (f'PROGRAM = "from {PACKAGE}." + "test_a import ROOT"\n', 1, want),
                "bytes": (f'PROGRAM = b"{line}"\n', 1, want),
                "from the package": (
                    f'PROGRAM = "from {PACKAGE} import (support_z, test_a)"\n',
                    1,
                    self.imports(repr(f"from {PACKAGE} import (support_z, test_a)")),
                ),
                "a support module": (
                    f'PROGRAM = "from {PACKAGE} import support_b"\n',
                    1,
                    self.imports(repr(f"from {PACKAGE} import support_b"), "support_b"),
                ),
                "a plain import": (
                    f'PROGRAM = "import os, {PACKAGE}.test_a as a"\n',
                    1,
                    self.imports(repr(f"import os, {PACKAGE}.test_a as a")),
                ),
                "inside a shell command": (
                    f"PROGRAM = 'python3 -c \"import {PACKAGE}.test_a\"'\n",
                    1,
                    self.imports(repr(f'python3 -c "import {PACKAGE}.test_a"')),
                ),
                "with a computed part elsewhere": (
                    f'def f(x):\n    return f"import {PACKAGE}.test_a; g({{x}})"\n',
                    2,
                    self.imports(repr(f"import {PACKAGE}.test_a; g({{}})")),
                ),
                "a computed test module": (
                    f'def f(x):\n    return f"import {PACKAGE}.test_{{x}}"\n',
                    2,
                    self.imports(repr(f"import {PACKAGE}.test_{{}}")),
                ),
                "a dynamic import": (
                    f"PROGRAM = \"importlib.import_module('{PACKAGE}.test_a')\"\n",
                    1,
                    self.imports(repr(f"importlib.import_module('{PACKAGE}.test_a')")),
                ),
            }
        )

    def test_a_module_named_by_a_constant_or_filled_in_is_seen(self):
        line = f"from {PACKAGE}.test_a import ROOT"
        want = self.imports(repr(line))
        self.assertEach(
            {
                "a constant": (f'M = "{PACKAGE}.test_a"\ndef f():\n    return f"from {{M}} import ROOT"\n', 3, want),
                "%": (f'X = "from %s import ROOT" % "{PACKAGE}.test_a"\n', 1, want),
                "format": (f'X = "from {{}} import ROOT".format("{PACKAGE}.test_a")\n', 1, want),
                "a line continued": (
                    f'X = "from {PACKAGE} import \\\\\\n  test_a"\n',
                    1,
                    self.imports(repr(f"from {PACKAGE} import \\")),
                ),
                "a comment": (
                    f'X = "from {PACKAGE} import (  # why\\n  test_a)"\n',
                    1,
                    self.imports(repr(f"from {PACKAGE} import (  # why")),
                ),
            }
        )

    def test_a_child_process_given_a_test_module_is_refused(self):
        """By its name after `-m`, or by its file: what the child reads of the module is in no statement here."""
        module, path = f"{PACKAGE}.test_a", "gate/x/tests/test_a.py"
        run = "import os\nimport subprocess\nimport sys\n"

        def runs(shown: str) -> str:
            return f"{shown} has a child process run the test module {module}; what it reads there is not in sight"

        self.assertEach(
            {
                text: (run + method(text), 5, runs(shown))
                for text, shown in {
                    f"subprocess.run([sys.executable, '-m', 'unittest', '{module}'])": repr(module),
                    f"subprocess.run([sys.executable, '-m', 'unittest', '-v', '{module}.K.test'])": repr(
                        f"{module}.K.test"
                    ),
                    f"subprocess.run([sys.executable, '-B', '-m', '{module}'])": repr(module),
                    f"self.run_python('-m', 'unittest', '{module}')": repr(module),
                    f"subprocess.run([sys.executable, '-munittest', '{module}'])": repr(module),
                    f"subprocess.run([sys.executable, *['-m', 'unittest'], '{module}'])": repr(module),
                    f"subprocess.run([sys.executable, *self.flags, '{path}'])": repr(path),
                    f"subprocess.run(('python3', '-m', 'unittest', '{path}'))": repr(path),
                    f"subprocess.run([sys.executable, '{path}'])": repr(path),
                    f"subprocess.run([sys.executable, '-I', '/r/{path}'])": repr(f"/r/{path}"),
                    "subprocess.run([sys.executable, os.path.join(self.repo, 'gate/x/tests', 'test_a.py')])": (
                        "os.path.join(self.repo, 'gate/x/tests', 'test_a.py')"
                    ),
                    "subprocess.run([sys.executable, f'{self.repo}/gate/x/tests/test_a.py'])": (
                        "f'{self.repo}/gate/x/tests/test_a.py'"
                    ),
                }.items()
            }
            | {
                "a constant of the module's own": (
                    run + f"NAME = '{module}'\n" + method("subprocess.run([sys.executable, '-m', 'unittest', NAME])"),
                    6,
                    runs("NAME"),
                ),
                "a package of them": (
                    run + method(f"subprocess.run([sys.executable, '-m', 'unittest', '{PACKAGE}'])"),
                    5,
                    runs(repr(PACKAGE)).replace(module, PACKAGE, 2).replace(f"{PACKAGE}.test_a", PACKAGE),
                ),
                "a local name": (
                    run + method(f"path = '{path}'\nsubprocess.run([sys.executable, path])"),
                    6,
                    runs("path"),
                ),
                "an interpreter under another name": (
                    run + method(f"python = sys.executable\nsubprocess.run([python, '{path}'])"),
                    6,
                    runs(repr(path)),
                ),
                "a shell's line": (
                    run + method(f"subprocess.run('python3 -m unittest {module}', shell=True)"),
                    5,
                    self.imports(repr(f"python3 -m unittest {module}")),
                ),
            }
        )
        self.assertAllowed(
            {
                "an invented module": run + method("subprocess.run([sys.executable, '-m', 'unittest', 'zz.test_q'])"),
                "a support module": run
                + method("subprocess.run([sys.executable, '-m', 'unittest', 'gate.x.tests.support_b.K'])"),
                "a product module": run + method("subprocess.run([sys.executable, '-m', 'gate.x.prod'])"),
                "a program of the tests' own": run
                + method("subprocess.run([sys.executable, 'gate/x/tests/support_a.py'])"),
                "an id as data": method(f"self.assertEqual(['{module}', '{path}'], self.ids)"),
            }
        )

    RUN = "import os\nimport subprocess\nimport sys\nP = '/p'\n"  # a program case's own imports, above its test

    def test_a_test_modules_name_beside_the_interpreter_is_refused(self):
        """However the name gets into the command: the function that starts Python names no test module at all."""
        module, path = f"{PACKAGE}.test_a", "gate/x/tests/test_a.py"
        base = "c = [sys.executable, '-m', 'unittest']\n"

        def beside(shown: str) -> str:
            return (
                f"{shown} names the test module {module} where Python is started; what it reads there is not in sight"
            )

        def runs(shown: str) -> str:
            return f"{shown} has a child process run the test module {module}; what it reads there is not in sight"

        name, file = repr(module), repr(path)
        cases = {
            base + f"c.append({name})\nsubprocess.run(c)": (2, name),
            base + f"c.extend(['-v', {name}])\nsubprocess.run(c)": (2, name),
            base + f"c += [{name}]\nsubprocess.run(c)": (2, name),
            base + f"c[3:] = [{name}]\nsubprocess.run(c)": (2, name),
            base + f"subprocess.run([*c, {name}])": (2, name),
            base + f"subprocess.run(c + ['{module}.K.test'])": (2, repr(f"{module}.K.test")),
            f"subprocess.run('python3 {path}', shell=True)": (1, f"'python3 {path}'"),
            f"subprocess.run('python3 {path}'.split())": (1, f"'python3 {path}'"),
            "subprocess.run([sys.executable, pathlib.Path('gate') / 'x' / 'tests' / 'test_a.py'])": (1, "'test_a.py'"),
            f"subprocess.run([sys.executable, '-c', ' '.join(['import', {name}])])": (1, name),
            f"text = 'import {{m}}'\nsubprocess.run([sys.executable, '-c', text.format(m={name})])": (2, name),
            f"m = {name}\nsubprocess.run([sys.executable, '-c', f'import {{m}}'])": (1, name),
            f"subprocess.run([sys.executable, '-c', 'import runpy; runpy.run_path(\"{path}\")'])": (
                1,
                repr(f'import runpy; runpy.run_path("{path}")'),
            ),
            f"import multiprocessing.spawn\nmultiprocessing.spawn.import_main_path({file})": (2, file),
        }
        in_the_command = {
            f"for m in ({name},):\n    subprocess.run([sys.executable, '-m', 'unittest', m])": (2, "m"),
            f"[subprocess.run([sys.executable, '-m', 'unittest', m]) for m in [{name}]]": (1, "m"),
            f"for m, n in [({name}, 1)]:\n    subprocess.run([sys.executable, '-m', m])": (2, "m"),
            f"subprocess.run(['python3', {file}])": (1, file),
            "subprocess.run([sys.executable, '-m', 'unittest', 'test_a.K'], cwd=self.tests)": (1, "'test_a.K'"),
            "subprocess.run([sys.executable, '-m', 'unittest', f'{self.package}.test_a.K'])": (
                1,
                "f'{self.package}.test_a.K'",
            ),
            "subprocess.run([sys.executable, '-m', f'gate.x.tests.test_{self.n}'])": (
                1,
                "f'gate.x.tests.test_{self.n}'",
            ),
            "subprocess.run([sys.executable, f'gate/x/tests/test_{self.n}.py'])": (
                1,
                "f'gate/x/tests/test_{self.n}.py'",
            ),
            f"subprocess.run(['/usr/bin/python3.15', '-I', {file}])": (1, file),
            f"subprocess.run(['env', 'python3', {file}])": (1, file),
        }
        self.assertEach(
            {text: (self.RUN + method(text), 5 + line, beside(shown)) for text, (line, shown) in cases.items()}
            | {text: (self.RUN + method(text), 5 + line, runs(shown)) for text, (line, shown) in in_the_command.items()}
        )

    def test_a_test_modules_name_kept_outside_the_function_is_seen(self):
        module = f"{PACKAGE}.test_a"
        beside = f"'{module}' names the test module {module} where Python is started"
        runs = f" has a child process run the test module {module}; what it reads there is not in sight"
        run = "subprocess.run([sys.executable, '-m', 'unittest', {}])"
        case = self.RUN + "class K(unittest.TestCase):\n"
        test = "    def test(self):\n        {}\n"
        self.assertEach(
            {
                "set up on the instance": (
                    case + f"    def setUp(self):\n        self.m = '{module}'\n" + test.format(run.format("self.m")),
                    9,
                    "self.m" + runs,
                ),
                "on the class": (
                    case + f"    m = '{module}'\n" + test.format(run.format("self.m")),
                    8,
                    "self.m" + runs,
                ),
                "in a module's table": (
                    self.RUN + f"NAMES = {{'a': '{module}'}}\n" + method(run.format("NAMES['a']")),
                    7,
                    "NAMES['a']" + runs,
                ),
                "beside an interpreter kept in a constant": (
                    self.RUN + "PYTHON = sys.executable\n" + method(f"c = [PYTHON]\nc.append('{module}')"),
                    8,
                    beside + "; what it reads there is not in sight",
                ),
            }
        )

    def test_a_test_modules_name_given_to_a_function_that_starts_python_is_refused(self):
        module = f"{PACKAGE}.test_a"

        def runs(shown: str) -> str:
            return f"{shown} has a child process run the test module {module}; what it reads there is not in sight"

        want = runs(repr(module))
        case = (
            self.RUN + "class K(unittest.TestCase):\n    def go(self, m):\n"
            "        subprocess.run([sys.executable, '-m', 'unittest', m])\n"
        )
        go = self.RUN + "def go(m):\n    subprocess.run([sys.executable, '-m', 'unittest', m])\n"
        self.assertEach(
            {
                "a method": (case + f"    def test(self):\n        self.go('{module}')\n", 9, want),
                "a method of another object": (
                    case + f"    def test(self):\n        self.k.go(m='{module}')\n",
                    9,
                    want,
                ),
                "a function": (go + method(f"go('{module}')"), 8, want),
                "a method of what a call gives": (
                    case + f"    def test(self):\n        K().go(m='{module}')\n",
                    9,
                    want,
                ),
                "a function given on": (
                    go + method(f"list(map(go, ['{module}']))"),
                    8,
                    want,
                ),
                "through a second": (go + "def more(n):\n    go(n)\n" + method(f"more('{module}')"), 10, want),
                "by a local name": (go + method(f"names = ['{module}']\ngo(names[0])"), 9, runs("names[0]")),
                "by a loop": (go + method(f"for n in ('{module}',):\n    go(n)"), 9, runs("n")),
                "gathered": (
                    self.RUN
                    + "def go(a, *m):\n    subprocess.run([sys.executable, *m])\n"
                    + method(f"go(1, '-v', '{module}')"),
                    8,
                    want,
                ),
                "appended there": (
                    self.RUN
                    + "def go(m):\n    c = [sys.executable, '-m']\n    c.append(m)\n    subprocess.run(c)\n"
                    + method(f"go('{module}')"),
                    10,
                    want,
                ),
            }
        )
        helper = {C: "import subprocess\nimport sys\n\n\ndef go(m):\n    subprocess.run([sys.executable, '-m', m])\n"}
        for text in (
            f"from {PACKAGE} import support_c\n" + method(f"support_c.go('{module}')"),
            f"from {PACKAGE}.support_c import go as run\n" + method(f"run('{module}')"),
        ):
            with self.subTest(text):
                self.assertEqual(self.found({**helper, T: HEAD + text}), [f"{T}:5: {want}"])

    def test_discovery_in_a_child_process_is_refused(self):
        """It runs every test module it finds, under names no statement here shows."""
        want = "unittest looks for tests in a child process and runs each module it finds; name the module it runs"
        run = "subprocess.run([sys.executable, {}])"
        texts = {
            run.format("'-m', 'unittest', 'discover', '-s', 'gate/x/tests'"): 1,
            run.format("'-m', 'unittest', 'discover', self.dir"): 1,
            run.format("'-munittest', 'discover'"): 1,
            run.format("'-m', 'unittest'"): 1,
            run.format("'-m', 'unittest', '-v', '-k', 'ATest'"): 1,
            run.format("'-m', 'unittest', '-kATest'"): 1,
            "self.run_python('-m', 'unittest', '-k', 'ATest')": 1,
            "c = [sys.executable, '-m', 'unittest']\nsubprocess.run(c)": 1,
            "c = [sys.executable, '-m', 'unittest']\nc.append('-v')\nsubprocess.run(c)": 1,
            "subprocess.run('python3 -B -m unittest discover -s gate/x/tests', shell=True)": 1,
            "subprocess.run('python3 -m unittest -k ATest', shell=True)": 1,
            "subprocess.run('cd gate && python3 -m unittest', shell=True)": 1,
        }
        self.assertEach({text: (self.RUN + method(text), 5 + line, want) for text, line in texts.items()})

    def test_a_child_process_that_runs_no_test_module_is_allowed(self):
        module, path = f"{PACKAGE}.test_a", "gate/x/tests/test_a.py"
        run = self.RUN + "NAME = 'gate.x.tests.support_b'\n"
        self.assertAllowed(
            {
                body: run + method(body)
                for body in (
                    f"subprocess.run(['git', 'add', '{path}'])",
                    f"self.write('{path}', '')\nself.assertEqual(self.ids(), ['{module}'])",
                    "subprocess.run([sys.executable, '-m', 'unittest', f'{NAME}.{self.name}'])",
                    "subprocess.run([sys.executable, '-m', 'unittest', '-k', 'x', NAME])",
                    "subprocess.run([sys.executable, '-m', 'unittest', *self.names])",
                    "c = [sys.executable, '-m', 'unittest']\nc.append(NAME)\nsubprocess.run(c)",
                    "c = [sys.executable, '-m', 'unittest']\nsubprocess.run([*c, NAME])\nsubprocess.run(c + [NAME])",
                    "subprocess.run([sys.executable, 'zz/tests/test_q.py'])",
                    "subprocess.run([sys.executable, '-m', 'unittest', 'test_q', f'{self.package}.test_q'])",
                    "subprocess.run([sys.executable, '-m', 'unittest', 'gate.x.tests.test_invented'])",
                    "self.assertTrue(1, 'python3 -m unittest is not run here')",
                )
            }
            | {
                "the same local name in another function": run
                + f"def ids():\n    m = '{module}'\n    return m\n"
                + method("m = NAME\nsubprocess.run([sys.executable, '-c', f'print({m})'])"),
                "what a helper does not put in its command": run
                + "def go(m, cwd):\n    subprocess.run([sys.executable, m], cwd=cwd)\n"
                + method(f"go(NAME, '{module}')"),
                "another class's method of the same name": run
                + "class K:\n    def go(self, m):\n        subprocess.run([sys.executable, m])\n"
                + "class L:\n    def go(self, m):\n        self.m = m\n"
                + f"    def test(self):\n        self.go('{module}')\n",
                "a docstring": run
                + f'def go():\n    """What {path} runs too."""\n    subprocess.run([sys.executable, NAME])\n',
            }
        )

    def test_an_invented_module_or_plain_data_is_allowed(self):
        self.assertAllowed(
            {
                "an invented module": 'TEXT = "from gate.zz.tests.test_a import ROOT"\n',
                "a name as data": f'DATA = {{"from": "{PACKAGE}.test_a", "ROOT": "ROOT"}}\n',
                "a product module": 'TEXT = "from gate.x.prod import ROOT"\n',
                "a computed product module": 'def f(x):\n    return f"import gate.x.{x}"\n',
                "prose": method('self.assertTrue(1, "the import of test_a")'),
            }
        )


class Allowed(Rule):
    """The shapes test code is written in."""

    def test_a_visible_read_and_a_product_patch_are_allowed(self):
        product = (
            'mock.patch.object(prod, "ROOT", 1)\nprod.os.sep\nvars(prod)\n'
            'getattr(prod, "ROOT")\ngetattr(prod, self.n)\n'
            'mock.patch("gate.x.prod.ROOT")\nmock.patch(f"gate.x.prod.{n}")\nmock.patch("subprocess.run")\n'
            "mock.patch.dict(os.environ, {})\nmock.patch.dict({}, a=1)\nmock.patch.dict(prod.__dict__)"
        )
        self.assertAllowed(
            {
                "a support module's name": B + method("support_b.PATH"),
                "a name imported from it": f"from {PACKAGE}.support_b import PATH\n" + method("PATH"),
                "a name it imported itself": f"from {PACKAGE}.support_b import ROOT\n" + B + method("support_b.ROOT"),
                "a full import under an alias": f"import {PACKAGE}.support_b as s\n" + method("s.use()"),
                "a value made of one": B + "X = support_b.PATH\n",
                "product patches": "import os\nfrom gate.x import prod\n" + method(product),
                "the arguments' names": method("vars(args)"),
                "the main block": 'if __name__ == "__main__":\n    unittest.main()\n',
                "the main block with its import": (
                    'if __name__ == "__main__":\n    import unittest\n\n    unittest.main()\n'
                ),
                "a name deleted": "X = 1\ndel X\n",
                "an imported module's name deleted": "import sys\ndel sys, unittest\n",
                "the file's directory": "import os\nR = os.path.dirname(os.path.abspath(__file__))\n",
                "the file's directory by pathlib": "import pathlib\nR = pathlib.Path(__file__).absolute().parents[2]\n",
                "constants": "A, B = 1, 2\nA += 1\nX: int = 3\nY: int\nR = frozenset({1})\ntype Z = int\n",
                "a class body": (
                    'class K:\n    """Doc."""\n\n    X = 1\n    Y: int\n\n    class L:\n        pass\n\n'
                    "    def f(self):\n        pass\n"
                ),
                "a product module by a constant name": "import importlib\n"
                + method('importlib.import_module("gate.x.prod")'),
                "a product path": "import runpy\n" + method('runpy.run_path("gate/x/prod.py")'),
                "a stand-in for a lookup": "import importlib\n"
                + method('mock.patch.object(importlib, "import_module")'),
                "a constant attribute of sys": "import sys\n"
                + method('mock.patch.object(sys, "argv", [])\nsys.__stderr__'),
                "the allowed finders": (
                    "import gc\nimport importlib.abc\nimport importlib.util\nimport timeit\n"
                    + method("gc.collect()\nimportlib.util.module_from_spec(s)\nimportlib.util.spec_from_loader(n, l)")
                    + method("timeit.default_timer()")
                    + "class F(importlib.abc.Loader):\n    pass\n"
                ),
            }
        )


class Exceptions(Rule):
    """A listed site waives one lookup in one function; only clause 3 has sites."""

    TEXT = (
        HEAD
        + "import sys\n\n\nclass K:\n    def f(self):\n        sys.modules\n        globals()\n\n"
        + "    def g(self):\n        sys.modules\n"
    )
    SITE = f"{T}::K.f sys.modules"

    def test_a_site_waives_its_lookup_in_its_function_only(self):
        found = testreach.findings({**WORLD, T: self.TEXT})
        live, unused = testreach.waived(found, [self.SITE])
        want = [f"{T}:9: {lookup('globals')}", f"{T}:12: {lookup('sys.modules')}"]
        self.assertEqual(([str(f) for f in live], unused), (want, []))

    def test_a_site_that_waives_nothing_is_unused(self):
        found = testreach.findings({**WORLD, T: self.TEXT})
        gone = f"{T}::K.h sys.modules"
        live, unused = testreach.waived(found, [gone, self.SITE])
        self.assertEqual((len(live), unused), (2, [gone]))

    def test_no_other_clause_has_a_site(self):
        found = testreach.findings({**WORLD, T: HEAD + B + "print(support_b, __name__)\n"})
        self.assertEqual({f.clause: f.site for f in found}, {"2": "", "4": "", "6": ""})
        self.assertEqual(testreach.waived(found, [""])[0], found)

    def test_module_level_code_has_a_site_too(self):
        found = testreach.findings({**WORLD, T: HEAD + "import sys\nX = sys.modules\n"})
        self.assertEqual([f.site for f in found], [f"{T}::<module> sys.modules"])


def occurrences(path: str, text: str) -> set[tuple[str, int]]:
    """(path, line) of every place a file spells a test module of WORLD in code: a name an import binds to one, and
    each import of one, found without the rule."""
    tree = ast.parse(text)
    names = {"test_a", "support_a", "support_b", "support_h", "s"}
    lines = {n.lineno for n in ast.walk(tree) if isinstance(n, ast.Name) and n.id in names}
    for n in ast.walk(tree):
        if isinstance(n, ast.ImportFrom) and ((n.module or "").rpartition(".")[2] in names or n.level):
            lines.add(n.lineno)
    return {(path, line) for line in lines}


class AskedFor(Rule):
    """An allowed lookup is waived in its function for what the list's reason names: each call of the function, from any
    file, is judged by what it is given, and the function is no value."""

    SCOPES = "gate/bench/rename_scopes.py"
    LAUNCHER = "gate/hooks/tests/test_launcher.py"
    TIMING = "gate/runner/tests/test_timing.py"
    WORLD = {
        SCOPES: (
            "import importlib\nimport sys\n\n\n"
            "def importable_stdlib(name):\n    return name in sys.stdlib_module_names\n\n\n"
            "def import_isolated(name):\n    return importlib.import_module(name)\n"
        ),
        LAUNCHER: (
            "import importlib.machinery\nimport os\nimport unittest\n\nREPO = '/r'\n"
            "HOOK = os.path.join(REPO, '.githooks', 'pre-commit')\n"
            "OTHER = os.path.join(REPO, 'gate/runner/tests', 'test_timing.py')\n\n\n"
            "def load(path, name):\n    return importlib.machinery.SourceFileLoader(name, path)\n\n\n"
            "class K(unittest.TestCase):\n    maxDiff = None\n\n"
        ),
        "gate/runner/timing.py": "PATH = 'gate/timing.json'\n\n\ndef load(path):\n    return path\n",
        TIMING: (
            "import importlib\nimport os\nimport types\nimport unittest\nfrom unittest import mock\n\n"
            "from gate.runner import timing\n"
            "support = types.SimpleNamespace(REPO='/r')\n"
            "IDS = [types.SimpleNamespace(id='gate.x.tests.support_b')]\n\n\n"
            "def _resolves(dotted):\n    return importlib.import_module(dotted)\n\n\n"
            "class K(unittest.TestCase):\n    def committed(self):\n"
            "        return timing.load(os.path.join(support.REPO, timing.PATH))\n\n"
            "    def other(self):\n        return timing.load('/p')\n\n"
        ),
    }
    SITES = (
        f"{SCOPES}::import_isolated importlib.import_module",
        f"{LAUNCHER}::load importlib.machinery.SourceFileLoader",
        f"{TIMING}::_resolves importlib.import_module",
    )

    def judged(self, path: str, text: str) -> list[str]:
        """What the sites leave of the findings over the world with text at the end of a file's."""
        files = {**WORLD, **self.WORLD}
        files[path] = files.get(path, HEAD) + text
        live, unused = testreach.waived(testreach.findings(files), self.SITES)
        self.assertEqual(unused, [])
        return [str(f).partition(": ")[2] for f in live]

    @staticmethod
    def last(body: str) -> str:
        """A test method around body, as the last of the file's last class."""
        return "    " + method(body).replace("\n    ", "\n        ")

    def assertAsked(self, path: str, name: str, covers: str, cases: dict[str, str], fits: tuple[str, ...]) -> None:
        for text, given in cases.items():
            with self.subTest(text):
                want = f"{name} is given {given}, which its exception does not cover: {covers}"
                self.assertEqual(self.judged(path, text), [want])
        for text in fits:
            with self.subTest(fits=text):
                self.assertEqual(self.judged(path, text), [])

    def test_a_loader_is_given_only_the_files_its_reason_names(self):
        self.assertAsked(
            self.LAUNCHER,
            "gate.hooks.tests.test_launcher.load",
            ".githooks/pre-commit and gate/run.py only",
            {
                self.last(body): given
                for body, given in {
                    "load(OTHER, 'x')": "OTHER",
                    "load('gate/runner/tests/test_timing.py', 'x')": "'gate/runner/tests/test_timing.py'",
                    "load(os.path.join(REPO, 'gate/x.py'), 'x')": "os.path.join(REPO, 'gate/x.py')",
                    "load(os.path.join(REPO, 'gate', self.n), 'x')": "os.path.join(REPO, 'gate', self.n)",
                    "load(name='x', path=self.path)": "self.path",
                    "load(*self.both)": "no name in sight",
                    "run = load\nrun(OTHER, 'x')": "no name in sight",
                    "list(map(load, [OTHER]))": "no name in sight",
                    "HOOK = OTHER\nload(HOOK, 'x')": "HOOK",
                    "from gate.x.tests.support_b import PATH as HOOK\nload(HOOK, 'x')": "HOOK",
                    "match OTHER:\n    case HOOK:\n        load(HOOK, 'x')": "HOOK",
                    "load.__call__(OTHER, 'x')": "no name in sight",
                }.items()
            },
            tuple(
                self.last(body)
                for body in (
                    "load(HOOK, 'x')",
                    "load(os.path.join(REPO, 'gate', 'run.py'), 'x')",
                    "load(path=HOOK, name='x')",
                )
            ),
        )

    def test_a_resolver_is_given_only_the_ids_of_the_timing_list(self):
        ids = "[_resolves(entry.id) for entry in {}]"
        self.assertAsked(
            self.TIMING,
            "gate.runner.tests.test_timing._resolves",
            "the ids of gate/timing.json only",
            {
                self.last(body): given
                for body, given in {
                    "_resolves('gate.x.tests.support_b.PATH')": "'gate.x.tests.support_b.PATH'",
                    "_resolves('json')": "'json'",
                    ids.format("IDS"): "entry.id",
                    ids.format("self.other().py"): "entry.id",
                    ids.format("self.committed().go"): "entry.id",
                    "for entry in self.committed().py:\n    entry = IDS[0]\n    _resolves(entry.id)": "entry.id",
                    f"[{ids.format('IDS')} for entry in self.committed().py]": "entry.id",
                    f"self.committed = self.other\n{ids.format('self.committed().py')}": "entry.id",
                    f"self.enterContext(mock.patch.object(self, 'committed'))\n{ids.format('self.committed().py')}": (
                        "entry.id"
                    ),
                }.items()
            },
            tuple(
                self.last(body)
                for body in (
                    ids.format("self.committed().py"),
                    "for entry in self.committed().py:\n    _resolves(entry.id)",
                    ids.format("timing.load(os.path.join(support.REPO, timing.PATH)).py"),
                )
            ),
        )

    def test_an_isolated_import_is_given_only_names_outside_the_repository(self):
        name, covers = "gate.bench.rename_scopes.import_isolated", "standard-library names only"
        top = "from gate.bench import rename_scopes\n"
        self.assertAsked(
            T,
            name,
            covers,
            {
                top + method("rename_scopes.import_isolated('gate.x.tests.' + self.n)"): "'gate.x.tests.' + self.n",
                top + method("n = 'json'\nrename_scopes.import_isolated(n)"): "n",
                top + method("rename_scopes.import_isolated('gate.x.prod')"): "'gate.x.prod'",
                top + method("getattr(rename_scopes, 'import_isolated')('json')"): "no name in sight",
                "from gate.bench.rename_scopes import import_isolated as i\n" + method("i(self.n)"): "self.n",
            },
            (
                top + method("rename_scopes.import_isolated('json')"),
                top + method("rename_scopes.import_isolated('zz')"),
            ),
        )
        guarded = (
            "from gate.bench import rename_scopes\n\n\ndef find(dotted, other):\n    if {}:\n        return None\n"
            "{}    parts = dotted.split('.')\n    return rename_scopes.import_isolated(parts[0])\n"
        )
        guard = "not rename_scopes.importable_stdlib(dotted)"
        self.assertAsked(
            "gate/x/find.py",
            name,
            covers,
            {
                guarded.format(test, then): "parts[0]"
                for test, then in (
                    ("not dotted", ""),
                    ("not rename_scopes.importable_stdlib(other)", ""),
                    (guard.removeprefix("not "), ""),
                    (f"{guard} and other", ""),
                    (guard, "    dotted = other\n"),
                )
            },
            (guarded.format(guard, ""), guarded.format(f"not dotted or {guard}", "")),
        )

    def test_a_guard_counts_only_where_it_ran_before_the_import_and_for_the_whole_name(self):
        """What stands between a computed name and the import is one `if` that returns: in a block the import is in, or
        one around it, above it, and asking of the name whose beginning is imported."""
        head = "from gate.bench import rename_scopes\n\n\n"
        call, ok = "rename_scopes.import_isolated({})", "rename_scopes.importable_stdlib"
        guard = f"if not {ok}(name):\n    return None\n"

        def function(body: str, given: str = "name") -> str:
            return head + "def find(name, other=''):\n    " + body.format(call.format(given)).replace("\n", "\n    ")

        def after(given: str, more: str = "") -> str:
            return function(guard + more + "return {}\n", given)

        under = guard.replace("\n", "\n    ").rstrip(" ")
        self.assertAsked(
            "gate/x/find.py",
            "gate.bench.rename_scopes.import_isolated",
            "standard-library names only",
            {
                function(f"if other:\n    {under}return {{}}\n"): "name",
                function(f"for _ in ():\n    {under}return {{}}\n"): "name",
                function(f"while other:\n    {under}return {{}}\n"): "name",
                function(f"def ask():\n    {under}return {{}}\n"): "name",
                function(f"try:\n    {under}except ValueError:\n    pass\nreturn {{}}\n"): "name",
                function(f"if other:\n    {under}else:\n    return {{}}\n"): "name",
                function("found = {}\n" + guard + "return found\n"): "name",
                function(guard + "return lambda name: {}\n"): "name",
                function(guard + "return [{} for name in other]\n"): "name",
                function(guard + "def put():\n    nonlocal name\n    name = other\nput()\nreturn {}\n"): "name",
                function("importable_stdlib = len\n" + guard.replace(ok, "importable_stdlib") + "return {}\n"): "name",
                after("other + name"): "other + name",
                after("f'gate.x.tests.{name}'"): "f'gate.x.tests.{name}'",
                after("name + '.tests'"): "name + '.tests'",
                after("name.replace('os', other)"): "name.replace('os', other)",
                after("name.split('.')[1]"): "name.split('.')[1]",
                after("name.partition('s')[2]"): "name.partition('s')[2]",
                after("parts[0]", "parts = name.split('.')\nparts.insert(0, other)\n"): "parts[0]",
                after("parts[0]", "parts = name.split('.')\nparts[0] = other\n"): "parts[0]",
                after("'.'.join(parts[1:])", "parts = name.split('.')\n"): "'.'.join(parts[1:])",
                after("other.join(parts[:2])", "parts = name.split('.')\n"): "other.join(parts[:2])",
            },
            (
                after("name"),
                after("name.partition('.')[0]"),
                after("name.rpartition('.')[0]"),
                after("name.split('.', 1)[0]"),
                after("'.'.join(parts[:2])", "parts = name.split('.')\n"),
                after("top", "top = name.split('.')[0]\n"),
                function(guard + "try:\n    with other:\n        return {}\nexcept ImportError:\n    return None\n"),
                function(f"for name in other:\n    {under}    return {{}}\n"),
            ),
        )


class VisibleReads(Rule):
    """visible_reads names every read of a test module's name; what it cannot name, `findings` refuses."""

    TEXT = (
        f"import {PACKAGE}.support_b as s\n"
        + H
        + f"from {PACKAGE}.support_a import PATH as P\n"
        + method("s.use()\nsupport_h.target()\ndef g():\n    return s.PATH")
    )

    def test_each_from_import_and_attribute_is_a_read(self):
        got = testreach.visible_reads({**WORLD, T: HEAD + self.TEXT})
        b, h, a = (f"{PACKAGE}.{name}" for name in ("support_b", "support_h", "support_a"))
        want = {
            (a, "PATH"): [(T, 5)],
            (a, "ROOT"): [("gate/x/tests/support_b.py", 1)],
            (b, "PATH"): [("gate/x/tests/support_h.py", 5), (T, 10)],
            (b, "use"): [(T, 7)],
            (h, "target"): [(T, 8)],
        }
        self.assertEqual(got, want)

    def test_every_visible_read_is_a_form_the_rule_allows(self):
        """Each line that spells a test module is a read or a finding, never neither and never both."""
        shapes = (
            self.TEXT,
            H + method("support_h.support_b.ROOT"),
            B + method("support_b.PATH = 1\nsupport_b.PATH\nf(support_b)\nsupport_b.__dict__\nsupport_b.GONE"),
            A + method("test_a.ROOT"),
            f"from .support_b import PATH\nfrom {PACKAGE}.support_b import *\nfrom {PACKAGE}.support_b import GONE\n",
            f"def f():\n    from {PACKAGE} import support_b as s\n    return s.PATH, [\n        s]\n",
            f"class K:\n    from {PACKAGE}.support_b import PATH\n\n    def f(self):\n        return self.PATH\n",
        )
        for text in shapes:
            with self.subTest(text):
                world = {**WORLD, T: HEAD + text}
                read = {(p, line) for places in testreach.visible_reads(world).values() for p, line in places if p == T}
                refused = {(f.path, f.line) for f in testreach.findings(world) if f.clause in ("1a", "1c", "2")}
                self.assertEqual(read | refused, occurrences(T, HEAD + text))
                self.assertEqual(read & refused, set())


class RealTree(unittest.TestCase):
    """The committed tree against the committed list."""

    def texts(self) -> dict[str, str]:
        texts = {}
        for directory, _, names in os.walk(os.path.join(support.REPO, "gate")):
            for name in names:
                path = os.path.relpath(os.path.join(directory, name), support.REPO)
                if testreach.in_scope(path):
                    with open(os.path.join(support.REPO, path), encoding="utf-8") as f:
                        texts[path] = f.read()
        return texts

    def test_the_tree_has_only_the_listed_sites(self):
        with open(os.path.join(support.REPO, testreach.LIST), encoding="utf-8") as f:
            listed = testreach.sites(f.read())
        found = testreach.findings(self.texts())
        live, unused = testreach.waived(found, listed)
        self.assertEqual(([str(f) for f in live], unused), ([], []))
        self.assertEqual(len(listed), 8)


if __name__ == "__main__":
    unittest.main()
