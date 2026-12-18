"""The Python rename proof's strings: the token rule, case for case the Go reference's tests
(tools/astequal/tokenrule_test.go, same inputs and reasons), and its Python-only rows."""

import json
import unittest

from gate.bench import rename_map, rename_others, rename_pairing, rename_scopes, rename_strings, renamecheck

OLD_NEW = {"old": ["new"]}
DELAY = {"d": ["delay"]}

# (name, before, after, pairs, reason); reason "" means the pair is a rename. Written by hand from the token rule and
# copied from tokenrule_test.go, one Go test function per tuple.
RENAME_IS_OK = (
    ("one run renamed", "Old field", "New field", {"Old": ["New"]}, ""),
    ("two runs, the second renamed", "alpha beta", "alpha gamma", {"beta": ["gamma"]}, ""),
)
# The token rule: an edit whose runs are all equal renames nothing and is refused.
RENAMES_NOTHING = (
    ("identical strings, no map", "same text: %d {x}", "same text: %d {x}", {}, "renames nothing"),
    ("empty strings", "", "", {}, "renames nothing"),
    ("identical strings, a map", "Old field", "Old field", {"Old": ["New"]}, "renames nothing"),
    (
        "a space added after a slash in a path",
        "gate/runner/rows/lawdelta.py",
        "gate/runner/rows/ lawdelta.py",
        {"key": ["finding_key"]},
        "renames nothing",
    ),
    ("only spacing changed", "one two,\nthree", "one  two, three", {}, "renames nothing"),
    ("carriage return dropped", "a +\r\nb", "a+b", {}, "renames nothing"),
    ("spacing inside a directive", "%d", "% d", {}, "renames nothing"),
)
REWRAPPED_IS_OK = (
    ("rename and rewrap", "Old  field\tx", "New\nfield x", {"Old": ["New"]}, ""),
    ("two spaces to one", "x  old y", "x new y", OLD_NEW, ""),
    ("line break and tab to one space", "x\n\told y", "x new y", OLD_NEW, ""),
)
# The token rule: spacing may change in amount, never in presence (each case renames a run elsewhere). With identifier
# runs on both sides of the space, joining or splitting them changes the runs' number instead (RUNS_DIFFER_IN_NUMBER).
SPACING_PRESENCE_CHANGED = (
    ("a space removed", "old x, y", "new x,y", OLD_NEW, "text between runs differs"),
    ("a space added", "old x,y", "new x, y", OLD_NEW, "text between runs differs"),
    (
        "a space added after a slash in a path, beside a rename",
        "old rows/lawdelta.py",
        "new rows/ lawdelta.py",
        OLD_NEW,
        "text between runs differs",
    ),
    ("a line break removed", "old +\r\nx", "new +x", OLD_NEW, "text between runs differs"),
    ("a leading space added", "old", " new", OLD_NEW, "text between runs differs"),
    ("a trailing tab removed", "old\t", "new", OLD_NEW, "text between runs differs"),
)
RUNS_DIFFER_IN_NUMBER = (
    ("a run added", "a b", "a b c", {}, "runs differ in number"),
    ("two runs joined", "a b", "ab", {"a": ["ab"]}, "runs differ in number"),
)
TEXT_BETWEEN_DIFFERS = (
    ("punctuation changed", "a, old", "a; new", OLD_NEW, "text between runs differs"),
    ("leading text changed", "(old)", "[new]", OLD_NEW, "text between runs differs"),
    ("text changed beside a rename", "Old.f", "New:f", {"Old": ["New"]}, "text between runs differs"),
)
NOT_A_PAIR = (
    ("message reworded in more words", "not built yet", "not supported by this release", {}, "runs differ in number"),
    ("word swapped, empty map", "not built", "not supported", {}, "built → supported is not a pair of the map"),
    (
        "old run maps elsewhere",
        "not built",
        "not supported",
        {"built": ["made"]},
        "built → supported is not a pair of the map",
    ),
    (
        "pair in the other direction",
        "not built",
        "not supported",
        {"supported": ["built"]},
        "built → supported is not a pair of the map",
    ),
)
ESCAPE_RUN_REFUSED = (
    ("backslash in both", r"\n", r"\fired", {"n": ["fired"]}, "run after \\"),
    # A space after the backslash on one side only changes spacing in presence.
    ("backslash only after", r"\ n", r"\fired", {"n": ["fired"]}, "text between runs differs"),
    ("backslash only before", r"\n", r"\ fired", {"n": ["fired"]}, "text between runs differs"),
)
FORMAT_VERB_RUN_REFUSED = (
    ("verb d", "%d", "%delay", DELAY, "run inside a format directive %d"),
    ("directive only after", "{x!zed}", "{x!s}", {"zed": ["s"]}, "run inside a format directive {x!s}"),
)
ARG_INDEX_VERB_RUN_REFUSED = (("index then verb", "%[1]d", "%[1]delay", DELAY, "run inside a format directive %[1]d"),)
PRECISION_VERB_RUN_REFUSED = (("star precision", "%.*d", "%.*delay", DELAY, "run inside a format directive %.*d"),)
PERCENT_MAPPING_TYPE_RUN_REFUSED = (
    ("conversion after key", "%(k)s", "%(k)step", {"s": ["step"]}, "run inside a format directive %(k)s"),
)
RUN_OUTSIDE_DIRECTIVE_IS_OK = (("run after a verb and a space", "%d items", "%d entries", {"items": ["entries"]}, ""),)
PERCENT_MAPPING_KEY_IS_OK = (
    ("key renamed", "%(old)s", "%(new)s", OLD_NEW, ""),
    ("key renamed with flags", "%(old)-5.2f", "%(new)-5.2f", OLD_NEW, ""),
)
FORMAT_FIELD_NAME_IS_OK = (
    ("field name", "{old}", "{new}", OLD_NEW, ""),
    ("attribute in field name", "{0.old}", "{0.new}", OLD_NEW, ""),
    ("conversion and spec", "{old!r:>5}", "{new!r:>5}", OLD_NEW, ""),
    ("index in field name", "{a[old]}", "{a[new]}", OLD_NEW, ""),
)
FORMAT_SPEC_RUN_REFUSED = (
    ("spec", "{x:d}", "{x:delay}", DELAY, "run inside a format directive {x:d}"),
    ("nested spec", "{x:{w}d}", "{x:{w}delay}", DELAY, "run inside a format directive {x:{w}d}"),
    ("conversion", "{x!s}", "{x!step}", {"s": ["step"]}, "run inside a format directive {x!s}"),
)
DOUBLE_PERCENT_AND_BRACES = (
    ("%% captures nothing", "%%d", "%%delay", DELAY, ""),
    ("{{ }} capture nothing", "{{d}}", "{{delay}}", DELAY, ""),
    ("escaped braces around a spec shape", "{{x:d}}", "{{x:delay}}", DELAY, ""),
    ("directive after %%", "%%%d", "%%%delay", DELAY, "run inside a format directive %d"),
    ("field inside escaped braces", "{{{x:d}}}", "{{{x:delay}}}", DELAY, "run inside a format directive {x:d}"),
)


def _refused(name: str, directive: str) -> tuple[str, str, str, dict[str, list[str]], str]:
    """The run d renamed to delay where a grammar makes it the directive's verb or conversion."""
    return (name, directive, directive + "elay", DELAY, "run inside a format directive " + directive)


DIRECTIVE_GRAMMARS = (
    _refused("go flags", "%+-# 0d"),
    _refused("go width", "%5d"),
    _refused("go star width", "%*d"),
    _refused("go indexed star width", "%[2]*d"),
    _refused("go precision", "%.5d"),
    _refused("go indexed star precision", "%.[2]*d"),
    _refused("go index after precision", "%5.2[3]d"),
    _refused("go bad index", "%[x]d"),
    _refused("go unclosed index", "%[d"),
    ("python length", "%-5.3ld", "%-5.3ldelay", {"ld": ["ldelay"]}, "run inside a format directive %-5.3l"),
    _refused("python star width", "% *d"),
    _refused("python nested key", "%(a(b)c)d"),
    ("go verb is not a python conversion", "%v d", "%v delay", DELAY, ""),
    ("python key unclosed", "%(old", "%(new", OLD_NEW, ""),
    ("go directive at the end", "x %", "y %", {"x": ["y"]}, ""),
    ("format field unclosed", "{old", "{new", OLD_NEW, ""),
    ("format brace in field name", "{a{d", "{a{delay", DELAY, ""),
    ("format index unclosed", "{a[d", "{a[delay", DELAY, ""),
    ("format conversion unclosed", "{a!d", "{a!delay", DELAY, ""),
    ("format spec unclosed", "{a:d", "{a:delay", DELAY, ""),
    ("single closing brace", "}d", "}delay", DELAY, ""),
)
# Inside a directive spacing stays exact: each case renames a run elsewhere and changes only the amount or kind
# of spacing, which the text between runs (spacing collapsed) lets through.
SPACING_INSIDE_DIRECTIVE_REFUSED = (
    ("go space flag doubled", "Old % d", "New %  d", {"Old": ["New"]}, "text inside a format directive differs % d"),
    ("go space flag to a tab", "Old % d", "New %\td", {"Old": ["New"]}, "text inside a format directive differs % d"),
    (
        "format spec fill",
        "Old {x: >5}",
        "New {x:  >5}",
        {"Old": ["New"]},
        "text inside a format directive differs {x: >5}",
    ),
    ("python key spacing", "%( old )s", "%(  new )s", OLD_NEW, "text inside a format directive differs %( old )s"),
    (
        "directive only after",
        "Old {x!  :>5}",
        "New {x! :>5}",
        {"Old": ["New"]},
        "text inside a format directive differs {x! :>5}",
    ),
)
SPACING_OUTSIDE_DIRECTIVE_IS_OK = (
    ("before a verb", "old  %d", "new %d", OLD_NEW, ""),
    ("after a verb", "%d  old", "%d\nnew", OLD_NEW, ""),
    ("after a field", "{x}  old", "{x} new", OLD_NEW, ""),
)
TWO_TARGETS = {"name": ["label", "title"]}
PAIRS_HOLD_TWO_TARGETS = (
    ("first target", "row name", "row label", TWO_TARGETS, ""),
    ("second target", "row name", "row title", TWO_TARGETS, ""),
    ("neither target", "row name", "row caption", TWO_TARGETS, "name → caption is not a pair of the map"),
)


