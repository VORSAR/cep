"""Tests for gate/bench/rename_lookups.py: the Python proof's refusals for exception classes, printed names, computed
lookups, hooks, argparse dests and refused imports (design note §3.6). Every expected message is written by hand."""

import json
import unittest

from gate.bench import rename_lookups, renamecheck

EXCEPTION_MESSAGE = "is an exception class; exception classes are not renamed this sprint"

WORK = "def run_row() -> int:\n    return 0\n\n\ndef check_row() -> int:\n    return 1\n"


def _rename_map(entries: tuple[tuple[str, str, str], ...], literals: tuple[dict[str, object], ...]) -> bytes:
    py = [{"module": m, "object": o, "to": t} for m, o, t in entries]
    return json.dumps({"schema": 1, "commit": "refactor: names", "py": py, "literals": list(literals)}).encode()


class LookupRefusalsTest(unittest.TestCase):
    """Each refusal of §3.6 with its green twin."""

    def refusals(
        self,
        sources: dict[str, str],
        *entries: tuple[str, str, str],
        literals: tuple[dict[str, object], ...] = (),
    ) -> list[str]:
        index = renamecheck.index_modules(sources)
        rmap = renamecheck.load_map("test", _rename_map(entries, literals))
        resolved, refused = renamecheck.resolve_entries(index, rmap)
        self.assertEqual(refused, [])
        self.assertEqual(len(resolved), len(entries))
        return rename_lookups.lookup_refusals(index, rmap, resolved)

    # Exception classes (the owner's strict rule).

    def test_exception_class_rename_is_refused(self) -> None:
        sources = {"pkg/errs.py": "class Failure(RuntimeError):\n    pass\n\n\nclass Broken(Failure):\n    pass\n"}
        got = self.refusals(sources, ("pkg.errs", "Failure", "Fault"), ("pkg.errs", "Broken", "Snapped"))
        self.assertEqual(
            got, [f"py[0]: pkg.errs:Failure {EXCEPTION_MESSAGE}", f"py[1]: pkg.errs:Broken {EXCEPTION_MESSAGE}"]
        )

    def test_non_exception_class_rename_is_equal(self) -> None:
        sources = {
            "pkg/plain.py": "class Plain:\n    pass\n\n\nclass Child(Plain):\n    pass\n",
            "pkg/encode.py": "import json\n\n\nclass Encoder(json.JSONEncoder):\n    pass\n",
        }
        got = self.refusals(sources, ("pkg.plain", "Child", "Kid"), ("pkg.encode", "Encoder", "Writer"))
        self.assertEqual(got, [])

    def test_exception_class_reaching_type_name_print_is_refused(self) -> None:
        sources = {
            "pkg/errs.py": (
                "class Failure(Exception):\n    pass\n\n\ndef report(err: Failure) -> str:\n"
                "    return type(err).__name__\n"
            )
        }
        got = self.refusals(sources, ("pkg.errs", "Failure", "Fault"))
        self.assertEqual(got, [f"py[0]: pkg.errs:Failure {EXCEPTION_MESSAGE}"])

    def test_exception_class_with_printed_text_listed_is_refused(self) -> None:
        sources = {
            "pkg/errs.py": (
                "class Failure(Exception):\n    pass\n\n\ndef report(err: Failure) -> str:\n"
                "    return type(err).__name__\n\n\nEXPECTED = 'Failure: boom'\n"
            )
        }
        literal = {"file": "pkg/errs.py", "line": 9, "from": "Failure: boom", "to": "Fault: boom"}
        got = self.refusals(sources, ("pkg.errs", "Failure", "Fault"), literals=(literal,))
        self.assertEqual(got, [f"py[0]: pkg.errs:Failure {EXCEPTION_MESSAGE}"])

    def test_exception_caught_by_name_before_printing_handler_is_refused(self) -> None:
        sources = {
            "pkg/errs.py": (
                "import traceback\n\n\nclass Failure(Exception):\n    pass\n\n\n"
                "def main() -> int:\n    try:\n        work()\n    except Failure:\n        return 1\n"
                "    except Exception:\n        traceback.print_exc()\n        return 2\n    return 0\n\n\n"
                "def work() -> None:\n    raise Failure('x')\n"
            )
        }
        got = self.refusals(sources, ("pkg.errs", "Failure", "Fault"))
        self.assertEqual(got, [f"py[0]: pkg.errs:Failure {EXCEPTION_MESSAGE}"])

    # Printed values (DQ-9).

    def test_annotated_instance_printed_refuses_class_rename(self) -> None:
        sources = {
            "pkg/model.py": "class Row:\n    pass\n",
            "pkg/show.py": 'from pkg.model import Row\n\n\ndef show(row: Row) -> None:\n    print(f"{row!r}")\n',
        }
        got = self.refusals(sources, ("pkg.model", "Row", "Record"))
        self.assertEqual(got, ["py[0]: pkg.model:Row: its name is printed at pkg/show.py:5"])

    def test_printed_class_with_listed_literal_is_still_refused(self) -> None:
        sources = {
            "pkg/model.py": "class Row:\n    pass\n",
            "pkg/show.py": (
                'from pkg.model import Row\n\n\ndef show(row: Row) -> None:\n    print(f"{row!r}")\n\n\n'
                "EXPECTED = '<Row>'\n"
            ),
        }
        literal = {"file": "pkg/show.py", "line": 8, "from": "<Row>", "to": "<Record>"}
        got = self.refusals(sources, ("pkg.model", "Row", "Record"), literals=(literal,))
        self.assertEqual(got, ["py[0]: pkg.model:Row: its name is printed at pkg/show.py:5"])

    def test_repr_of_a_string_does_not_refuse_class_rename(self) -> None:
        sources = {
            "pkg/model.py": "class Row:\n    pass\n",
            "pkg/show.py": (
                "from pkg.model import Row\n\n\ndef show(name: str) -> str:\n    made = Row()\n"
                "    return repr(name) + repr('Row') + str(len([made]))\n"
            ),
        }
        got = self.refusals(sources, ("pkg.model", "Row", "Record"))
        self.assertEqual(got, [])

    def test_class_printed_outside_except_binding_is_refused(self) -> None:
        sources = {
            "pkg/model.py": (
                "class Row:\n    pass\n\n\ndef describe() -> str:\n    try:\n        item = Row()\n"
                "    except ValueError as err:\n        return str(err)\n    return type(item).__name__\n"
            )
        }
        got = self.refusals(sources, ("pkg.model", "Row", "Record"))
        self.assertEqual(got, ["py[0]: pkg.model:Row: its name is printed at pkg/model.py:10"])

    # A class or function printed by its own name (break-it E7). One form per line 6 of label().

    PRINTED_FORMS = (
        "{name}.__name__",
        "{name}.__qualname__",
        "repr({name})",
        "str({name})",
        "format({name})",
        'f"{{{name}}}"',
        '"%s" % {name}',
        '"{{}}".format({name})',
        "print({name})",
    )

    def test_class_printed_by_its_own_name_is_refused(self) -> None:
        for form in self.PRINTED_FORMS:
            with self.subTest(form=form):
                printed = form.format(name="Widget")
                sources = {
                    "pkg/shape.py": f"class Widget:\n    pass\n\n\ndef label() -> object:\n    return {printed}\n"
                }
                got = self.refusals(sources, ("pkg.shape", "Widget", "Gadget"))
                self.assertEqual(got, ["py[0]: pkg.shape:Widget: its name is printed at pkg/shape.py:6"])

    def test_function_printed_by_its_own_name_is_refused(self) -> None:
        for form in self.PRINTED_FORMS:
            with self.subTest(form=form):
                printed = form.format(name="make")
                sources = {
                    "pkg/shape.py": f"def make() -> int:\n    return 1\n\n\ndef label():\n    return {printed}\n"
                }
                got = self.refusals(sources, ("pkg.shape", "make", "build"))
                self.assertEqual(got, ["py[0]: pkg.shape:make: its name is printed at pkg/shape.py:6"])

    def test_class_used_without_printing_its_name_is_equal(self) -> None:
        for used in ("Widget()", "isinstance(x, Widget)", "Widget.attr", "type(x).__name__"):
            with self.subTest(used=used):
                sources = {
                    "pkg/shape.py": (
                        f"class Widget:\n    attr = 1\n\n\ndef label(x: str) -> object:\n    return {used}\n"
                    )
                }
                self.assertEqual(self.refusals(sources, ("pkg.shape", "Widget", "Gadget")), [])

    def test_function_used_without_printing_its_name_is_equal(self) -> None:
        for used in ("make()", "str(make())", 'f"{make()}"', "make.__doc__", "callable(make)"):
            with self.subTest(used=used):
                sources = {
                    "pkg/shape.py": f"def make() -> int:\n    return 1\n\n\ndef label() -> object:\n    return {used}\n"
                }
                self.assertEqual(self.refusals(sources, ("pkg.shape", "make", "build")), [])

    def test_plain_dataclass_in_printing_module_is_equal(self) -> None:
        sources = {
            "pkg/model.py": (
                "import dataclasses\n\n\n@dataclasses.dataclass\nclass Row:\n    count: int\n\n\n"
                "def show(total: int) -> None:\n    row = Row(count=total)\n"
                '    print(row.count, f"{total} rows")\n'
            )
        }
        got = self.refusals(sources, ("pkg.model", "Row", "Record"), ("pkg.model", "Row.count", "tally"))
        self.assertEqual(got, [])

    # Computed attribute names (NR-5).

    STEPS = (
        "class Steps:\n    def run_all(self, names: list[str]) -> None:\n        for name in names:\n"
        '            getattr(self, "step_" + name)()\n\n    def prepare(self) -> None:\n        pass\n\n'
        "    def step_load(self) -> None:\n        pass\n"
    )

    def test_rename_onto_getattr_pattern_is_refused(self) -> None:
        got = self.refusals({"pkg/tool.py": self.STEPS}, ("pkg.tool", "Steps.prepare", "step_prepare"))
        self.assertEqual(
            got,
            [
                "py[0]: pkg.tool:Steps.prepare (prepare or step_prepare) may be reached by a non-literal lookup at "
                "pkg/tool.py:4"
            ],
        )

    def test_rename_off_getattr_pattern_is_refused(self) -> None:
        got = self.refusals({"pkg/tool.py": self.STEPS}, ("pkg.tool", "Steps.step_load", "load"))
        self.assertEqual(
            got,
            [
                "py[0]: pkg.tool:Steps.step_load (step_load or load) may be reached by a non-literal lookup at "
                "pkg/tool.py:4"
            ],
        )

    def test_rename_outside_both_patterns_is_equal(self) -> None:
        got = self.refusals({"pkg/tool.py": self.STEPS}, ("pkg.tool", "Steps.prepare", "setup_all"))
        self.assertEqual(got, [])

    ROW = "class Row:\n    def total(self) -> int:\n        return 1\n"

    def test_attrgetter_non_literal_refuses_member_rename(self) -> None:
        sources = {
            "pkg/model.py": self.ROW,
            "pkg/use.py": (
                "import operator\n\nfrom pkg.model import Row\n\n\ndef pick(field: str, row: Row) -> object:\n"
                "    return operator.attrgetter(field)(row)\n"
            ),
        }
        got = self.refusals(sources, ("pkg.model", "Row.total", "sum_all"))
        self.assertEqual(
            got,
            ["py[0]: pkg.model:Row.total (total or sum_all) may be reached by a non-literal lookup at pkg/use.py:7"],
        )

    def test_methodcaller_non_literal_refuses_member_rename(self) -> None:
        sources = {
            "pkg/model.py": self.ROW,
            "pkg/use.py": (
                "from operator import methodcaller\n\nfrom pkg.model import Row\n\n\n"
                "def call(field: str, row: Row) -> object:\n    return methodcaller(field)(row)\n"
            ),
        }
        got = self.refusals(sources, ("pkg.model", "Row.total", "sum_all"))
        self.assertEqual(
            got,
            ["py[0]: pkg.model:Row.total (total or sum_all) may be reached by a non-literal lookup at pkg/use.py:7"],
        )

    def test_setattr_non_literal_refuses_member_rename(self) -> None:
        sources = {
            "pkg/model.py": (
                "class Row:\n    def __init__(self) -> None:\n        self.total = 0\n\n"
                "    def assign(self, field: str) -> None:\n        setattr(self, field, 1)\n"
            )
        }
        got = self.refusals(sources, ("pkg.model", "Row.total", "tally"))
        self.assertEqual(
            got,
            ["py[0]: pkg.model:Row.total (total or tally) may be reached by a non-literal lookup at pkg/model.py:6"],
        )

    def test_delattr_non_literal_refuses_member_rename(self) -> None:
        sources = {
            "pkg/model.py": (
                "class Row:\n    def __init__(self) -> None:\n        self.total = 0\n\n"
                "    def drop(self, field: str) -> None:\n        delattr(self, field)\n"
            )
        }
        got = self.refusals(sources, ("pkg.model", "Row.total", "tally"))
        self.assertEqual(
            got,
            ["py[0]: pkg.model:Row.total (total or tally) may be reached by a non-literal lookup at pkg/model.py:6"],
        )

    def test_patch_multiple_double_star_refuses_member_rename(self) -> None:
        sources = {
            "pkg/model.py": self.ROW,
            "pkg/test_model.py": (
                "from unittest import mock\n\nfrom pkg.model import Row\n\n\n"
                "def patched(values: dict[str, object]) -> object:\n    return mock.patch.multiple(Row, **values)\n"
            ),
        }
        got = self.refusals(sources, ("pkg.model", "Row.total", "sum_all"))
        self.assertEqual(
            got,
            [
                "py[0]: pkg.model:Row.total (total or sum_all) may be reached by a non-literal lookup at "
                "pkg/test_model.py:7"
            ],
        )

    RUNNER = {
        "pkg/base.py": (
            'class Runner:\n    def dispatch(self, name: str) -> None:\n        getattr(self, "do_" + name)()\n'
        ),
        "pkg/child.py": (
            "from pkg.base import Runner\n\n\nclass Child(Runner):\n    def do_build(self) -> None:\n        pass\n\n"
            "    def helper(self) -> None:\n        pass\n"
        ),
    }

    def test_subclass_method_reached_by_base_getattr_is_refused(self) -> None:
        got = self.refusals(self.RUNNER, ("pkg.child", "Child.do_build", "do_compile"))
        self.assertEqual(
            got,
            [
                "py[0]: pkg.child:Child.do_build (do_build or do_compile) may be reached by a non-literal lookup at "
                "pkg/base.py:3"
            ],
        )

    def test_subclass_method_outside_getattr_pattern_is_equal(self) -> None:
        got = self.refusals(self.RUNNER, ("pkg.child", "Child.helper", "assist"))
        self.assertEqual(got, [])

    def test_member_of_class_reached_by_computed_name_is_refused(self) -> None:
        sources = {
            "pkg/model.py": self.ROW + "\n\ndef read(target: object, name: str) -> object:\n"
            "    return getattr(target, name)\n"
        }
        got = self.refusals(sources, ("pkg.model", "Row.total", "tally"))
        self.assertEqual(
            got,
            ["py[0]: pkg.model:Row.total (total or tally) may be reached by a non-literal lookup at pkg/model.py:7"],
        )

    def test_module_function_beside_computed_args_attribute_is_equal(self) -> None:
        sources = {
            "pkg/cli.py": (
                "import argparse\n\n\ndef build() -> None:\n    pass\n\n\nclass Job:\n    def start(self) -> None:\n"
                "        pass\n\n\ndef main() -> int:\n    parser = argparse.ArgumentParser()\n"
                '    parser.add_argument("--mode")\n    args = parser.parse_args()\n    for name in ("mode",):\n'
                "        print(getattr(args, name))\n    return 0\n"
            )
        }
        got = self.refusals(sources, ("pkg.cli", "build", "assemble"), ("pkg.cli", "Job.start", "begin"))
        self.assertEqual(got, [])

    # A top-level name looked up on its module.

    def test_module_name_with_non_literal_patch_object_is_refused(self) -> None:
        sources = {
            "pkg/work.py": WORK,
            "pkg/test_work.py": (
                "from unittest import mock\n\nfrom pkg import work\n\n\ndef patched(name: str) -> object:\n"
                "    return mock.patch.object(work, name)\n"
            ),
        }
        got = self.refusals(sources, ("pkg.work", "run_row", "run_entry"))
        self.assertEqual(got, ["py[0]: pkg.work:run_row may be looked up on its module at pkg/test_work.py:7"])

    def test_module_name_with_non_literal_getattr_on_module_is_refused(self) -> None:
        sources = {
            "pkg/work.py": WORK,
            "pkg/test_work.py": (
                'import pkg.work as work\n\n\ndef has(name: str) -> bool:\n    return hasattr(work, "run_" + name)\n'
            ),
        }
        got = self.refusals(sources, ("pkg.work", "run_row", "run_entry"))
        self.assertEqual(got, ["py[0]: pkg.work:run_row may be looked up on its module at pkg/test_work.py:5"])

    def test_module_name_whose_new_spelling_alone_matches_getattr_pattern_is_refused(self) -> None:
        sources = {
            "pkg/work.py": WORK,
            "pkg/test_work.py": (
                'import pkg.work as work\n\n\ndef has(name: str) -> bool:\n    return hasattr(work, f"step_{name}")\n'
            ),
        }
        got = self.refusals(sources, ("pkg.work", "check_row", "step_check"))
        self.assertEqual(got, ["py[0]: pkg.work:check_row may be looked up on its module at pkg/test_work.py:5"])

    def test_module_name_with_literal_patch_object_listed_is_equal(self) -> None:
        sources = {
            "pkg/work.py": WORK,
            "pkg/test_work.py": (
                "from unittest import mock\n\nfrom pkg import work\n\n\ndef patched() -> object:\n"
                '    return mock.patch.object(work, "run_row")\n'
            ),
        }
        literal = {"file": "pkg/test_work.py", "line": 7, "from": "run_row", "to": "run_entry"}
        got = self.refusals(sources, ("pkg.work", "run_row", "run_entry"), literals=(literal,))
        self.assertEqual(got, [])

    def test_module_name_outside_getattr_pattern_is_equal(self) -> None:
        sources = {
            "pkg/work.py": WORK,
            "pkg/test_work.py": (
                'import pkg.work as work\n\n\ndef has(name: str) -> bool:\n    return hasattr(work, "run_" + name)\n'
            ),
        }
        got = self.refusals(sources, ("pkg.work", "check_row", "verify_row"))
        self.assertEqual(got, [])

    # Hooks and dunders.

    def test_renamed_hook_is_refused(self) -> None:
        sources = {
            "pkg/test_tool.py": (
                "import unittest\n\n\nclass ToolTest(unittest.TestCase):\n    def setUp(self) -> None:\n"
                "        self.ready = True\n\n    def test_ready(self) -> None:\n"
                "        self.assertTrue(self.ready)\n\n\n"
                "class Row:\n    def __repr__(self) -> str:\n        return 'Row'\n\n    def show(self) -> str:\n"
                "        return 'row'\n"
            )
        }
        got = self.refusals(
            sources,
            ("pkg.test_tool", "ToolTest.setUp", "prepare"),
            ("pkg.test_tool", "Row.__repr__", "describe"),
            ("pkg.test_tool", "Row.show", "__str__"),
            ("pkg.test_tool", "ToolTest.test_ready", "test_is_ready"),
        )
        self.assertEqual(
            got,
            [
                "py[0]: pkg.test_tool:ToolTest.setUp overrides unittest.case.TestCase.setUp",
                "py[1]: pkg.test_tool:Row.__repr__ overrides object.__repr__",
                "py[2]: pkg.test_tool:Row.show overrides object.__str__",
            ],
        )

    # argparse.

    def test_argparse_dest_rename_is_refused(self) -> None:
        sources = {
            "pkg/cli.py": (
                "import argparse\n\n\nclass Options:\n    def __init__(self) -> None:\n        self.dry_run = False\n"
                "        self.label = ''\n\n\ndef main() -> Options:\n    parser = argparse.ArgumentParser()\n"
                '    parser.add_argument("--dry-run", action="store_true")\n'
                '    parser.add_argument("--out", dest="target")\n    options = Options()\n'
                "    options.dry_run = parser.parse_args().dry_run\n    return options\n"
            )
        }
        got = self.refusals(
            sources,
            ("pkg.cli", "Options.dry_run", "rehearse"),
            ("pkg.cli", "Options.label", "target"),
            ("pkg.cli", "main", "entry"),
        )
        self.assertEqual(
            got,
            [
                'py[0]: pkg.cli:Options.dry_run: "dry_run" is an argparse dest; a CLI change is not a rename',
                'py[1]: pkg.cli:Options.label: "target" is an argparse dest; a CLI change is not a rename',
            ],
        )

    # Refused outright.

    def test_star_import_is_refused(self) -> None:
        sources = {
            "pkg/work.py": WORK,
            "pkg/use.py": "from pkg.work import *\n\n\ndef go() -> int:\n    return run_row()\n",
        }
        got = self.refusals(sources, ("pkg.work", "run_row", "run_entry"))
        self.assertEqual(got, ["py[0]: pkg.work:run_row: pkg.use has a star import at pkg/use.py:1"])

    def test_relative_import_is_refused(self) -> None:
        sources = {
            "pkg/__init__.py": "",
            "pkg/work.py": WORK,
            "pkg/use.py": "from .work import run_row\n\n\ndef go() -> int:\n    return run_row()\n",
        }
        got = self.refusals(sources, ("pkg.work", "run_row", "run_entry"))
        self.assertEqual(got, ["py[0]: pkg.work:run_row: pkg.use has a relative import at pkg/use.py:1"])

    def test_module_getattr_is_refused(self) -> None:
        sources = {"pkg/work.py": WORK + "\n\ndef __getattr__(name: str) -> object:\n    raise AttributeError(name)\n"}
        got = self.refusals(sources, ("pkg.work", "run_row", "run_entry"))
        self.assertEqual(got, ["py[0]: pkg.work:run_row: pkg.work has a module __getattr__ at pkg/work.py:9"])


if __name__ == "__main__":
    unittest.main()
