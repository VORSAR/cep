"""The Python proof's compare: a .py literals entry is applied to the before side before the canonical compare, and a
renamed member's keyword is rewritten only in a call to dataclasses.replace or to an attribute ._replace. Expected
verdicts are written by hand from the rule's text."""

import dataclasses
import unittest

from gate.bench import rename_map, rename_pairing
from gate.bench.renamecheck import Verdict
from gate.bench.tests.support import compare_changed, rename_map_of

if __name__ == "__main__":
    unittest.main()


GEN = "pkg/gen.py"
GEN_SHAPE = (
    "def {helper}(state):\n"
    "    return state\n"
    "\n"
    "\n"
    "def {until}[T]({state}: str, make: T) -> T:\n"
    "    {kept} = {helper}({state})\n"
    "    return make if {kept} else make\n"
    "\n"
    "\n"
    "class {box}[T]:\n"
    "    def {get}(self, v: T) -> T:\n"
    "        held = v\n"
    "        return held\n"
    "\n"
    "\n"
    "def use():\n"
    "    return {until_use}('s', 1), {box_use}().{get_use}(2)\n"
)
GEN_NAMES = {"helper": "named", "until": "until", "state": "state", "kept": "kept", "box": "Box", "get": "zq_peek"}


def _gen(**names: str) -> str:
    """The generic module with names spelled as given (the rest as GEN_NAMES); a use in use() follows its def unless
    named <field>_use."""
    spelled = GEN_NAMES | {k: v for k, v in names.items() if not k.endswith("_use")}
    uses = {f"{k}_use": names.get(f"{k}_use", spelled[k]) for k in ("until", "box", "get")}
    return GEN_SHAPE.format(**spelled, **uses)