class TokenRuleTest(unittest.TestCase):
    """tokenrule_test.go, case for case."""

    def _assert_cases(self, cases: tuple[tuple[str, str, str, dict[str, list[str]], str], ...]) -> None:
        for name, before, after, pairs, reason in cases:
            with self.subTest(name):
                self.assertEqual(rename_pairing.token_rule(before, after, pairs), (reason, reason == ""))

    def test_rename_is_ok(self) -> None:
        self._assert_cases(RENAME_IS_OK)

    def test_renames_nothing_is_refused(self) -> None:
        self._assert_cases(RENAMES_NOTHING)

    def test_rewrapped_is_ok(self) -> None:
        self._assert_cases(REWRAPPED_IS_OK)

    def test_spacing_presence_changed_is_refused(self) -> None:
        self._assert_cases(SPACING_PRESENCE_CHANGED)

    def test_runs_differ_in_number(self) -> None:
        self._assert_cases(RUNS_DIFFER_IN_NUMBER)

    def test_text_between_differs(self) -> None:
        self._assert_cases(TEXT_BETWEEN_DIFFERS)

    def test_not_a_pair(self) -> None:
        self._assert_cases(NOT_A_PAIR)

    def test_escape_run_refused(self) -> None:
        self._assert_cases(ESCAPE_RUN_REFUSED)

    def test_format_verb_run_refused(self) -> None:
        self._assert_cases(FORMAT_VERB_RUN_REFUSED)

    def test_arg_index_verb_run_refused(self) -> None:
        self._assert_cases(ARG_INDEX_VERB_RUN_REFUSED)

    def test_precision_verb_run_refused(self) -> None:
        self._assert_cases(PRECISION_VERB_RUN_REFUSED)

    def test_percent_mapping_type_run_refused(self) -> None:
        self._assert_cases(PERCENT_MAPPING_TYPE_RUN_REFUSED)

    def test_run_outside_directive_is_ok(self) -> None:
        self._assert_cases(RUN_OUTSIDE_DIRECTIVE_IS_OK)

    def test_percent_mapping_key_is_ok(self) -> None:
        self._assert_cases(PERCENT_MAPPING_KEY_IS_OK)

    def test_format_field_name_is_ok(self) -> None:
        self._assert_cases(FORMAT_FIELD_NAME_IS_OK)

    def test_format_spec_run_refused(self) -> None:
        self._assert_cases(FORMAT_SPEC_RUN_REFUSED)

    def test_double_percent_and_braces(self) -> None:
        self._assert_cases(DOUBLE_PERCENT_AND_BRACES)

    def test_directive_grammars(self) -> None:
        self._assert_cases(DIRECTIVE_GRAMMARS)

    def test_spacing_inside_directive_refused(self) -> None:
        self._assert_cases(SPACING_INSIDE_DIRECTIVE_REFUSED)

    def test_spacing_outside_directive_is_ok(self) -> None:
        self._assert_cases(SPACING_OUTSIDE_DIRECTIVE_IS_OK)

    def test_pairs_hold_two_targets_for_one_old_spelling(self) -> None:
        self._assert_cases(PAIRS_HOLD_TWO_TARGETS)


class TokenRuleNoteRowsTest(unittest.TestCase):
    """The token rule's Python rows, each refusal with its green twin."""

    def _assert_rule(self, before: str, after: str, pairs: dict[str, list[str]], reason: str) -> None:
        self.assertEqual(rename_pairing.token_rule(before, after, pairs), (reason, reason == ""))

    def test_literal_percent_mapping_type_run_is_refused(self) -> None:
        self._assert_rule("%(k)s", "%(k)step", {"s": ["step"]}, "run inside a format directive %(k)s")

    def test_format_spec_run_is_refused(self) -> None:
        self._assert_rule("{when:d}", "{when:delay}", DELAY, "run inside a format directive {when:d}")

    def test_literal_percent_mapping_key_rename_is_equal(self) -> None:
        self._assert_rule("%(old)s left", "%(new)s left", OLD_NEW, "")

    def test_format_field_name_rename_is_equal(self) -> None:
        self._assert_rule("{0.old} left", "{0.new} left", OLD_NEW, "")

    def test_listed_literal_not_a_rename_is_refused(self) -> None:
        self._assert_rule("not built yet", "not supported yet", {}, "built → supported is not a pair of the map")

    def test_literal_escape_run_is_refused(self) -> None:
        self._assert_rule(r"tab\n", r"tab\fired", {"n": ["fired"]}, "run after \\")

    def test_literal_percent_verb_run_is_refused(self) -> None:
        self._assert_rule("took %d", "took %delay", DELAY, "run inside a format directive %d")

    def test_format_field_run_is_refused(self) -> None:
        self._assert_rule("{x!s}", "{x!step}", {"s": ["step"]}, "run inside a format directive {x!s}")

    def test_listed_literal_rename_is_equal(self) -> None:
        self._assert_rule("old: %d", "new: %d", OLD_NEW, "")


WORK_BEFORE = "def run_row() -> int:\n    return 0\n"
WORK_AFTER = "def start_row() -> int:\n    return 0\n"
RUN_ROW = ("pkg.work", "run_row", "start_row")
LOOKUP_KEPT = "a kept string there could name the renamed object"
MOCK_PATCH_TEST = (
    'from unittest import mock\n\n\ndef test() -> None:\n    with mock.patch("pkg.work.run_row"):\n        pass\n'
)


def _strings_map(
    entries: tuple[tuple[str, str, str], ...], literals: tuple[object, ...], kept: tuple[object, ...]
) -> bytes:
    top: dict[str, object] = {"schema": 1, "commit": "refactor: names"}
    top["py"] = [{"module": m, "object": o, "to": t} for m, o, t in entries]
    if literals:
        top["literals"] = list(literals)
    if kept:
        top["kept"] = list(kept)
    return json.dumps(top).encode()


def _spelled(old: str, at: str) -> str:
    return f'py[0]: pkg.work:{old}: "{old}" is spelled in a string at {at}; list it in literals or kept'


class StringRefusalsTest(unittest.TestCase):
    """The string refusals and the literals and kept lists, each refusal with its green twin. Expected messages are
    written by hand from the rule's text."""

    def refusals(
        self,
        before: dict[str, str],
        after: dict[str, str],
        *entries: tuple[str, str, str],
        literals: tuple[object, ...] = (),
        kept: tuple[object, ...] = (),
    ) -> list[str]:
        before_index = rename_scopes.index_modules(before)
        after_index = rename_scopes.index_modules(after)
        rmap = rename_map.load_map("test", _strings_map(entries, literals, kept))
        resolved, refused = rename_scopes.resolve_entries(before_index, rmap)
        self.assertEqual(refused, [])
        self.assertEqual(len(resolved), len(entries))
        return rename_strings.string_refusals(before_index, after_index, rmap, resolved, before, after)

    # A mock.patch target, searched in every module by its dotted spelling.

    def test_mock_patch_string_left_behind_is_refused(self) -> None:
        test = MOCK_PATCH_TEST
        before = {"pkg/work.py": WORK_BEFORE, "pkg/tests/test_work.py": test}
        after = {"pkg/work.py": WORK_AFTER, "pkg/tests/test_work.py": test}
        got = self.refusals(before, after, RUN_ROW)
        self.assertEqual(got, [_spelled("run_row", "pkg/tests/test_work.py:5")])

    def test_mock_patch_string_listed_is_equal(self) -> None:
        test = MOCK_PATCH_TEST
        before = {"pkg/work.py": WORK_BEFORE, "pkg/tests/test_work.py": test}
        after = {"pkg/work.py": WORK_AFTER, "pkg/tests/test_work.py": test.replace("run_row", "start_row")}
        literal = {"file": "pkg/tests/test_work.py", "from": "pkg.work.run_row", "to": "pkg.work.start_row"}
        self.assertEqual(self.refusals(before, after, RUN_ROW, literals=(literal,)), [])

    # A literal getattr name in a module that refers to the object.

    def test_getattr_with_old_name_unlisted_is_refused(self) -> None:
        use = 'from pkg import work\n\n\ndef call() -> int:\n    return work.{0}() + getattr(work, "run_row")()\n'
        before = {"pkg/work.py": WORK_BEFORE, "pkg/use.py": use.format("run_row")}
        after = {"pkg/work.py": WORK_AFTER, "pkg/use.py": use.format("start_row")}
        self.assertEqual(self.refusals(before, after, RUN_ROW), [_spelled("run_row", "pkg/use.py:5")])

    def test_getattr_only_module_unlisted_is_refused(self) -> None:
        use = 'from pkg import work\n\n\ndef call() -> int:\n    return getattr(work, "run_row")()\n'
        before = {"pkg/work.py": WORK_BEFORE, "pkg/use.py": use}
        after = {"pkg/work.py": WORK_AFTER, "pkg/use.py": use}
        self.assertEqual(self.refusals(before, after, RUN_ROW), [_spelled("run_row", "pkg/use.py:5")])

    def test_getattr_only_module_listed_is_equal(self) -> None:
        use = 'from pkg import work\n\n\ndef call() -> int:\n    return getattr(work, "{0}")()\n'
        before = {"pkg/work.py": WORK_BEFORE, "pkg/use.py": use.format("run_row")}
        after = {"pkg/work.py": WORK_AFTER, "pkg/use.py": use.format("start_row")}
        literal = {"file": "pkg/use.py", "from": '"run_row"', "to": '"start_row"'}
        self.assertEqual(self.refusals(before, after, RUN_ROW, literals=(literal,)), [])

    def test_json_key_in_module_of_imported_class_unlisted_is_refused(self) -> None:
        work = "import dataclasses\n\n\n@dataclasses.dataclass\nclass Row:\n    {0}: int\n"
        test = "from pkg.work import Row\n\nKIND = Row\nSAMPLE = '{\"size\": 1}'\n"
        before = {"pkg/work.py": work.format("size"), "pkg/test_work.py": test}
        after = {"pkg/work.py": work.format("width"), "pkg/test_work.py": test}
        got = self.refusals(before, after, ("pkg.work", "Row.size", "width"))
        message = (
            'py[0]: pkg.work:Row.size: "size" is spelled in a string at pkg/test_work.py:4; list it in literals or kept'
        )
        self.assertEqual(got, [message])

    def test_json_key_in_module_of_imported_class_kept_is_equal(self) -> None:
        work = "import dataclasses\n\n\n@dataclasses.dataclass\nclass Row:\n    {0}: int\n"
        test = "from pkg.work import Row\n\nKIND = Row\nSAMPLE = '{\"size\": 1}'\n"
        before = {"pkg/work.py": work.format("size"), "pkg/test_work.py": test}
        after = {"pkg/work.py": work.format("width"), "pkg/test_work.py": test}
        kept = {"file": "pkg/test_work.py", "line": 4, "index": 0, "text": "'{\"size\": 1}'"}
        self.assertEqual(self.refusals(before, after, ("pkg.work", "Row.size", "width"), kept=(kept,)), [])

    def test_name_in_dunder_all_unlisted_is_refused(self) -> None:
        before = {"pkg/work.py": '__all__ = ["run_row"]\n\n\n' + WORK_BEFORE}
        after = {"pkg/work.py": '__all__ = ["run_row"]\n\n\n' + WORK_AFTER}
        self.assertEqual(self.refusals(before, after, RUN_ROW), [_spelled("run_row", "pkg/work.py:1")])

    def test_listed_string_is_equal(self) -> None:
        before = {"pkg/work.py": '__all__ = ["run_row"]\n\n\n' + WORK_BEFORE}
        after = {"pkg/work.py": '__all__ = ["start_row"]\n\n\n' + WORK_AFTER}
        literal = {"file": "pkg/work.py", "line": 1, "from": '"run_row"', "to": '"start_row"'}
        self.assertEqual(self.refusals(before, after, RUN_ROW, literals=(literal,)), [])

    def test_name_in_fstring_unlisted_is_refused(self) -> None:
        name = '\n\ndef name(n: int) -> str:\n    return f"{0} {{n}}"\n'
        before = {"pkg/work.py": WORK_BEFORE + name.format("run_row")}
        after = {"pkg/work.py": WORK_AFTER + name.format("run_row")}
        self.assertEqual(self.refusals(before, after, RUN_ROW), [_spelled("run_row", "pkg/work.py:6")])

    def test_name_in_fstring_listed_is_equal(self) -> None:
        name = '\n\ndef name(n: int) -> str:\n    return f"{0} {{n}}"\n'
        before = {"pkg/work.py": WORK_BEFORE + name.format("run_row")}
        after = {"pkg/work.py": WORK_AFTER + name.format("start_row")}
        literal = {"file": "pkg/work.py", "line": 6, "from": "run_row", "to": "start_row"}
        self.assertEqual(self.refusals(before, after, RUN_ROW, literals=(literal,)), [])

    def test_name_in_format_field_unlisted_is_refused(self) -> None:
        work = (
            "class Row:\n    def __init__(self) -> None:\n        self.{0} = 0\n\n\n"
            'def show(row: Row) -> str:\n    return "{{0.{1}}}".format(row)\n'
        )
        before = {"pkg/work.py": work.format("size", "size")}
        after = {"pkg/work.py": work.format("width", "size")}
        got = self.refusals(before, after, ("pkg.work", "Row.size", "width"))
        self.assertEqual(got, [_spelled("Row.size", "pkg/work.py:7").replace('"Row.size"', '"size"')])

    def test_name_in_format_field_listed_is_equal(self) -> None:
        work = (
            "class Row:\n    def __init__(self) -> None:\n        self.{0} = 0\n\n\n"
            'def show(row: Row) -> str:\n    return "{{0.{1}}}".format(row)\n'
        )
        before = {"pkg/work.py": work.format("size", "size")}
        after = {"pkg/work.py": work.format("width", "width")}
        literal = {"file": "pkg/work.py", "line": 7, "from": '"{0.size}"', "to": '"{0.width}"'}
        self.assertEqual(self.refusals(before, after, ("pkg.work", "Row.size", "width"), literals=(literal,)), [])

    # A JSON key equal to a dataclass field.

    def test_json_key_equal_to_field_unlisted_is_refused(self) -> None:
        work = (
            "import dataclasses\n\n\n@dataclasses.dataclass\nclass Row:\n    {0}: int\n\n\nSAMPLE = '{{\"{1}\": 1}}'\n"
        )
        before = {"pkg/work.py": work.format("size", "size")}
        after = {"pkg/work.py": work.format("width", "size")}
        got = self.refusals(before, after, ("pkg.work", "Row.size", "width"))
        self.assertEqual(
            got,
            ['py[0]: pkg.work:Row.size: "size" is spelled in a string at pkg/work.py:9; list it in literals or kept'],
        )

    def test_json_key_equal_to_field_listed_is_equal(self) -> None:
        work = (
            "import dataclasses\n\n\n@dataclasses.dataclass\nclass Row:\n    {0}: int\n\n\nSAMPLE = '{{\"{1}\": 1}}'\n"
        )
        before = {"pkg/work.py": work.format("size", "size")}
        after = {"pkg/work.py": work.format("width", "width")}
        literal = {"file": "pkg/work.py", "line": 9, "from": '"size"', "to": '"width"'}
        self.assertEqual(self.refusals(before, after, ("pkg.work", "Row.size", "width"), literals=(literal,)), [])

    def test_docstring_spelling_is_not_scanned(self) -> None:
        work = 'def {0}() -> int:\n    """run_row returns zero."""\n    return 0\n\n\nLABEL = "run_row"\n'
        before = {"pkg/work.py": work.format("run_row")}
        after = {"pkg/work.py": work.format("start_row")}
        # The string on line 6 is refused (the scan saw this file); the docstring on line 2 is not.
        self.assertEqual(self.refusals(before, after, RUN_ROW), [_spelled("run_row", "pkg/work.py:6")])

    # The fixed set's .py part: a driver under gate/proofs/drivers/ that names the module only as a string (its
    # file path or its dotted path, no import) is searched for the bare old spelling in its strings.

    def test_bare_name_left_in_driver_naming_the_module_is_refused(self) -> None:
        by_path = 'TARGET = "pkg/work.py"\nFUNCTION = "run_row"\n'
        by_module = 'TARGET = "pkg.work"\n\n\nFUNCTION = "run_row"\n'
        before = {
            "pkg/work.py": WORK_BEFORE,
            "gate/proofs/drivers/test_by_path.py": by_path,
            "gate/proofs/drivers/test_by_module.py": by_module,
        }
        after = {**before, "pkg/work.py": WORK_AFTER}
        got = self.refusals(before, after, RUN_ROW)
        want = [
            _spelled("run_row", "gate/proofs/drivers/test_by_module.py:4"),
            _spelled("run_row", "gate/proofs/drivers/test_by_path.py:2"),
        ]
        self.assertEqual(got, want)

    def test_bare_name_in_driver_naming_another_module_is_equal(self) -> None:
        driver = 'TARGET = "pkg/other.py"\nMODULE = "pkg.workshop"\nFUNCTION = "run_row"\n'
        before = {"pkg/work.py": WORK_BEFORE, "gate/proofs/drivers/test_other.py": driver}
        after = {**before, "pkg/work.py": WORK_AFTER}
        self.assertEqual(self.refusals(before, after, RUN_ROW), [])

    def test_bare_name_in_driver_outside_the_drivers_dir_is_equal(self) -> None:
        driver = 'TARGET = "pkg/work.py"\nFUNCTION = "run_row"\n'
        before = {"pkg/work.py": WORK_BEFORE, "gate/proofs/test_planted.py": driver}
        after = {**before, "pkg/work.py": WORK_AFTER}
        self.assertEqual(self.refusals(before, after, RUN_ROW), [])

    # Locating a literal.

    def test_repeated_literal_by_line_is_equal(self) -> None:
        work = '\n\nFIRST = "{0}"\nSECOND = "{0}"\n'
        before = {"pkg/work.py": WORK_BEFORE + work.format("run_row")}
        after = {"pkg/work.py": WORK_AFTER + work.format("start_row")}
        literals = (
            {"file": "pkg/work.py", "line": 5, "from": '"run_row"', "to": '"start_row"'},
            {"file": "pkg/work.py", "line": 6, "from": '"run_row"', "to": '"start_row"'},
        )
        self.assertEqual(self.refusals(before, after, RUN_ROW, literals=literals), [])

    def test_repeated_literal_without_line_is_refused(self) -> None:
        work = '\n\nFIRST = "{0}"\nSECOND = "{0}"\n'
        before = {"pkg/work.py": WORK_BEFORE + work.format("run_row")}
        after = {"pkg/work.py": WORK_AFTER + work.format("start_row")}
        literals = ({"file": "pkg/work.py", "from": '"run_row"', "to": '"start_row"'},)
        got = self.refusals(before, after, RUN_ROW, literals=literals)
        self.assertEqual(got, ['literals[0]: ""run_row"" occurs 2 times in pkg/work.py; give its line'])

    def test_literal_not_found_is_refused(self) -> None:
        before = {"pkg/work.py": WORK_BEFORE}
        after = {"pkg/work.py": WORK_AFTER}
        literals = ({"file": "pkg/work.py", "from": '"run_row"', "to": '"start_row"'},)
        got = self.refusals(before, after, RUN_ROW, literals=literals)
        self.assertEqual(got, ['literals[0]: ""run_row"" not found in pkg/work.py'])

    def test_literal_inside_fstring_field_is_refused(self) -> None:
        name = '\n\ndef name() -> str:\n    return f"x {{{0}()}}"\n'
        before = {"pkg/work.py": WORK_BEFORE + name.format("run_row")}
        after = {"pkg/work.py": WORK_AFTER + name.format("start_row")}
        literal = {"file": "pkg/work.py", "line": 6, "from": "run_row()", "to": "start_row()"}
        got = self.refusals(before, after, RUN_ROW, literals=(literal,))
        self.assertEqual(got, ['literals[0]: "run_row()" at pkg/work.py:6 is not inside one string literal'])

    # The kept list.

    def test_kept_string_is_equal(self) -> None:
        before = {"pkg/work.py": WORK_BEFORE + '\n\nLABEL = "run_row"\n'}
        after = {"pkg/work.py": WORK_AFTER + '\n\nLABEL = "run_row"\n'}
        kept = {"file": "pkg/work.py", "line": 5, "index": 0, "text": '"run_row"'}
        self.assertEqual(self.refusals(before, after, RUN_ROW, kept=(kept,)), [])

    def test_kept_string_holding_no_old_spelling_is_refused(self) -> None:
        """The twin of test_kept_string_is_equal: an entry naming a string that spells no old name names no
        occurrence of one, and a stale entry must not pass silently (scankept.go's unmatchedKeptRefusals)."""
        before = {"pkg/work.py": WORK_BEFORE + '\n\nLABEL = "other_row"\n'}
        after = {"pkg/work.py": WORK_AFTER + '\n\nLABEL = "other_row"\n'}
        kept = {"file": "pkg/work.py", "line": 5, "index": 0, "text": '"other_row"'}
        got = self.refusals(before, after, RUN_ROW, kept=(kept,))
        self.assertEqual(got, ["kept[0]: matches no occurrence of an old spelling at pkg/work.py:5"])

    def test_kept_string_changed_is_refused(self) -> None:
        before = {"pkg/work.py": WORK_BEFORE + '\n\nLABEL = "run_row"\n'}
        # the line moves by one (an added line above the blank lines) and its block keeps one line: it maps to line 6
        after = {"pkg/work.py": WORK_AFTER + '# moved\n\n\nLABEL = "run row"\n'}
        kept = {"file": "pkg/work.py", "line": 5, "index": 0, "text": '"run_row"'}
        got = self.refusals(before, after, RUN_ROW, kept=(kept,))
        self.assertEqual(got, ['kept[0]: ""run_row"" is not unchanged at pkg/work.py:6'])

    def test_kept_string_in_rewrapped_block_is_refused(self) -> None:
        """scankept.go's keptLineMap: a changed block whose before and after line counts differ maps no line, so the
        entry names nothing: its string is a hit and the entry is refused (Go's verdict)."""
        before = {"pkg/work.py": WORK_BEFORE + '\n\nLABEL = "run_row"  # a label\n'}
        after = {"pkg/work.py": WORK_AFTER + '\n\nLABEL = "run_row"\n# a label\n'}
        kept = {"file": "pkg/work.py", "line": 5, "index": 0, "text": '"run_row"'}
        got = self.refusals(before, after, RUN_ROW, kept=(kept,))
        self.assertEqual(
            got,
            [
                _spelled("run_row", "pkg/work.py:5"),
                "kept[0]: matches no occurrence of an old spelling at pkg/work.py:5",
            ],
        )

    # A kept f-string or t-string is one token, its whole source text, as the Go proof's pythonStringTokens takes it:
    # prefix, quotes, fields and all its lines.

    def kept_fstring_refusals(self, tail_before: str, tail_after: str, *kept: dict[str, object]) -> list[str]:
        before = {"pkg/work.py": WORK_BEFORE + "\n\nX = 1\n" + tail_before}
        after = {"pkg/work.py": WORK_AFTER + "\n\nX = 1\n" + tail_after}
        return self.refusals(before, after, RUN_ROW, kept=kept)

    def test_kept_whole_fstring_is_equal(self) -> None:
        tail = 'LABEL = f"{X}: run_row a;"\n'
        kept = {"file": "pkg/work.py", "line": 6, "index": 0, "text": 'f"{X}: run_row a;"'}
        self.assertEqual(self.kept_fstring_refusals(tail, tail, kept), [])

    def test_kept_whole_fstring_continued_on_the_next_line_is_equal(self) -> None:
        """The kept f-string goes on by implicit concatenation on the next line."""
        tail = 'LABEL = (\n    f"{X}: run_row a;"\n    " b"\n)\n'
        kept = {"file": "pkg/work.py", "line": 7, "index": 0, "text": 'f"{X}: run_row a;"'}
        self.assertEqual(self.kept_fstring_refusals(tail, tail, kept), [])

    def test_kept_whole_fstring_changed_is_refused(self) -> None:
        kept = {"file": "pkg/work.py", "line": 6, "index": 0, "text": 'f"{X}: run_row a;"'}
        got = self.kept_fstring_refusals('LABEL = f"{X}: run_row a;"\n', 'LABEL = f"{X}: run_row b;"\n', kept)
        self.assertEqual(
            got,
            [_spelled("run_row", "pkg/work.py:6"), 'kept[0]: "f"{X}: run_row a;"" is not unchanged at pkg/work.py:6'],
        )

    def test_kept_fstring_constant_part_is_refused(self) -> None:
        """A constant part of an f-string is not a token: the entry names none, and the string is a hit."""
        tail = 'LABEL = f"{X}: run_row a;"\n'
        kept = {"file": "pkg/work.py", "line": 6, "index": 0, "text": ": run_row a;"}
        got = self.kept_fstring_refusals(tail, tail, kept)
        self.assertEqual(
            got,
            [_spelled("run_row", "pkg/work.py:6"), 'kept[0]: ": run_row a;" names no string token at pkg/work.py:6'],
        )

    def test_kept_identical_fstrings_by_index(self) -> None:
        tail = 'LABEL = (f"{X}: run_row", f"{X}: run_row")\n'
        first, second = ({"file": "pkg/work.py", "line": 6, "index": k, "text": 'f"{X}: run_row"'} for k in (0, 1))
        third = dict(first, index=2)
        self.assertEqual(self.kept_fstring_refusals(tail, tail, first, second), [])
        self.assertEqual(self.kept_fstring_refusals(tail, tail, second), [_spelled("run_row", "pkg/work.py:6")])
        self.assertEqual(
            self.kept_fstring_refusals(tail, tail, first, third),
            # the second token is then held by no entry: a hit
            [_spelled("run_row", "pkg/work.py:6"), 'kept[1]: "f"{X}: run_row"" names no string token at pkg/work.py:6'],
        )

    def test_kept_multiline_triple_quoted_fstring_is_equal(self) -> None:
        tail = 'LABEL = f"""{X}:\nrun_row a\n"""\n'
        kept = {"file": "pkg/work.py", "line": 6, "index": 0, "text": 'f"""{X}:\nrun_row a\n"""'}
        self.assertEqual(self.kept_fstring_refusals(tail, tail, kept), [])

    def test_kept_string_in_equal_count_block_is_equal(self) -> None:
        """The twin: a changed block of one line on both sides maps its line, so the entry names the string."""
        before = {"pkg/work.py": WORK_BEFORE + '\n\nLABEL = "run_row"  # a label\n'}
        after = {"pkg/work.py": WORK_AFTER + '\n\nLABEL = "run_row"  # the label\n'}
        kept = {"file": "pkg/work.py", "line": 5, "index": 0, "text": '"run_row"'}
        self.assertEqual(self.refusals(before, after, RUN_ROW, kept=(kept,)), [])

    def test_kept_string_in_module_with_non_literal_getattr_is_refused(self) -> None:
        find = "\n\ndef find(name: str) -> object:\n    return getattr(sys.modules[__name__], name)\n"
        before = {"pkg/work.py": "import sys\n\n\n" + WORK_BEFORE + '\n\nLABEL = "run_row"\n' + find}
        after = {"pkg/work.py": "import sys\n\n\n" + WORK_AFTER + '\n\nLABEL = "run_row"\n' + find}
        kept = {"file": "pkg/work.py", "line": 8, "index": 0, "text": '"run_row"'}
        got = self.refusals(before, after, RUN_ROW, kept=(kept,))
        self.assertEqual(got, [f"kept[0]: pkg/work.py performs a non-literal lookup at pkg/work.py:12; {LOOKUP_KEPT}"])

    def test_kept_string_in_module_without_lookup_is_equal(self) -> None:
        find = '\n\ndef find() -> object:\n    return getattr(sys.modules[__name__], "LABEL")\n'
        before = {"pkg/work.py": "import sys\n\n\n" + WORK_BEFORE + '\n\nLABEL = "run_row"\n' + find}
        after = {"pkg/work.py": "import sys\n\n\n" + WORK_AFTER + '\n\nLABEL = "run_row"\n' + find}
        kept = {"file": "pkg/work.py", "line": 8, "index": 0, "text": '"run_row"'}
        self.assertEqual(self.refusals(before, after, RUN_ROW, kept=(kept,)), [])

    def test_kept_string_reaching_patch_object_through_a_name_is_refused(self) -> None:
        test = (
            'from unittest import mock\n\nfrom pkg import work\n\nNAME = "run_row"\n\n\n'
            "def test() -> None:\n    with mock.patch.object(work, NAME):\n        work.{0}()\n"
        )
        before = {"pkg/work.py": WORK_BEFORE, "pkg/test_work.py": test.format("run_row")}
        after = {"pkg/work.py": WORK_AFTER, "pkg/test_work.py": test.format("start_row")}
        kept = {"file": "pkg/test_work.py", "line": 5, "index": 0, "text": '"run_row"'}
        got = self.refusals(before, after, RUN_ROW, kept=(kept,))
        at = "pkg/test_work.py:9"
        self.assertEqual(got, [f"kept[0]: pkg/test_work.py performs a non-literal lookup at {at}; {LOOKUP_KEPT}"])

    def test_kept_patch_object_string_is_refused(self) -> None:
        test = (
            "from unittest import mock\n\nfrom pkg import work\n\n\n"
            'def test() -> None:\n    with mock.patch.object(work, "run_row"):\n        work.{0}()\n'
        )
        before = {"pkg/work.py": WORK_BEFORE, "pkg/test_work.py": test.format("run_row")}
        after = {"pkg/work.py": WORK_AFTER, "pkg/test_work.py": test.format("start_row")}
        kept = {"file": "pkg/test_work.py", "line": 7, "index": 0, "text": '"run_row"'}
        got = self.refusals(before, after, RUN_ROW, kept=(kept,))
        self.assertEqual(
            got, [f'kept[0]: ""run_row"" names the attribute of a lookup at pkg/test_work.py:7; {LOOKUP_KEPT}']
        )

    # The token rule's Python rows through a whole map's literals entry.

    def test_listed_literal_not_a_rename_is_refused(self) -> None:
        before = {"pkg/work.py": WORK_BEFORE + '\n\nMESSAGE = "not built yet"\n'}
        after = {"pkg/work.py": WORK_AFTER + '\n\nMESSAGE = "not supported yet"\n'}
        literal = {"file": "pkg/work.py", "from": "not built yet", "to": "not supported yet"}
        got = self.refusals(before, after, RUN_ROW, literals=(literal,))
        reason = "built → supported is not a pair of the map"
        self.assertEqual(
            got, [f'literals[0]: "not built yet" → "not supported yet" is not a rename under this map ({reason})']
        )

    def test_literal_escape_run_is_refused(self) -> None:
        work = 'def tab(n: int) -> str:\n    return "tab\\{0}" + str({0})\n'
        before = {"pkg/work.py": work.format("n")}
        after = {"pkg/work.py": work.format("fired")}
        literal = {"file": "pkg/work.py", "from": '"tab\\n"', "to": '"tab\\fired"'}
        got = self.refusals(before, after, ("pkg.work", "tab#n", "fired"), literals=(literal,))
        reason = "run after \\"
        self.assertEqual(got, [f'literals[0]: ""tab\\n"" → ""tab\\fired"" is not a rename under this map ({reason})'])

    def test_literal_percent_verb_run_is_refused(self) -> None:
        work = 'def took({0}: int) -> str:\n    return "took %{0}" % {0}\n'
        before = {"pkg/work.py": work.format("d")}
        after = {"pkg/work.py": work.format("delay")}
        literal = {"file": "pkg/work.py", "from": '"took %d"', "to": '"took %delay"'}
        got = self.refusals(before, after, ("pkg.work", "took#d", "delay"), literals=(literal,))
        reason = "run inside a format directive %d"
        self.assertEqual(got, [f'literals[0]: ""took %d"" → ""took %delay"" is not a rename under this map ({reason})'])

    def test_format_field_run_is_refused(self) -> None:
        work = 'def show(x: int, {0}: int) -> str:\n    return "{{x!{0}}}".format(x=x) + str({0})\n'
        before = {"pkg/work.py": work.format("s")}
        after = {"pkg/work.py": work.format("step")}
        literal = {"file": "pkg/work.py", "from": '"{x!s}"', "to": '"{x!step}"'}
        got = self.refusals(before, after, ("pkg.work", "show#s", "step"), literals=(literal,))
        reason = "run inside a format directive {x!s}"
        self.assertEqual(got, [f'literals[0]: ""{{x!s}}"" → ""{{x!step}}"" is not a rename under this map ({reason})'])

    def test_listed_literal_rename_is_equal(self) -> None:
        before = {"pkg/work.py": WORK_BEFORE + '\n\nMESSAGE = "run_row: %d"\n'}
        after = {"pkg/work.py": WORK_AFTER + '\n\nMESSAGE = "start_row: %d"\n'}
        literal = {"file": "pkg/work.py", "from": "run_row: %d", "to": "start_row: %d"}
        self.assertEqual(self.refusals(before, after, RUN_ROW, literals=(literal,)), [])