class GenericScopeTest(unittest.TestCase):
    """A PEP 695 generic def or class sits inside a type-parameter scope; every lookup descends through it, so a
    module holding one is compared (never an internal error), and its type parameters bind names under the scope
    rules."""

    def _verdict(self, entry: tuple[str, str], after: str) -> Verdict:
        return compare_changed({GEN: _gen()}, {GEN: after}, rename_map_of((("pkg.gen", *entry),)))

    def test_other_function_renamed_beside_generics_is_equal(self) -> None:
        verdict = self._verdict(("named", "require_named"), _gen(helper="require_named"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_generic_function_renamed_is_equal(self) -> None:
        verdict = self._verdict(("until", "wait_until"), _gen(until="wait_until"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_generic_function_use_left_differs(self) -> None:
        verdict = self._verdict(("until", "wait_until"), _gen(until="wait_until", until_use="until"))
        self.assertEqual(verdict.refused, ())
        self.assertNotEqual(verdict.differ, ())

    def test_generic_class_renamed_is_equal(self) -> None:
        verdict = self._verdict(("Box", "Crate"), _gen(box="Crate"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_generic_class_use_left_differs(self) -> None:
        verdict = self._verdict(("Box", "Crate"), _gen(box="Crate", box_use="Box"))
        self.assertEqual(verdict.refused, ())
        self.assertNotEqual(verdict.differ, ())

    def test_generic_class_method_renamed_is_equal(self) -> None:
        verdict = self._verdict(("Box.zq_peek", "zq_fetch"), _gen(get="zq_fetch"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_generic_class_method_use_left_differs(self) -> None:
        verdict = self._verdict(("Box.zq_peek", "zq_fetch"), _gen(get="zq_fetch", get_use="zq_peek"))
        self.assertEqual(verdict.refused, ())
        self.assertNotEqual(verdict.differ, ())

    def test_generic_function_parameter_renamed_is_equal(self) -> None:
        verdict = self._verdict(("until#state", "label"), _gen(state="label"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_generic_function_parameter_use_left_differs(self) -> None:
        after = _gen(state="label").replace("named(label)", "named(state)")
        verdict = self._verdict(("until#state", "label"), after)
        self.assertEqual(verdict.refused, ())
        self.assertNotEqual(verdict.differ, ())

    def test_generic_function_local_renamed_is_equal(self) -> None:
        verdict = self._verdict(("until#kept", "found"), _gen(kept="found"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_generic_function_local_use_left_differs(self) -> None:
        after = _gen(kept="found").replace("if found", "if kept")
        verdict = self._verdict(("until#kept", "found"), after)
        self.assertEqual(verdict.refused, ())
        self.assertNotEqual(verdict.differ, ())

    def test_parameter_renamed_to_its_functions_type_parameter_is_refused(self) -> None:
        verdict = self._verdict(("until#state", "T"), _gen(state="T"))
        self.assertTrue(any(r.startswith('py[0]: "T" is declared at pkg/gen.py:5 ') for r in verdict.refused), verdict)

    def test_method_local_renamed_to_its_classs_type_parameter_is_refused(self) -> None:
        after = _gen().replace("held", "T")
        verdict = self._verdict(("Box.zq_peek#held", "T"), after)
        self.assertTrue(any(r.startswith('py[0]: "T" is declared at pkg/gen.py:10 ') for r in verdict.refused), verdict)

    def test_module_function_renamed_to_a_type_parameter_it_is_used_under_is_refused(self) -> None:
        # both generics' type parameters sit in scopes inside the module function's scope; either refusal is the rule
        verdict = self._verdict(("named", "T"), _gen(helper="T"))
        inside = ('py[0]: "T" is declared at pkg/gen.py:{} in a scope inside pkg.gen:named',)
        self.assertEqual(len(verdict.refused), 1, verdict)
        self.assertIn(verdict.refused[0], (inside[0].format(5), inside[0].format(10)))


class GoFileMovePairsTest(unittest.TestCase):
    """The token rule's pairs for a Go file move match the Go reference (tokenrule.go addFileMoveElements): a .go → .go
    move pairs its differing path elements without the extension, as a .py move pairs its dotted parts; the shared
    others/ rules run one map through both proofs' rule functions."""

    def test_go_file_move_pairs_its_base_name(self) -> None:
        moves = (rename_map.PathMove("p/z.go", "p/b.go"), rename_map.PathMove("q/x.py", "q/y.py"))
        rmap = dataclasses.replace(
            rename_map.load_map("TG-1.json", b'{"schema":1,"commit":"c","files":[{"from":"p/z.go","to":"p/b.go"}]}'),
            files=moves,
        )
        self.assertEqual(rename_pairing.rename_pairs(rmap), {"z": ["b"], "x": ["y"]})

    def test_move_to_another_extension_pairs_nothing(self) -> None:
        rmap = dataclasses.replace(
            rename_map.load_map("TG-1.json", b'{"schema":1,"commit":"c","files":[{"from":"p/z.go","to":"p/b.go"}]}'),
            files=(rename_map.PathMove("p/z.go", "p/b.txt"),),
        )
        self.assertEqual(rename_pairing.rename_pairs(rmap), {})


SCOPE = "pkg/scope.py"
SCOPE_SHAPE = (
    "class KM:\n"
    "    pass\n"
    "\n"
    "\n"
    "class KC:\n"
    "    pass\n"
    "\n"
    "\n"
    "{k} = KM\n"
    "T = KM\n"
    "\n"
    "\n"
    "class Outer:\n"
    "    k = KC\n"
    "\n"
    "    class Inner[S]({base}):\n"
    "        pass\n"
    "\n"
    "    def method[S = {default}](self, a: {note}) -> S:\n"
    "        return a\n"
    "\n"
    "    type Pair[S: {bound}] = list[{alias}]\n"
    "\n"
    "\n"
    "def free[S: {free_bound}](a: S) -> S:\n"
    "    return a\n"
)
SCOPE_NAMES = {"k": "k", "base": "k", "default": "k", "note": "k", "bound": "k", "alias": "T", "free_bound": "k"}


def _scope(**names: str) -> str:
    return SCOPE_SHAPE.format(**(SCOPE_NAMES | names))


class AnnotationScopeTest(unittest.TestCase):
    """An annotation scope (an annotation, a type alias's value, a type parameter's bound, constraints or default, a
    generic class's bases) reads its own type parameters, then the namespace of the class it is written in, then the
    enclosing functions, then the module (PEP 695, checked against python3.15). The module's k is renamed to kind;
    each Outer use names Outer.k (KC) and keeps its spelling, free's bound names the module's k and follows it."""

    RENAME = (("pkg.scope", "k", "kind"),)

    def _verdict(self, after: str) -> Verdict:
        return compare_changed({SCOPE: _scope()}, {SCOPE: after}, rename_map_of(self.RENAME))

    def test_class_uses_kept_and_module_bound_renamed_is_equal(self) -> None:
        verdict = self._verdict(_scope(k="kind", free_bound="kind"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_module_bound_left_differs(self) -> None:
        verdict = self._verdict(_scope(k="kind"))
        self.assertEqual(verdict.refused, ())
        self.assertEqual(verdict.differ, ("pkg.scope: free differs",))

    def test_a_class_use_renamed_to_the_module_name_differs(self) -> None:
        for field, owner in (("base", "Outer"), ("default", "Outer"), ("note", "Outer"), ("bound", "Outer")):
            with self.subTest(field=field):
                verdict = self._verdict(_scope(k="kind", free_bound="kind", **{field: "kind"}))
                self.assertEqual(verdict.refused, ())
                self.assertEqual(verdict.differ, (f"pkg.scope: {owner} differs",))

    def test_the_generic_base_and_method_annotation_renamed_to_the_module_name_differ(self) -> None:
        # The generic base and the method annotation inside Outer read the class's k (KC); renamed to kind they would
        # read the module's renamed k (KM), so Outer differs
        verdict = self._verdict(_scope(k="kind", free_bound="kind", base="kind", note="kind"))
        self.assertEqual(verdict.refused, ())
        self.assertEqual(verdict.differ, ("pkg.scope: Outer differs",))

    def test_a_class_type_alias_s_type_parameter_is_not_the_module_name(self) -> None:
        before = "T = 1\n\n\nclass Box:\n    type Pair[T] = list[T]\n"
        rmap = rename_map_of((("pkg.scope", "T", "U"),))
        kept = before.replace("T = 1", "U = 1")
        verdict = compare_changed({SCOPE: before}, {SCOPE: kept}, rmap)
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))
        verdict = compare_changed({SCOPE: before}, {SCOPE: kept.replace("list[T]", "list[U]")}, rmap)
        self.assertEqual(verdict.refused, ())
        self.assertEqual(verdict.differ, ("pkg.scope: Box differs",))


FORMS = (
    ("a lambda", "(lambda v: v)(1)"),
    ("a generator expression", "next(v for v in (1,))"),
    ("a list comprehension", "[v for v in (1,)][0]"),
    ("a set comprehension", "{v for v in (1,)}.pop()"),
    ("a dict comprehension", "{v: v for v in (1,)}[1]"),
)
PLACES = (
    ("an argument annotation", "def f(a: {e}):\n    return a\n", 5),
    ("a return annotation", "def f() -> {e}:\n    return 1\n", 5),
    ("a variable annotation", "x: {e} = 1\n", 5),
    ("a type alias's value", "type A = list[{e}]\n", 5),
    ("a type parameter's bound", "def f[S: {e}](a: S) -> S:\n    return a\n", 5),
    ("a type parameter's default", "class C[S = {e}]:\n    pass\n", 5),
)

LAMBDA_REFUSAL = f"py: a lambda in an annotation scope at {SCOPE}:{{line}}; the proof does not resolve its names"


class AnnotationScopeFormTest(unittest.TestCase):
    """A lambda, generator expression or comprehension in an annotation scope reads names under rules of its own (its
    body does not see the class namespace the scope sees; a lambda's parameters are no ast.Name): a py map over a tree
    holding one is refused, naming the place: never an internal error, and never a body name in one following a module
    rename."""

    def test_every_form_in_every_place_is_refused(self) -> None:
        for form, expression in FORMS:
            for place, shape, line in PLACES:
                with self.subTest(form=form, place=place):
                    text = "def zq_old():\n    return 1\n\n\n" + shape.format(e=expression)
                    renamed = text.replace("zq_old", "zq_new")
                    verdict = compare_changed(
                        {SCOPE: text}, {SCOPE: renamed}, rename_map_of((("pkg.scope", "zq_old", "zq_new"),))
                    )
                    self.assertEqual(
                        verdict.refused,
                        (f"py: {form} in an annotation scope at {SCOPE}:{line}; the proof does not resolve its names",),
                    )

    def test_a_lambda_body_name_following_a_module_rename_is_refused(self) -> None:
        before = "x = 1\n\n\ndef f(a: (lambda x: x)(1)):\n    return a\n"
        after = "y = 1\n\n\ndef f(a: (lambda x: y)(1)):\n    return a\n"
        verdict = compare_changed({SCOPE: before}, {SCOPE: after}, rename_map_of((("pkg.scope", "x", "y"),)))
        self.assertEqual(verdict.refused, (LAMBDA_REFUSAL.format(line=4),))

    def test_a_lambda_outside_an_annotation_scope_is_compared(self) -> None:
        before = "def old():\n    return 1\n\n\ndef f(a=lambda: old()):\n    return a\n"
        verdict = compare_changed(
            {SCOPE: before}, {SCOPE: before.replace("old", "new")}, rename_map_of((("pkg.scope", "old", "new"),))
        )
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_a_lambda_in_a_generic_class_s_bases_is_refused(self) -> None:
        # before the rule an internal error (KeyError): the lambda's table sits in the type-parameter scope
        text = "def zq_old():\n    return 1\n\n\nclass C[S]((lambda: object)()):\n    pass\n"
        rmap = rename_map_of((("pkg.scope", "zq_old", "zq_new"),))
        verdict = compare_changed({SCOPE: text}, {SCOPE: text.replace("zq_old", "zq_new")}, rmap)
        self.assertEqual(verdict.refused, (LAMBDA_REFUSAL.format(line=5),))


class ClassComprehensionTest(unittest.TestCase):
    """A list, set or dict comprehension in a class body is inlined (PEP 709): the symbol table merges its names into
    the class's, yet outside its first iterable it does not see the class's names (checked against python3.15). A
    py map over a tree where that reading differs from the walk's is refused, naming the place: a name the class binds
    read there, or a lambda or generator expression there reading a name the comprehension binds."""

    RENAME = (("pkg.scope", "v", "w"),)

    def _verdict(self, before: str, after: str) -> Verdict:
        return compare_changed({SCOPE: before}, {SCOPE: after}, rename_map_of(self.RENAME))

    def test_a_class_name_read_inside_is_refused(self) -> None:
        before = "v = 1\n\n\nclass C:\n    v = 2\n    xs = [v for _ in range(1)]\n"
        refusal = (
            f'py: a comprehension in a class body at {SCOPE}:6 reads "v", a name its class binds, which it does not '
            "see; the proof does not resolve it"
        )
        for after in (before.replace("v = 1", "w = 1"), before.replace("v = 1", "w = 1").replace("[v for", "[w for")):
            with self.subTest(after=after):
                self.assertEqual(self._verdict(before, after).refused, (refusal,))

    def test_a_lambda_reading_the_comprehension_s_name_is_refused(self) -> None:
        before = "v = 0\n\n\nclass C:\n    ys = [(lambda: v)() for v in range(3)]\n"
        after = before.replace("v = 0", "w = 0").replace("lambda: v", "lambda: w")
        refusal = (
            f"py: a lambda in a comprehension in a class body at {SCOPE}:5 reads a name the comprehension binds; the "
            "proof does not resolve it"
        )
        self.assertEqual(self._verdict(before, after).refused, (refusal,))

    def test_a_class_name_read_by_a_nested_scope_s_first_part_is_refused(self) -> None:
        # A generator expression's first iterable and a lambda's defaults inside the
        # comprehension are evaluated in its scope, which does not see the class (python3.15: C.Y == [[1, 2]])
        for line, expression in (
            ("list(i for i in v)", "[list(i for i in v) for _ in range(1)]"),
            ("(lambda a=v: a)()", "[(lambda a=v: a)() for _ in range(1)]"),
            ("(lambda *, a=v: a)()", "[(lambda *, a=v: a)() for _ in range(1)]"),
        ):
            with self.subTest(line=line):
                before = f"v = [1, 2]\n\n\nclass C:\n    v = [9]\n    Y = {expression}\n"
                refusal = (
                    f'py: a comprehension in a class body at {SCOPE}:6 reads "v", a name its class binds, which it '
                    "does not see; the proof does not resolve it"
                )
                self.assertEqual(self._verdict(before, before.replace("v = [1, 2]", "w = [1, 2]")).refused, (refusal,))

    def test_the_first_iterable_and_the_comprehension_s_own_names_are_compared(self) -> None:
        before = (
            "v = 1\n\n\nclass C:\n    k = 2\n    xs = [u for u in [k]]\n    ys = [(lambda: v)() for _ in range(1)]\n"
            "    zs = [x for x in (y for y in [k])]\n    ws = [(lambda a=u: a)() for u in range(1)]\n"
            "    us = [list(i for i in u) for u in [[1]]]\n"
        )
        after = before.replace("v = 1", "w = 1").replace("lambda: v", "lambda: w")
        verdict = self._verdict(before, after)
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))