class LiteralInsideALongerWord(unittest.TestCase):
    """A literals entry's from inside a longer word is not an occurrence (an identifier character,
    ASCII or not, touches it), through rule T and through the .py string rule."""

    def rule_t(self, before: str, after: str, line: int = 2) -> tuple[list[str], list[str]]:
        literal = {"file": "conf/cache.yml", "from": "key", "to": "finding_key"}
        if line:
            literal["line"] = line
        entry = {"module": "gate.bench.smells", "object": "key", "to": "finding_key"}
        top = {"schema": 1, "commit": "c", "py": [entry], "literals": [literal]}
        rmap = rename_map.load_map("m.json", json.dumps(top).encode())
        return rename_others.compare_rule_t("conf/cache.yml", before, after, rmap)

    def test_the_end_of_a_longer_word_is_refused(self) -> None:
        got = self.rule_t("a: b\nmonkey: x\n", "a: b\nmonfinding_key: x\n")
        self.assertEqual(got, ([], ['literals[0]: "key" at conf/cache.yml:2 is part of a longer word']))

    def test_the_start_of_a_longer_word_without_a_line_is_refused(self) -> None:
        got = self.rule_t("a: b\nkeys: x\n", "a: b\nfinding_keys: x\n", line=0)
        self.assertEqual(got, ([], ['literals[0]: "key" at conf/cache.yml is part of a longer word']))

    def test_a_word_with_a_non_ascii_letter_is_refused(self) -> None:
        got = self.rule_t("a: b\n\u00e9key: x\n", "a: b\n\u00e9finding_key: x\n")
        self.assertEqual(got, ([], ['literals[0]: "key" at conf/cache.yml:2 is part of a longer word']))

    def test_the_whole_word_beside_a_longer_one_is_a_rename(self) -> None:
        self.assertEqual(self.rule_t("a: b\nmonkey: key\n", "a: b\nmonkey: finding_key\n"), ([], []))

    def test_a_from_ending_in_punctuation_before_a_word_is_a_rename(self) -> None:
        literal = {"file": "pkg/labels.py", "line": 1, "from": "run_row(", "to": "start_row("}
        self.assertEqual(self.string_refusals('LABEL = "run_row(x)"\n', 'LABEL = "start_row(x)"\n', literal), [])

    def test_part_of_a_longer_word_of_a_python_string_is_refused(self) -> None:
        literal = {"file": "pkg/labels.py", "line": 1, "from": "run_row", "to": "start_row"}
        got = self.string_refusals('LABEL = "pre_run_row"\n', 'LABEL = "pre_start_row"\n', literal)
        self.assertEqual(got, ['literals[0]: "run_row" at pkg/labels.py:1 is part of a longer word'])

    def string_refusals(self, before_labels: str, after_labels: str, literal: dict[str, object]) -> list[str]:
        before = {"pkg/work.py": WORK_BEFORE, "pkg/labels.py": before_labels}
        after = {"pkg/work.py": WORK_AFTER, "pkg/labels.py": after_labels}
        rmap = rename_map.load_map("test", _strings_map((RUN_ROW,), (literal,), ()))
        before_index, after_index = rename_scopes.index_modules(before), rename_scopes.index_modules(after)
        resolved, _ = rename_scopes.resolve_entries(before_index, rmap)
        return rename_strings.string_refusals(before_index, after_index, rmap, resolved, before, after)


class MovedModuleBareNameInAString(unittest.TestCase):
    """A moved module's bare name left in a .py string of a scan-listed file is refused unless
    kept; a docstring and a file not scanned are not searched."""

    def refused(self, text: str, *scanned: str, kept: tuple[object, ...] = ()) -> list[str]:
        before = {"pkg/gorun.py": "def go():\n    pass\n", "pkg/test_gorun.py": text}
        after = {"pkg/process_group.py": "def go():\n    pass\n", "pkg/test_gorun.py": text}
        top: dict[str, object] = {"schema": 1, "commit": "c"}
        top["files"] = [{"from": "pkg/gorun.py", "to": "pkg/process_group.py"}]
        if scanned:
            top["scan"] = list(scanned)
        if kept:
            top["kept"] = list(kept)
        rmap = rename_map.load_map("test", json.dumps(top).encode())
        before_index, after_index = rename_scopes.index_modules(before), rename_scopes.index_modules(after)
        return rename_strings.string_refusals(before_index, after_index, rmap, [], before, after)

    def test_left_in_a_scanned_file_is_refused(self) -> None:
        self.assertEqual(
            self.refused('CODE = "import gorun"\n', "pkg/test_gorun.py"),
            [
                'files[0]: pkg/gorun.py: "gorun" is spelled in a string at pkg/test_gorun.py:1;'
                " list it in literals or kept"
            ],
        )

    def test_left_in_a_file_not_scanned_is_equal(self) -> None:
        self.assertEqual(self.refused('CODE = "import gorun"\n', "pkg/process_group.py"), [])

    def test_kept_in_a_scanned_file_is_equal(self) -> None:
        kept = {"file": "pkg/test_gorun.py", "line": 1, "index": 0, "text": '"import gorun"'}
        self.assertEqual(self.refused('CODE = "import gorun"\n', "pkg/test_gorun.py", kept=(kept,)), [])

    def test_a_docstring_of_a_scanned_file_is_equal(self) -> None:
        self.assertEqual(self.refused('"""gorun."""\n', "pkg/test_gorun.py"), [])


def _verdict(before: dict[str, str], after: dict[str, str], **lists: object) -> renamecheck.Verdict:
    """The proof's verdict on one commit, whose changed paths are those on one side only or differing."""
    rmap = rename_map.load_map("test", json.dumps({"schema": 1, "commit": "c", **lists}).encode())
    changed = frozenset(p for p in before.keys() | after.keys() if before.get(p) != after.get(p))
    return renamecheck.compare(before, after, rmap, changed)


KEY_PY = [{"module": "pkg.work", "object": "key", "to": "finding_key"}]
KEY_LEFT = 'py[0]: pkg.work:key: "key" is spelled in a string at {}; list it in literals or kept'


class LinesSplitAfterNewlineOnly(unittest.TestCase):
    """Tokenize and the AST count lines by a newline, so a line separator str.splitlines also
    splits on (U+2028, U+0085, a form feed, ...) must not move the later positions."""

    def test_a_leftover_after_a_line_separator_in_a_comment_is_refused(self) -> None:
        for separator in ("\u2028", "\u2029", "\x85", "\x0b", "\x0c", "\x1c", "\x1d", "\x1e"):
            with self.subTest(separator=repr(separator)):
                head = f"# one {separator} two\n"
                before = {"pkg/work.py": head + 'def key():\n    pass\nNAME = "key"\n'}
                after = {"pkg/work.py": head + 'def finding_key():\n    pass\nNAME = "key"\n'}
                refused = _verdict(before, after, py=KEY_PY).refused
                self.assertEqual(refused, (KEY_LEFT.format("pkg/work.py:4"),))

    def test_a_coding_comment_changed_after_a_separator_on_line_one_differs(self) -> None:
        for separator in ("\u2028", "\x0c"):
            with self.subTest(separator=repr(separator)):
                head = f"# one {separator} two\n"
                before = {"pkg/work.py": head + "# -*- coding: utf-8 -*-\ndef key():\n    pass\n"}
                after = {"pkg/work.py": head + "# -*- coding: ascii -*-\ndef finding_key():\n    pass\n"}
                verdict = _verdict(before, after, py=KEY_PY)
                self.assertEqual((verdict.refused, verdict.differ), ((), ("pkg.work: directive comment 1 differs",)))

    def test_a_renamed_file_holding_a_separator_is_equal(self) -> None:
        head = "# one \u2028 two\n# -*- coding: utf-8 -*-\n"
        before = {"pkg/work.py": head + 'def key():\n    pass\nNAME = "other"\n'}
        after = {"pkg/work.py": head + 'def finding_key():\n    pass\nNAME = "other"\n'}
        verdict = _verdict(before, after, py=KEY_PY)
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_a_part_holds_its_tokens_text_after_a_crlf_line_and_a_separator(self) -> None:
        text = '# one \u2028\r\nNAME = "key"\r\nOTHER = "more"\r\n'
        self.assertEqual([p.text for p in rename_strings.string_parts(text)], ['"key"', '"more"'])


KEY_WORK = "def key():\n    pass\n"
FINDING_WORK = "def finding_key():\n    pass\n"


class ReexportingModuleIsSearched(unittest.TestCase):
    """A module that imports the object's module, or the object, is searched for the bare old spelling even when its
    code uses neither: a string naming a re-exported name would break at run time."""

    def left(self, importing: str, renamed: str) -> tuple[str, ...]:
        before = {"pkg/work.py": KEY_WORK, "pkg/api.py": importing}
        after = {"pkg/work.py": FINDING_WORK, "pkg/api.py": renamed}
        verdict = _verdict(before, after, py=KEY_PY)
        self.assertEqual(verdict.differ, ())
        return verdict.refused

    def test_all_left_in_a_module_reexporting_the_object_is_refused(self) -> None:
        importing = 'from pkg.work import key\n\n__all__ = ["key"]\n'
        got = self.left(importing, importing.replace("import key", "import finding_key"))
        self.assertEqual(got, (KEY_LEFT.format("pkg/api.py:3"),))

    def test_a_string_left_in_a_module_importing_the_module_is_refused(self) -> None:
        for importing in ("from pkg import work\n", "import pkg.work\n"):
            with self.subTest(importing=importing):
                text = importing + '\nNAME = "key"\n'
                self.assertEqual(self.left(text, text), (KEY_LEFT.format("pkg/api.py:3"),))

    def test_a_string_in_a_module_importing_neither_is_equal(self) -> None:
        text = 'import json\n\nNAME = "key"\n'
        self.assertEqual(self.left(text, text), ())

    def test_a_members_string_left_in_a_module_importing_its_class_is_refused(self) -> None:
        shape = "class Row:\n    def {}(self):\n        pass\n"
        text = 'from pkg.work import Row\n\n__all__ = ["Row"]\nNAME = "size"\n'
        before = {"pkg/work.py": shape.format("size"), "pkg/api.py": text}
        after = {"pkg/work.py": shape.format("width"), "pkg/api.py": text}
        entry = [{"module": "pkg.work", "object": "Row.size", "to": "width"}]
        self.assertEqual(
            _verdict(before, after, py=entry).refused,
            ('py[0]: pkg.work:Row.size: "size" is spelled in a string at pkg/api.py:4; list it in literals or kept',),
        )


class MovedModuleStringsAreSearched(unittest.TestCase):
    """After a files move the moved module is searched under its new name, as the edit scope searches it under its
    old one: its own strings, and those of a moved module that refers to the object."""

    MOVE = ({"from": "pkg/work.py", "to": "pkg/labor.py"},)

    def test_a_string_left_in_the_moved_declaring_module_is_refused(self) -> None:
        before = {"pkg/work.py": KEY_WORK + 'NAME = "key"\n'}
        after = {"pkg/labor.py": FINDING_WORK + 'NAME = "key"\n'}
        got = _verdict(before, after, py=KEY_PY, files=list(self.MOVE))
        self.assertEqual((got.refused, got.differ), ((KEY_LEFT.format("pkg/labor.py:3"),), ()))

    def test_the_same_string_listed_is_equal(self) -> None:
        before = {"pkg/work.py": KEY_WORK + 'NAME = "key"\n'}
        after = {"pkg/labor.py": FINDING_WORK + 'NAME = "finding_key"\n'}
        literal = {"file": "pkg/labor.py", "line": 3, "from": '"key"', "to": '"finding_key"'}
        got = _verdict(before, after, py=KEY_PY, files=list(self.MOVE), literals=[literal])
        self.assertEqual((got.refused, got.differ), ((), ()))

    def test_a_string_left_in_a_moved_module_using_the_object_is_refused(self) -> None:
        before = {"pkg/work.py": KEY_WORK, "pkg/user.py": 'from pkg import work\n\nwork.key()\nNAME = "key"\n'}
        after = {
            "pkg/work.py": FINDING_WORK,
            "pkg/client.py": 'from pkg import work\n\nwork.finding_key()\nNAME = "key"\n',
        }
        got = _verdict(before, after, py=KEY_PY, files=[{"from": "pkg/user.py", "to": "pkg/client.py"}])
        self.assertEqual((got.refused, got.differ), ((KEY_LEFT.format("pkg/client.py:4"),), ()))


LABELS = "pkg/test_labels.py"
# Each check is registered under its two labels, which the runner prints: the shape of the language's semantics checks.
CHECKS = (
    "import sys\n\nCHECKS = []\n\n\ndef check(section, desc):\n    def deco(fn):\n"
    "        CHECKS.append((section, desc, fn))\n        return fn\n\n    return deco\n\n\n"
    '@check("2.1 · RT-09", "the delayed event is NOT late "\n       "downstream (D3)")\n'
    "def _():\n    assert 1 == 1\n\n\n"
    "def main():\n    for section, desc, fn in CHECKS:\n        fn()\n"
    '        print(f"{section} · {desc} · OK", file=sys.stderr)\n    return len(CHECKS)\n'
)
SECTION = {"line": 14, "from": '"2.1 · RT-09"', "to": '"2.1 · derived stream"'}
JOINED = {
    "line": 14,
    "from": '"the delayed event is NOT late "\n       "downstream (D3)"',
    "to": '"the delayed event is NOT late "\n       "downstream"',
}
CLASS = "import unittest\n\n\nclass T(unittest.TestCase):\n"


def _strings_only(
    before: dict[str, str], after: dict[str, str], *literals: dict[str, object]
) -> tuple[tuple[str, ...], tuple[str, ...]]:
    """The refusals and the differences of one commit under a map of literals entries alone, each in LABELS."""
    data = {"schema": 2, "commit": "test: labels", "literals": [{"file": LABELS, **entry} for entry in literals]}
    rmap = rename_map.load_map("test", json.dumps(data).encode())
    changed = frozenset(p for p in before.keys() | after.keys() if before.get(p) != after.get(p))
    verdict = renamecheck.compare_group(before, after, rmap, changed)
    return verdict.refused, verdict.differ


def _edited(text: str, *literals: dict[str, object]) -> str:
    for entry in literals:
        assert text.count(str(entry["from"])) == 1
        text = text.replace(str(entry["from"]), str(entry["to"]))
    return text


class LiteralsOnlyMap(unittest.TestCase):
    """A string-only commit: each listed edit is the whole change, in a string that is only shown to a reader."""

    def verdict(
        self, text: str, *literals: dict[str, object], **others: str
    ) -> tuple[tuple[str, ...], tuple[str, ...]]:
        """The verdict on the commit that makes the literals' edits in LABELS beside the unchanged others."""
        rest = {name.replace("__", "/") + ".py": body for name, body in others.items()}
        return _strings_only({LABELS: text, **rest}, {LABELS: _edited(text, *literals), **rest}, *literals)

    def assert_refused(self, text: str, literal: dict[str, object], reason: str, **others: str) -> None:
        refused, differ = self.verdict(text, literal, **others)
        self.assertEqual((len(refused), differ), (1, ()), refused)
        self.assertTrue(refused[0].startswith("literals[0]: "), refused[0])
        self.assertIn(reason, refused[0])

    def test_literals_only_map_with_its_listed_edit_is_equal(self) -> None:
        self.assertEqual(self.verdict(CHECKS, SECTION), ((), ()))
        self.assertEqual(self.verdict(CHECKS, SECTION, JOINED), ((), ()))

    def test_a_module_of_functions_of_one_name_is_compared(self) -> None:
        """The checks are all named _: a function inside a later one, and a lambda there, are not in the first."""
        second = (
            '@check("2.2", "two")\ndef _():\n    def once(x, d=0):\n'
            "        return sorted([x, d], key=lambda y: y + d)\n\n"
            "    assert once(1) == [0, 1]\n    assert max([1], key=lambda z: z) == 1\n\n\ndef main"
        )
        text = CHECKS.replace("def main", second)
        self.assertEqual(self.verdict(text, SECTION), ((), ()))
        for old, new in (
            ("y + d", "y + y"),
            ("lambda z: z", "lambda z: -z"),
            ("return sorted([x, d]", "return sorted([d, x]"),
        ):
            with self.subTest(new):
                after = _edited(text, SECTION).replace(old, new)
                self.assertEqual(
                    _strings_only({LABELS: text}, {LABELS: after}, SECTION), ((), ("pkg.test_labels: _ differs",))
                )

    def test_literals_only_map_with_another_edit_is_unequal(self) -> None:
        after = _edited(CHECKS, SECTION)
        for what, text, label in (
            ("another label", _edited(after, JOINED), "_"),
            ("code", after.replace("return len(CHECKS)", "return 0"), "main"),
            ("the listed string, to other text", after.replace("derived stream", "a derived stream"), "_"),
        ):
            with self.subTest(what):
                self.assertNotEqual(text, after)
                got = _strings_only({LABELS: CHECKS}, {LABELS: text}, SECTION)
                self.assertEqual(got, ((), (f"pkg.test_labels: {label} differs",)))

    def test_each_listed_edit_is_printed_for_the_reviewers(self) -> None:
        data = {"schema": 2, "commit": "test: labels", "literals": [{"file": LABELS, **e} for e in (SECTION, JOINED)]}
        rmap = rename_map.load_map("test", json.dumps(data).encode())
        after = {LABELS: _edited(CHECKS, SECTION, JOINED)}
        code, lines = renamecheck.verdict_lines(
            renamecheck.compare_group({LABELS: CHECKS}, after, rmap, frozenset((LABELS,)))
        )
        late = "the delayed event is NOT late downstream"
        want = [
            f'renamecheck: label {LABELS}:14: "2.1 · RT-09" → "2.1 · derived stream"',
            f'renamecheck: label {LABELS}:14: "{late} (D3)" → "{late}"',
        ]
        self.assertEqual((code, lines[:-1]), (0, want))

    def test_an_edit_of_as_many_words_is_equal(self) -> None:
        """No scan for an old name judges the words of a label: the map renames nothing."""
        literal = {"line": 1, "from": "RT-18", "to": "completion"}
        self.assertEqual(self.verdict('print("6.4 · RT-18")\n', literal), ((), ()))

    def test_a_second_changed_module_is_unequal(self) -> None:
        before = {LABELS: CHECKS, "pkg/work.py": "LIMIT = 1\n"}
        after = {LABELS: _edited(CHECKS, SECTION), "pkg/work.py": "LIMIT = 2\n"}
        self.assertEqual(_strings_only(before, after, SECTION), ((), ("pkg.work: statement 1 differs",)))

    def test_a_listed_edit_that_was_not_made_is_refused(self) -> None:
        refused, differ = _strings_only({LABELS: CHECKS}, {LABELS: CHECKS}, SECTION)
        self.assertEqual(
            (refused, differ), ((f"literals[0]: {LABELS} is unchanged; the listed edit was not made",), ())
        )

    def test_an_edit_that_is_not_inside_one_string_constant_is_refused(self) -> None:
        one = "is not an edit inside one string constant"
        shown = 'NAME = "x"\nprint("late RT-1"{})\n'
        for what, text, before, after in (
            ("a string made two", shown.format(""), '"late RT-1"', '"late", "one"'),
            ("code joined to it", shown.format(""), '"late RT-1"', '"late" + NAME'),
            ("a field added", shown.format(""), '"late RT-1"', 'f"late {NAME}"'),
            ("a string made bytes", shown.format(""), '"late RT-1"', 'b"late"'),
            ("two strings at once", shown.format(', "RT-2"'), '"late RT-1", "RT-2"', '"late", "two"'),
            ("a name", shown.format(", NAME"), "NAME)", "print)"),
            ("a field of an f-string", 'X = Y = 1\nprint(f"late {X}")\n', "late {X}", "late {Y}"),
            ("no text of it", 'print("late " "RT-1")\n', '"late " "RT-1"', '"late RT-1"'),
            ("a string of bytes", 'print(b"late RT-1")\n', "RT-1", "by one"),
        ):
            with self.subTest(what):
                line = 1 + text[: text.index(before)].count("\n")
                self.assert_refused(text, {"line": line, "from": before, "to": after}, one)

    def test_an_edit_that_leaves_no_python_is_refused(self) -> None:
        literal = {"line": 1, "from": "RT-1", "to": 'by "one"'}
        refused, _ = _strings_only({LABELS: 'print("late RT-1")\n'}, {LABELS: 'print("late by one")\n'}, literal)
        shown = f'literals[0]: "RT-1" at {LABELS}:1 → "by "one""'
        self.assertEqual(refused[0], f"{shown} is not an edit inside one string constant")

    def test_an_edit_of_a_comment_between_joined_strings_is_refused(self) -> None:
        text = 'print(\n    "late "  # noqa: T201\n    "RT-1"\n)\n'
        literal = {"line": 2, "from": '"late "  # noqa: T201\n    "RT-1"', "to": '"late "\n    "by one"'}
        self.assert_refused(text, literal, "changes a comment")

    def test_a_docstring_is_refused(self) -> None:
        self.assert_refused('"""Late RT-1."""\n', {"line": 1, "from": "RT-1", "to": "by one"}, "is a docstring")

    def test_a_control_character_added_is_refused(self) -> None:
        literal = {"line": 1, "from": "late RT-1", "to": "late\\nby one"}
        self.assert_refused('print("late RT-1")\n', literal, "adds a character that is not printed")

    def test_overlapping_edits_are_refused(self) -> None:
        text = 'print("late RT-1 (D3)")\n'
        first = {"line": 1, "from": "late RT-1", "to": "late by one"}
        second = {"line": 1, "from": "RT-1 (D3)", "to": "by one"}
        refused, differ = _strings_only({LABELS: text}, {LABELS: 'print("late by one")\n'}, first, second)
        self.assertEqual((refused, differ), (('literals[1]: "RT-1 (D3)" overlaps literals[0]',), ()))

    def test_edits_that_drop_a_string_together_are_refused(self) -> None:
        """Either of two joined strings may become a blank and leave a string; both leave none."""
        text = 'print("late " "RT-1")\n'
        blanks = [{"line": 1, "from": spelled, "to": " "} for spelled in ('"late "', '"RT-1"')]
        for blank in blanks:
            self.assertEqual(self.verdict(text, blank), ((), ()))
        reason = f"literals: {LABELS}: its edits together change more than the text of its strings"
        self.assertEqual(self.verdict(text, *blanks), ((reason,), ()))

    def test_two_edits_of_one_string_are_equal(self) -> None:
        edits = [{"line": 1, "from": "RT-1", "to": "by one"}, {"line": 1, "from": " (D3)", "to": "!"}]
        self.assertEqual(self.verdict('print("late RT-1 (D3)")\n', *edits), ((), ()))

    def test_a_string_the_code_reads_is_refused(self) -> None:
        """Each string is code to something, or goes where the proof does not follow it: the place is named."""
        for what, text in (
            ("an import path", 'import importlib\nimportlib.import_module("pkg.RT-1")\n'),
            ("a name getattr looks up", 'import sys\ngetattr(sys, "RT-1", None)\n'),
            ("a name mock.patch looks up", 'from unittest import mock\nmock.patch("pkg.RT-1")\n'),
            ("a regex", 'import re\nre.compile("late RT-1")\n'),
            ("a subprocess argument", 'import subprocess\nsubprocess.run(["git", "RT-1"])\n'),
            ("an argparse flag", 'import argparse\nargparse.ArgumentParser().add_argument("--RT-1")\n'),
            ("a format string", 'print("RT-1 {}".format(1))\n'),
            ("a % format string", 'print("RT-1 %d" % 1)\n'),
            ("a field's format", 'print(f"{1:RT-1}")\n'),
            ("a compared text", 'import sys\nassert sys.argv != "RT-1"\n'),
            ("a searched text", 'import sys\nprint("RT-1" in sys.argv)\n'),
            ("a condition", 'if "RT-1":\n    print(1)\n'),
            ("a key", 'print({"RT-1": 1})\n'),
            ("a returned text", 'def f():\n    return "RT-1"\n'),
            ("its length", 'print(len("RT-1"))\n'),
            ("one character", 'print("RT-1"[0])\n'),
            ("its characters", 'a, b, c, d = "RT-1"\n'),
            ("a default", 'def f(x="RT-1"):\n    print(x)\n'),
            ("a class's attribute", 'class C:\n    name = "RT-1"\n'),
            ("a file it prints to", 'import io\nprint("RT-1", file=io.StringIO())\n'),
            ("an exception's text", 'raise ValueError("RT-1")\n'),
            ("a sorted list", 'print(sorted(["RT-1", "b"]))\n'),
            ("a list that is compared", 'L = ["RT-1", "b"]\nassert L != []\n'),
            ("a function's text used later", 'def f(x):\n    return x\n\n\nf("RT-1")\n'),
            (
                "a decorated function's",
                'import functools\n\n\n@functools.cache\ndef f(x):\n    print(x)\n\n\nf("RT-1")\n',
            ),
            ("a function bound twice", 'def f(x):\n    print(x)\n\n\nf = print\nf("RT-1")\n'),
            ("a namespace read as data", 'X = "RT-1"\nprint(X)\nprint(len(globals()))\n'),
            ("a print of the module's own", 'def print(x):\n    return x\n\n\nprint("RT-1")\n'),
            ("a print under a star import", 'from os.path import *\nprint("RT-1")\n'),
            (
                "a print the module captures",
                'import contextlib\nwith contextlib.redirect_stdout(None):\n    print("RT-1")\n',
            ),
            ("a name Python reads", '__all__ = ["RT-1"]\n'),
            ("a name read through the module", 'import sys\n\nX = "RT-1"\nprint(sys.modules[__name__].X == "a")\n'),
            (
                "a name read through its own import",
                'import pkg.test_labels\n\nX = "RT-1"\nprint(pkg.test_labels.X == "a")\n',
            ),
            ("a text joined to an object", 'import sys\nprint(sys.argv[0] + "RT-1")\n'),
            (
                "a print patched under an alias",
                'from unittest.mock import patch as p\nprint("RT-1")\np("builtins.print")\n',
            ),
            (
                "a print of a script run under an alias",
                'import subprocess as sp\nprint("RT-1")\nsp.run(["python3", "x"])\n',
            ),
            ("a print run under another name", 'from subprocess import run as r\nprint("RT-1")\nr(["python3", "x"])\n'),
            ("a print to a stream set by name", 'import sys\nsetattr(sys, "stdout", None)\nprint("RT-1")\n'),
            (
                "a namespace read under an alias",
                'from builtins import globals as g\nX = "RT-1"\nprint(X)\nprint(len(g()))\n',
            ),
            ("its own text", 'print("RT-1")\nprint(len(open(__file__).read()))\n'),
            ("its own text by name", 'print("RT-1")\nprint(len(open("pkg/test_labels.py").read()))\n'),
            ("its own text by inspect", 'import inspect as i\nprint("RT-1")\nprint(len(i.getsource(i)))\n'),
            ("a list that holds itself", 'X = "RT-1"\nX = [X]\nprint(X)\n'),
            ("a print of a stream's replaced write", 'import sys\nsys.stdout.write = len\nprint("RT-1")\n'),
            ("a print replaced among the builtins", '__builtins__["print"] = len\nprint("RT-1")\n'),
            ("a print on a terminal it reads", 'import pty\nprint("RT-1")\npty.spawn(["x"])\n'),
            ("a replaced print", 'import builtins\nbuiltins.print = len\nprint("RT-1")\n'),
            ("a print to a replaced stream", 'import sys\nsys.stdout = None\nprint("RT-1")\n'),
            (
                "a print of a script it runs",
                'import subprocess\nprint("RT-1")\nsubprocess.run(["python3", __file__])\n',
            ),
            ("a list of another kind", 'class L:\n    pass\n\n\nX = L()\nX.append("RT-1")\n'),
        ):
            with self.subTest(what):
                line = 1 + text[: text.index("RT-1")].count("\n")
                self.assert_refused(
                    text, {"line": line, "from": "RT-1", "to": "by one now"}, "may be more than a label"
                )

    def test_a_string_only_shown_is_equal(self) -> None:
        for what, text in (
            ("printed", 'print("late", "RT-1")\n'),
            (
                "printed in a module that finds its directory",
                'import os\nprint(os.path.dirname(os.path.abspath(__file__)), "RT-1")\n',
            ),
            (
                "printed in one that finds it by pathlib",
                'import pathlib\nprint(pathlib.Path(__file__).resolve().parents[1], "RT-1")\n',
            ),
            ("printed to a standard stream", 'import sys\nprint("RT-1", file=sys.stdout)\n'),
            ("joined", 'import sys\nprint("late" + "RT-1" + f"{sys.argv}")\n'),
            ("formatted into a text", 'print("%s: %d" % ("RT-1", 1))\n'),
            ("part of an f-string", 'X = 1\nprint(f"RT-1 {X} {X!r}")\n'),
            ("a table's first column", 'for label, n in (("RT-1", 1), ("b", 2)):\n    print(label, n + 1)\n'),
            ("a named table's", 'ROWS = [("RT-1", 1), ("b", 2)]\nfor label, n in ROWS:\n    print(label, n + 1)\n'),
            ("a parameter by name", 'def f(*, x):\n    print(x)\n\n\nf(x="RT-1")\n'),
            ("a comprehension's", 'print([n for label, n in (("RT-1", 1), ("b", 2))])\n'),
        ):
            with self.subTest(what):
                line = 1 + text[: text.index("RT-1")].count("\n")
                self.assertEqual(self.verdict(text, {"line": line, "from": "RT-1", "to": "by one now"}), ((), ()))

    def test_an_assertions_message_is_equal(self) -> None:
        for call in ('self.assertEqual(1, 1, "RT-1")', 'self.assertTrue(1, msg="RT-1")', 'self.fail(f"RT-1 {self}")'):
            with self.subTest(call):
                text = CLASS + f"    def test_a(self):\n        {call}\n"
                self.assertEqual(self.verdict(text, {"line": 6, "from": "RT-1", "to": "by one now"}), ((), ()))

    def test_a_message_something_may_read_is_refused(self) -> None:
        test = CLASS + "    def test_a(self):\n"
        fails_now = '        self.fail("RT-1")\n'
        fails = '    def test_a(self):\n        self.fail("RT-1")\n'
        for what, text in (
            ("an asserted value", test + '        self.assertEqual("RT-1", 1)\n'),
            ("a helper's", CLASS + '    def check(self):\n        self.assertTrue(1, "RT-1")\n'),
            ("a caught one", test + '        with self.assertRaises(AssertionError):\n            self.fail("RT-1")\n'),
            (
                "a handled one",
                test
                + '        try:\n            self.fail("RT-1")\n        except AssertionError:\n            pass\n',
            ),
            ("a subtest's name", test + '        with self.subTest("RT-1"):\n            pass\n'),
            ("another fail's", test + '        self.fail("RT-1")\n\n    def fail(self, msg):\n        pass\n'),
            ("another self's", test + '        self = print\n        self.fail("RT-1")\n'),
            ("an argument of a function it calls", test + '        self.assertRaises(KeyError, dict, msg="RT-1")\n'),
            ("another failure's", CLASS + "    failureException = KeyError\n\n" + fails),
            (
                "a failure's of one object",
                test + '        self.failureException = KeyError\n        self.fail("RT-1")\n',
            ),
            (
                "a subclass's fail's",
                CLASS + fails + "\n\nclass U(T):\n    def fail(self, msg=None):\n        print(len(msg))\n",
            ),
            (
                "a subclass's run's",
                CLASS + fails + "\n\nclass U(T):\n    def run(self, result=None):\n        return 1\n",
            ),
            (
                "a type's own comparison's",
                test + '        self.addTypeEqualityFunc(int, print)\n        self.assertEqual(1, 1, "RT-1")\n',
            ),
            (
                "one raised later",
                test + '        later = (self.fail("RT-1") for _ in (1,))\n        self.assertIsNone(next(later))\n',
            ),
            ("unittest's own, replaced", test + '        self.fail("RT-1")\n\n\nunittest.TestCase.fail = print\n'),
            ("a test its class names", test + '        self.fail("RT-1")\n\n    both = (test_a,)\n'),
            ("one its outcome holds", test + fails_now + "\n    def tearDown(self):\n        print(self._outcome)\n"),
            ("one a result reads", test + fails_now + "\n\nclass R(unittest.TextTestResult):\n    pass\n"),
            ("one a runner reads", test + fails_now + "\n\nunittest.main(testRunner=print)\n"),
            ("one load_tests runs", test + fails_now + "\n\ndef load_tests(a, b, c):\n    return b\n"),
            (
                "one an exception's text gives",
                "import sys\n" + test + fails_now + "\n    def tearDown(self):\n        sys.exc_info()\n",
            ),
            ("every attribute's", test + fails_now + "\n    def __getattribute__(self, name):\n        return print\n"),
            (
                "a test another test calls",
                test + '        self.fail("RT-1")\n\n    def test_b(self):\n        self.test_a()\n',
            ),
            ("a class the module runs itself", test + '        self.fail("RT-1")\n\n\nprint(T("test_a").run())\n'),
            ("another class's", test.replace("unittest.TestCase", "object") + '        self.fail("RT-1")\n'),
        ):
            with self.subTest(what):
                line = 1 + text[: text.index("RT-1")].count("\n")
                self.assert_refused(
                    text, {"line": line, "from": "RT-1", "to": "by one now"}, "may be more than a label"
                )

    def test_a_message_of_a_test_with_a_base_and_a_subclass_is_equal(self) -> None:
        bases = "import unittest\n\n\nclass Base(unittest.TestCase):\n    def setUp(self):\n        self.n = 1\n\n\n"
        text = bases + 'class T(Base):\n    def test_a(self):\n        self.fail("RT-1")\n\n\nclass U(T):\n    m = 1\n'
        self.assertEqual(self.verdict(text, {"line": 11, "from": "RT-1", "to": "by one now"}), ((), ()))

    def test_a_message_the_module_of_a_base_may_read_is_refused(self) -> None:
        text = "from pkg import support\n\n\nclass T(support.Base):\n    def test_a(self):\n"
        text += '        self.fail("RT-1")\n'
        base = "import unittest\n\n\nclass Base(unittest.TestCase):\n    def tearDown(self):\n        print({})\n"
        literal = {"line": 6, "from": "RT-1", "to": "by one now"}
        self.assertEqual(self.verdict(text, literal, pkg__support=base.format("self")), ((), ()))
        self.assert_refused(text, literal, "may be more than", pkg__support=base.format("self._outcome"))

    def test_a_message_of_a_test_another_module_imports_is_refused(self) -> None:
        text = CLASS + '    def test_a(self):\n        self.fail("RT-1")\n'
        literal = {"line": 6, "from": "RT-1", "to": "by one now"}
        self.assertEqual(self.verdict(text, literal), ((), ()))
        self.assert_refused(text, literal, "pkg/reader.py imports", pkg__reader="from pkg.test_labels import T\n")

    def test_a_print_in_a_module_another_imports_is_refused(self) -> None:
        text = 'def main():\n    print("RT-1")\n'
        literal = {"line": 2, "from": "RT-1", "to": "by one now"}
        self.assertEqual(self.verdict(text, literal), ((), ()))
        reader = "from pkg.test_labels import main\n"
        self.assert_refused(text, literal, "pkg/reader.py imports the module", pkg__reader=reader)

    def test_a_string_of_no_test_file_is_refused(self) -> None:
        literal = {"file": "pkg/labels.py", "line": 1, "from": "RT-1", "to": "by one"}
        sides = ({"pkg/labels.py": f'print("late {word}")\n'} for word in ("RT-1", "by one"))
        self.assertEqual(_strings_only(*sides, literal), (("literals[0]: pkg/labels.py is no test module",), ()))

    def test_an_entry_naming_the_tests_of_a_subtest_is_refused(self) -> None:
        self.assert_refused(CHECKS, {**SECTION, "test": ["py:pkg.test_labels.T.test_a"]}, "has a test key")

    def test_a_label_another_module_can_read_is_refused(self) -> None:
        other = "may be more than a label: pkg/reader.py imports the module"
        for text in ("from pkg.test_labels import CHECKS\n", "from pkg import test_labels\n", "import test_labels\n"):
            with self.subTest(text):
                self.assert_refused(CHECKS, SECTION, other, pkg__reader=text)

    def test_a_print_a_helper_of_the_module_can_read_is_refused(self) -> None:
        """The helper may stand in a module the one imported imports, or beside the script on its sys.path."""
        text = '{}\n\ndef main():\n    print("RT-1")\n\n\nh.run(main)\n'
        captures = "import contextlib\n\n\ndef run(f):\n    with contextlib.redirect_stdout(None):\n        f()\n"
        literal = {"line": 5, "from": "RT-1", "to": "by one now"}
        for what, imports, others in (
            ("imported", "import pkg.helper as h\n", {"pkg__helper": captures}),
            ("a sibling", "import helper as h\n", {"pkg__helper": captures}),
            (
                "through another",
                "from pkg import h\n",
                {"pkg__h": "from pkg.helper import run\n", "pkg__helper": captures},
            ),
        ):
            with self.subTest(what):
                reason = "pkg/helper.py:5 may read what is printed (redirect_stdout)"
                self.assert_refused(text.format(imports), literal, reason, **others)
                quiet = {name: body.replace("redirect_stdout", "nullcontext") for name, body in others.items()}
                self.assertEqual(self.verdict(text.format(imports), literal, **quiet), ((), ()))

    def test_a_label_a_module_that_loads_by_an_alias_can_read_is_refused(self) -> None:
        loader = 'from importlib import import_module as load\n\nload("pkg.test_labels").CHECKS.clear()\n'
        self.assert_refused(CHECKS, SECTION, "pkg/reader.py names the module and loads", pkg__reader=loader)

    def test_a_label_a_row_looks_for_is_refused(self) -> None:
        """A row names the modules it runs by a pattern in gate/registry.json, and its script reads what they print."""
        command = ["python3.15", "gate/runner/rows/labels.py", "{files}"]
        row = {"id": "labels", "command": command, "expected_scope": ["git", ":(glob)pkg/**/test_*.py"]}
        script = 'import sys\n\nprint([line for line in sys.stdin if "{}" in line])\n'
        for scope, want, refused in (
            (row["expected_scope"], "RT-09", 1),
            (row["expected_scope"], " · OK", 0),
            (["git", ":(glob)other/**/test_*.py"], "RT-09", 0),
        ):
            with self.subTest(scope=scope, want=want):
                others = {
                    "gate/registry.json": json.dumps({"rows": [{**row, "expected_scope": scope}]}),
                    "gate/runner/rows/labels.py": script.format(want),
                }
                sides = ({LABELS: text, **others} for text in (CHECKS, _edited(CHECKS, SECTION)))
                got, differ = _strings_only(*sides, SECTION)
                self.assertEqual((len(got), differ), (refused, ()), got)
                self.assertTrue(all("gate/runner/rows/labels.py names the module" in line for line in got), got)

    def test_a_label_a_driver_looks_for_is_refused(self) -> None:
        driver = 'PATH = "pkg/test_labels.py"\nWANT = "{}"\n'
        for want in ("2.1 · RT-09 · the", "RT-09 · the", "RT-", r"^2\\.1 · RT-\\d+", "derived stream"):
            with self.subTest(want):
                held = want.replace("\\\\", "\\")
                reason = f'pkg/driver.py names the module and holds "{held}", which may look for the text'
                self.assert_refused(CHECKS, SECTION, reason, pkg__driver=driver.format(want))
        said = 'print("run test_labels.py for RT-09")\n'
        self.assertEqual(self.verdict(CHECKS, SECTION, pkg__library=said), ((), ()))
        self.assert_refused(
            CHECKS, SECTION, "pkg/library.py names", pkg__library="import os\n\nos.system('ls')\n" + said
        )
        self.assertEqual(self.verdict(CHECKS, SECTION, pkg__driver=driver.format(" · OK")), ((), ()))
        self.assertEqual(self.verdict(CHECKS, SECTION, pkg__driver='WANT = "RT-09"\n'), ((), ()))


if __name__ == "__main__":
    unittest.main()
