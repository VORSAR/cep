"""Rule N of design note §2.9 (gate/nets.json held to a rename) in the Python proof: the twins of
tools/astequal/netsrule_test.go, case for case (same inputs, same expected lines), then tie 2's Python mutant
comparer on a .py net (§3.8, §6 DQ-10's Python rows) and the committed gate/nets.json against itself."""

import dataclasses
import json
import os
import unittest

from gate.bench import rename_map, rename_nets, renamecheck
from gate.bench.rename_map import GoRename, LawEdit, RenameMap
from gate.bench.rename_nets import NetsSources

# The rule-N tests' world: internal/plan/state.go declares state.admStream, renamed to admitStream by
# _adm_stream_map; G5-58 plants into drain's assignment on line 8.
DRAIN_SOURCE_BEFORE = (
    "package plan\n\ntype state struct {\n\tadmStream int\n}\n\nfunc drain(s *state) {\n\ts.admStream = 0\n}\n"
)
DRAIN_SOURCE_AFTER = (
    "package plan\n\ntype state struct {\n\tadmitStream int\n}\n\nfunc drain(s *state) {\n\ts.admitStream = 0\n}\n"
)
DRAIN_SOURCE_PATH = "internal/plan/state.go"
DRAIN_RETIRED = '[{"from": "docs/sprints/x.json#1", "reason": "a control"}]'
NET_KEYS = (
    "id",
    "from",
    "file",
    "find",
    "replace",
    "patch",
    "pkg",
    "test",
    "timeout",
    "expect",
    "guards",
    "reanchored",
)


def drain_net(changes: dict[str, str] | None = None) -> str:
    """G5-58 in the real file's key order, each value overridden by changes; an empty value drops its key, and
    reanchored is written bare."""
    values = {
        "id": "G5-58",
        "from": "docs/sprints/x.json#0",
        "file": DRAIN_SOURCE_PATH,
        "find": "\ts.admStream = 0\n",
        "replace": "\ts.admStream = 1\n",
        "pkg": "internal/plan",
        "test": "TestDrain",
        "timeout": "60s",
        "expect": "caught",
        "guards": "admStream 0 holds after a drain",
    }
    values.update(changes or {})
    fields = []
    for key in NET_KEYS:
        value = values.get(key, "")
        if value == "":
            continue
        fields.append(json.dumps(key) + ": " + (value if key == "reanchored" else json.dumps(value)))
    return "{" + ", ".join(fields) + "}"


def nets_text(retired: str, *nets: str) -> bytes:
    """A gate/nets.json holding the nets and retired."""
    return ('{"schema": 1, "nets": [' + ", ".join(nets) + '], "retired": ' + retired + "}").encode()


def drain_reanchored(guards: str) -> dict[str, str]:
    """G5-58 after the rename: find and replace renamed, reanchored set, guards as given."""
    return {
        "find": "\ts.admitStream = 0\n",
        "replace": "\ts.admitStream = 1\n",
        "guards": guards,
        "reanchored": "true",
    }


def nets_edit(field: str, from_: str, to: str) -> LawEdit:
    return LawEdit(rename_nets.NETS_FILE, from_, to, net="G5-58", field=field, has_net=True, has_field=True)


def drain_edits() -> list[LawEdit]:
    """The find and replace edits of the rename."""
    return [nets_edit("find", "admStream", "admitStream"), nets_edit("replace", "admStream", "admitStream")]


def adm_stream_map(*edits: LawEdit) -> RenameMap:
    """The field admStream renamed to admitStream, with the given edits."""
    entry = GoRename(
        "github.com/vorsar/cep/internal/plan",
        "state.admStream",
        rename_map.parse_object_path("state.admStream"),
        "admitStream",
    )
    return RenameMap(schema=1, commit="", go=(entry,), edits=tuple(edits))


def drain_sources(after: str, line_maps: dict[str, dict[int, int]] | None = None) -> NetsSources:
    return NetsSources(
        before={DRAIN_SOURCE_PATH: DRAIN_SOURCE_BEFORE}, after={DRAIN_SOURCE_PATH: after}, line_maps=line_maps or {}
    )


def same_mutants_renamed(net_id: str, before: dict[str, str], after: dict[str, str]) -> tuple[str, list[str]]:
    return "", []


# The rewrap world: renaming admStream rewraps drain's call over two lines (line 8 becomes 8-9; 9 becomes 10).
REWRAP_SOURCE_BEFORE = (
    "package plan\n\ntype state struct {\n\tadmStream int\n}\n\n"
    "func drain(s *state, a, b int) {\n\ts.admStream = compute(a, b)\n}\n"
)
REWRAP_SOURCE_AFTER = (
    "package plan\n\ntype state struct {\n\tadmitStream int\n}\n\n"
    "func drain(s *state, a, b int) {\n\ts.admitStream = compute(a,\n\t\tb)\n}\n"
)
REWRAP_PATCH_HEAD = "--- a/internal/plan/state.go\n+++ b/internal/plan/state.go\n"
REWRAP_PATCH_BODY = "-\ts.admStream = compute(a, b)\n+\ts.admStream = compute(b, a)\n"
REWRAP_PATCH_TO = "-\ts.admitStream = compute(a,\n-\t\tb)\n+\ts.admitStream = compute(b,\n+\t\ta)\n"


def rewrap_sources() -> NetsSources:
    return NetsSources(
        before={DRAIN_SOURCE_PATH: REWRAP_SOURCE_BEFORE},
        after={DRAIN_SOURCE_PATH: REWRAP_SOURCE_AFTER},
        line_maps={DRAIN_SOURCE_PATH: {1: 1, 2: 2, 3: 3, 4: 4, 5: 5, 6: 6, 7: 7, 8: 8, 9: 10}},
    )


def patch_net(patch: str, reanchored: bool) -> str:
    """G5-58 planting by a patch instead of find and replace."""
    changes = {"file": "", "find": "", "replace": "", "patch": patch}
    if reanchored:
        changes["reanchored"] = "true"
    return drain_net(changes)


class RecordingComparer:
    """A mutant comparer that records each consultation and answers as told."""

    def __init__(self, difference: str, refused: list[str]) -> None:
        self.difference = difference
        self.refused = refused
        self.consulted: list[tuple[str, dict[str, str], dict[str, str]]] = []

    def __call__(self, net_id: str, before: dict[str, str], after: dict[str, str]) -> tuple[str, list[str]]:
        self.consulted.append((net_id, before, after))
        return self.difference, self.refused


class RuleNTwinsTest(unittest.TestCase):
    """The twins of netsrule_test.go's cases."""

    def check_rule_n(
        self,
        before: bytes,
        after: bytes,
        rmap: RenameMap,
        sources: NetsSources,
        want_differ: list[str],
        want_refused: list[str],
    ) -> None:
        differ, refused = rename_nets.compare_rule_n(before, after, rmap, sources, same_mutants_renamed)
        self.assertEqual((differ, refused), (want_differ, want_refused))

    def test_renamed_net_edit_listed_equal(self) -> None:
        before = nets_text(DRAIN_RETIRED, drain_net({"reanchored": "true"}))
        after = nets_text(DRAIN_RETIRED, drain_net(drain_reanchored("admitStream 0 holds after a drain")))
        rmap = adm_stream_map(*drain_edits(), nets_edit("guards", "admStream", "admitStream"))
        self.check_rule_n(before, after, rmap, drain_sources(DRAIN_SOURCE_AFTER), [], [])

    def test_renamed_net_edit_unlisted_unequal(self) -> None:
        before = nets_text(DRAIN_RETIRED, drain_net())
        after = nets_text(DRAIN_RETIRED, drain_net(drain_reanchored("admStream 0 holds after a drain")))
        rmap = adm_stream_map(nets_edit("find", "admStream", "admitStream"))
        self.check_rule_n(
            before,
            after,
            rmap,
            drain_sources(DRAIN_SOURCE_AFTER),
            ["net G5-58: replace changed and no edits entry lists it"],
            [],
        )

    def test_renamed_net_edit_not_a_rename_refused(self) -> None:
        before = nets_text(DRAIN_RETIRED, drain_net())
        after = nets_text(DRAIN_RETIRED, drain_net({"find": "\ts.admissionStream = 0\n", "reanchored": "true"}))
        rmap = adm_stream_map(nets_edit("find", "admStream", "admissionStream"))
        self.check_rule_n(
            before,
            after,
            rmap,
            drain_sources(DRAIN_SOURCE_AFTER),
            [],
            [
                'edits[0]: "admStream" → "admissionStream" is not a rename under this map '
                "(admStream → admissionStream is not a pair of the map)"
            ],
        )

    def test_renamed_net_replace_beyond_substitution_unequal(self) -> None:
        """Design note §6 case 23 (rule N): a replace changed beyond its listed edit."""
        before = nets_text(DRAIN_RETIRED, drain_net())
        changes = drain_reanchored("admStream 0 holds after a drain")
        changes["replace"] = "\ts.admitStream = 2\n"
        after = nets_text(DRAIN_RETIRED, drain_net(changes))
        self.check_rule_n(
            before,
            after,
            adm_stream_map(*drain_edits()),
            drain_sources(DRAIN_SOURCE_AFTER),
            ['net G5-58: replace: "\\ts.admStream = 1\\n" → "\\ts.admitStream = 2\\n", want "\\ts.admitStream = 1\\n"'],
            [],
        )

    def test_renamed_net_anchor_not_tied_to_source_unequal(self) -> None:
        before = nets_text(DRAIN_RETIRED, drain_net())
        after = nets_text(DRAIN_RETIRED, drain_net(drain_reanchored("admStream 0 holds after a drain")))
        moved = DRAIN_SOURCE_AFTER.replace("func drain", "// drain empties the stream.\nfunc drain", 1)
        self.check_rule_n(
            before,
            after,
            adm_stream_map(*drain_edits()),
            drain_sources(moved),
            [
                "net G5-58: the anchor is not the renamed source (the after find starts on line 9 of "
                "internal/plan/state.go; the source maps line 8 to 8)"
            ],
            [],
        )

    def test_renamed_net_guards_changed_unequal(self) -> None:
        before = nets_text(DRAIN_RETIRED, drain_net())
        after = nets_text(DRAIN_RETIRED, drain_net(drain_reanchored("admitStream 0 holds after a drain")))
        self.check_rule_n(
            before,
            after,
            adm_stream_map(*drain_edits()),
            drain_sources(DRAIN_SOURCE_AFTER),
            ["net G5-58: guards changed and no edits entry lists it"],
            [],
        )

    def test_renamed_net_guards_left_alone_equal(self) -> None:
        before = nets_text(DRAIN_RETIRED, drain_net())
        after = nets_text(DRAIN_RETIRED, drain_net(drain_reanchored("admStream 0 holds after a drain")))
        self.check_rule_n(before, after, adm_stream_map(*drain_edits()), drain_sources(DRAIN_SOURCE_AFTER), [], [])

    def test_renamed_net_guards_edit_equal(self) -> None:
        """G5-58's shape: a guards sentence naming the renamed field, edited by its entry."""
        before = nets_text(DRAIN_RETIRED, drain_net())
        after = nets_text(DRAIN_RETIRED, drain_net(drain_reanchored("admitStream 0 holds after a drain")))
        rmap = adm_stream_map(*drain_edits(), nets_edit("guards", "admStream", "admitStream"))
        self.check_rule_n(before, after, rmap, drain_sources(DRAIN_SOURCE_AFTER), [], [])

    def test_renamed_net_guards_edit_not_a_rename_refused(self) -> None:
        """DA-7: a guards edit is held to the token rule."""
        before = nets_text(DRAIN_RETIRED, drain_net())
        after = nets_text(DRAIN_RETIRED, drain_net(drain_reanchored("admitted stream 0 holds after a drain")))
        rmap = adm_stream_map(*drain_edits(), nets_edit("guards", "admStream", "admitted stream"))
        self.check_rule_n(
            before,
            after,
            rmap,
            drain_sources(DRAIN_SOURCE_AFTER),
            [],
            ['edits[2]: "admStream" → "admitted stream" is not a rename under this map (runs differ in number)'],
        )

    def test_renamed_net_test_field_changed_unequal(self) -> None:
        before = nets_text(DRAIN_RETIRED, drain_net())
        changes = drain_reanchored("admStream 0 holds after a drain")
        changes["test"] = "TestDrainAdmit"
        after = nets_text(DRAIN_RETIRED, drain_net(changes))
        self.check_rule_n(
            before,
            after,
            adm_stream_map(*drain_edits()),
            drain_sources(DRAIN_SOURCE_AFTER),
            ['net G5-58: test: "TestDrain" → "TestDrainAdmit", want "TestDrain"'],
            [],
        )

    def test_renamed_net_retired_reason_changed_unequal(self) -> None:
        before = nets_text(DRAIN_RETIRED, drain_net())
        after = nets_text('[{"from": "docs/sprints/x.json#1", "reason": "a controller"}]', drain_net())
        self.check_rule_n(
            before,
            after,
            adm_stream_map(),
            drain_sources(DRAIN_SOURCE_BEFORE),
            [
                'retired: [{"from":"docs/sprints/x.json#1","reason":"a control"}] → '
                '[{"from":"docs/sprints/x.json#1","reason":"a controller"}], want '
                '[{"from":"docs/sprints/x.json#1","reason":"a control"}]'
            ],
            [],
        )

    def test_renamed_net_reanchored_by_edits_equal(self) -> None:
        before = nets_text(DRAIN_RETIRED, drain_net())
        after = nets_text(DRAIN_RETIRED, drain_net(drain_reanchored("admStream 0 holds after a drain")))
        self.assertIn(b'"reanchored": true', after)
        self.assertNotIn(b"reanchored", before)
        self.check_rule_n(before, after, adm_stream_map(*drain_edits()), drain_sources(DRAIN_SOURCE_AFTER), [], [])

    def test_renamed_net_changed_without_reanchored_unequal(self) -> None:
        before = nets_text(DRAIN_RETIRED, drain_net())
        changes = drain_reanchored("admStream 0 holds after a drain")
        changes["reanchored"] = ""
        after = nets_text(DRAIN_RETIRED, drain_net(changes))
        self.check_rule_n(
            before,
            after,
            adm_stream_map(*drain_edits()),
            drain_sources(DRAIN_SOURCE_AFTER),
            ["net G5-58: a mutation field changed and reanchored is not set"],
            [],
        )

    def test_renamed_net_hunk_count_follows_source_equal(self) -> None:
        before = nets_text(DRAIN_RETIRED, patch_net(REWRAP_PATCH_HEAD + "@@ -8,1 +8,1 @@\n" + REWRAP_PATCH_BODY, False))
        after = nets_text(DRAIN_RETIRED, patch_net(REWRAP_PATCH_HEAD + "@@ -8,2 +8,2 @@\n" + REWRAP_PATCH_TO, True))
        rmap = adm_stream_map(nets_edit("patch", REWRAP_PATCH_BODY, REWRAP_PATCH_TO))
        self.check_rule_n(before, after, rmap, rewrap_sources(), [], [])

    def test_renamed_net_hunk_count_not_from_source_unequal(self) -> None:
        """DA-9's refusal: the new count moved by other than the source's."""
        before = nets_text(DRAIN_RETIRED, patch_net(REWRAP_PATCH_HEAD + "@@ -8,1 +8,1 @@\n" + REWRAP_PATCH_BODY, False))
        after = nets_text(DRAIN_RETIRED, patch_net(REWRAP_PATCH_HEAD + "@@ -8,2 +8,3 @@\n" + REWRAP_PATCH_TO, True))
        rmap = adm_stream_map(nets_edit("patch", REWRAP_PATCH_BODY, REWRAP_PATCH_TO))
        self.check_rule_n(
            before,
            after,
            rmap,
            rewrap_sources(),
            ["net G5-58: hunk 1 header @@ -8,1 +8,1 @@ → @@ -8,2 +8,3 @@ does not follow the source"],
            [],
        )

    def test_renamed_net_rewrapped_anchor_equal(self) -> None:
        """DA-9: a find rewrapped as the source was, its edit equal ignoring spacing."""
        before = nets_text(
            DRAIN_RETIRED,
            drain_net({"find": "\ts.admStream = compute(a, b)\n", "replace": "\ts.admStream = compute(b, a)\n"}),
        )
        after = nets_text(
            DRAIN_RETIRED,
            drain_net(
                {
                    "find": "\ts.admitStream = compute(a,\n\t\tb)\n",
                    "replace": "\ts.admitStream = compute(b, a)\n",
                    "reanchored": "true",
                }
            ),
        )
        rmap = adm_stream_map(
            nets_edit("find", "admStream = compute(a, b)", "admitStream = compute(a,\n\t\tb)"),
            nets_edit("replace", "admStream", "admitStream"),
        )
        self.check_rule_n(before, after, rmap, rewrap_sources(), [], [])

    def test_renamed_net_edit_listed_unchanged_refused(self) -> None:
        before = nets_text(DRAIN_RETIRED, drain_net())
        after = nets_text(DRAIN_RETIRED, drain_net(drain_reanchored("admStream 0 holds after a drain")))
        rmap = adm_stream_map(*drain_edits(), nets_edit("guards", "admStream", "admitStream"))
        self.check_rule_n(
            before,
            after,
            rmap,
            drain_sources(DRAIN_SOURCE_AFTER),
            [],
            ["edits[2]: listed but G5-58.guards is unchanged"],
        )

    def test_renamed_net_mutant_comparer_consulted(self) -> None:
        """Tie 2 (DQ-10): the comparer gets both mutants and decides."""
        before = nets_text(DRAIN_RETIRED, drain_net())
        after = nets_text(DRAIN_RETIRED, drain_net(drain_reanchored("admStream 0 holds after a drain")))
        want_before = DRAIN_SOURCE_BEFORE.replace("admStream = 0", "admStream = 1", 1)
        want_after = DRAIN_SOURCE_AFTER.replace("admitStream = 0", "admitStream = 1", 1)
        refusal = (
            "net G5-58: the mutant does not type-check at before; "
            "prove it by nets-anchors and list it for the reviewers"
        )
        cases = (
            ("same", "", [], [], []),
            (
                "not the same",
                "state.admitStream",
                [],
                ["net G5-58: the after mutant is not the before mutant renamed (state.admitStream)"],
                [],
            ),
            ("refused", "", [refusal], [], [refusal]),
        )
        for name, difference, refused_lines, want_differ, want_refused in cases:
            with self.subTest(name):
                comparer = RecordingComparer(difference, refused_lines)
                differ, refused = rename_nets.compare_rule_n(
                    before, after, adm_stream_map(*drain_edits()), drain_sources(DRAIN_SOURCE_AFTER), comparer
                )
                self.assertEqual(
                    comparer.consulted, [("G5-58", {DRAIN_SOURCE_PATH: want_before}, {DRAIN_SOURCE_PATH: want_after})]
                )
                self.assertEqual((differ, refused), (want_differ, want_refused))


# The Python world of tie 2 (§3.8, DQ-10): gate/plan/drain.py's pending renamed to waiting; its net plants into drain.
PY_PATH = "gate/plan/drain.py"
PY_SOURCE_BEFORE = (
    "def pending(items):\n    return [item for item in items if item]\n\n\n"
    "def drain(items):\n    return pending(items)\n\n\n"
    "def settle(items):\n    return [pending for pending in items]\n"
)
PY_SOURCE_AFTER = PY_SOURCE_BEFORE.replace("def pending", "def waiting").replace("return pending(", "return waiting(")


def py_map(*edits: LawEdit) -> RenameMap:
    entry = rename_map.PyRename("gate.plan.drain", "pending", rename_map.parse_object_path("pending"), "waiting")
    return RenameMap(schema=1, commit="", py=(entry,), edits=tuple(edits))


def py_net(find: str, replace: str, reanchored: bool) -> str:
    fields = {
        "id": "G5-9",
        "from": "docs/sprints/x.json#0",
        "file": PY_PATH,
        "find": find,
        "replace": replace,
        "py": "gate.plan.tests.test_drain.DrainTest.test_drain",
        "timeout": "60s",
        "expect": "caught",
        "guards": "drain takes every pending item",
    }
    text = "{" + ", ".join(json.dumps(key) + ": " + json.dumps(value) for key, value in fields.items())
    return text + (', "reanchored": true}' if reanchored else "}")


def py_edit(field: str, from_: str, to: str) -> LawEdit:
    return LawEdit(rename_nets.NETS_FILE, from_, to, net="G5-9", field=field, has_net=True, has_field=True)


def py_compare(
    before_net: str,
    after_net: str,
    rmap: RenameMap,
    compare_python: rename_nets.PythonCompare = renamecheck.compare_mutant_sides,
) -> tuple[list[str], list[str]]:
    sources = NetsSources(before={PY_PATH: PY_SOURCE_BEFORE}, after={PY_PATH: PY_SOURCE_AFTER})
    mutants = rename_nets.python_mutants(rmap, {PY_PATH: PY_SOURCE_BEFORE}, {PY_PATH: PY_SOURCE_AFTER}, compare_python)
    return rename_nets.compare_rule_n(nets_text("[]", before_net), nets_text("[]", after_net), rmap, sources, mutants)


def refusing_python_compare(
    before: dict[str, str], after: dict[str, str], rmap: RenameMap, changed: frozenset[str]
) -> tuple[tuple[str, ...], tuple[str, ...]]:
    """A tie-2 core that refuses with two lines (and a difference the refusals outrank)."""
    return ("first inner refusal", "second inner refusal"), ("a difference",)


# The header-context world (F-NETS): internal/plan/registry.go declares Registry, renamed to Catalog; the net plants
# into Build's body, so git writes Build's line as its hunk header's context and the rename changes only that.
REGISTRY_PATH = "internal/plan/registry.go"
REGISTRY_SOURCE_BEFORE = (
    "package plan\n\ntype Registry struct{}\n\nfunc (r *Registry) Build(n int) int {\n\tn = n + 1\n\treturn n\n}\n"
)
REGISTRY_SOURCE_AFTER = (
    "package plan\n\ntype Catalog struct{}\n\nfunc (r *Catalog) Build(n int) int {\n\tn = n + 1\n\treturn n\n}\n"
)
REGISTRY_PATCH_HEAD = "--- a/internal/plan/registry.go\n+++ b/internal/plan/registry.go\n"
REGISTRY_PATCH_BODY = "-\tn = n + 1\n+\tn = n + 2\n"


def registry_patch(context: str) -> str:
    """The net's one-hunk patch on Build's body, its header carrying context after the closing @@."""
    return REGISTRY_PATCH_HEAD + "@@ -6,1 +6,1 @@" + context + "\n" + REGISTRY_PATCH_BODY


def registry_map(*edits: LawEdit) -> RenameMap:
    """The type Registry renamed to Catalog, with the given edits."""
    entry = GoRename(
        "github.com/vorsar/cep/internal/plan", "Registry", rename_map.parse_object_path("Registry"), "Catalog"
    )
    return RenameMap(schema=1, commit="", go=(entry,), edits=tuple(edits))


def registry_compare(after_context: str, rmap: RenameMap) -> tuple[list[str], list[str]]:
    before = nets_text(DRAIN_RETIRED, patch_net(registry_patch(" func (r *Registry) Build(n int) int {"), False))
    after = nets_text(DRAIN_RETIRED, patch_net(registry_patch(after_context), True))
    sources = NetsSources(before={REGISTRY_PATH: REGISTRY_SOURCE_BEFORE}, after={REGISTRY_PATH: REGISTRY_SOURCE_AFTER})
    return rename_nets.compare_rule_n(before, after, rmap, sources, same_mutants_renamed)


class HunkHeaderContextTest(unittest.TestCase):
    """F-NETS: a patch's token text keeps each hunk header's context and joins its parts with a newline."""

    def test_header_context_rename_is_equal(self) -> None:
        rmap = registry_map(nets_edit("patch", "func (r *Registry) Build(", "func (r *Catalog) Build("))
        self.assertEqual(registry_compare(" func (r *Catalog) Build(n int) int {", rmap), ([], []))

    def test_header_context_edit_not_a_pair_is_refused(self) -> None:
        rmap = registry_map(nets_edit("patch", "func (r *Registry) Build(", "func (r *Registry) Make("))
        self.assertEqual(
            registry_compare(" func (r *Registry) Make(n int) int {", rmap),
            (
                [],
                [
                    'edits[0]: "func (r *Registry) Build(" → "func (r *Registry) Make(" is not a rename under this '
                    "map (Build → Make is not a pair of the map)"
                ],
            ),
        )

    def test_token_text_joins_parts_with_a_newline(self) -> None:
        """The frame, then each hunk's header context, old block and new block, one newline between each two; the
        frame's last line here has no newline and the second hunk's blocks start with a word."""
        patch = (
            "--- a/f.go\n+++ b/f.go\n@@ -8,1 +8,1 @@ func drain(s *state) {\n-\tx = 0\n+\tx = 1\n"
            "@@ -20 +20 @@\n-old\n+new\n\\ No newline at end of file"
        )
        want = (
            "--- a/f.go\n+++ b/f.go\n\\ No newline at end of file"
            "\n func drain(s *state) {\n\tx = 0\n\n\tx = 1\n"
            "\n\nold\n\nnew\n"
        )
        self.assertEqual(rename_nets._patch_token_text(patch), want)

    def test_token_text_leaves_header_numbers_out(self) -> None:
        text = rename_nets._patch_token_text("@@ -111,7 +112,9 @@ def build(self):\n-a\n+b\n")
        self.assertEqual(text, "\n def build(self):\na\n\nb\n")
        for number in ("111", "7", "112", "9"):
            self.assertNotIn(number, text)


class PythonMutantsTest(unittest.TestCase):
    """Tie 2 on renamecheck's own core, for a net whose file is Python."""

    def test_net_mutant_renamed_is_equal(self) -> None:
        before = py_net("    return pending(items)\n", "    return pending(items[1:])\n", False)
        after = py_net("    return waiting(items)\n", "    return waiting(items[1:])\n", True)
        rmap = py_map(py_edit("find", "pending", "waiting"), py_edit("replace", "pending", "waiting"))
        self.assertEqual(py_compare(before, after, rmap), ([], []))

    def test_net_mutant_onto_same_spelled_object_is_unequal(self) -> None:
        """G5-1's shape: the replace renames by spelling a comprehension variable that is not the mapped function."""
        find = "    return [pending for pending in items]\n"
        before = py_net(find, "    return [pending for pending in items[1:]]\n", False)
        after = py_net(find, "    return [waiting for waiting in items[1:]]\n", True)
        rmap = py_map(py_edit("replace", "pending for pending", "waiting for waiting"))
        differ, refused = py_compare(before, after, rmap)
        self.assertEqual(refused, [])
        self.assertEqual(len(differ), 1, differ)
        self.assertTrue(
            differ[0].startswith("net G5-9: the after mutant is not the before mutant renamed (gate.plan.drain: "),
            differ,
        )

    def test_net_mutant_with_a_nets_kept_entry_is_equal(self) -> None:
        """The mutant sides hold only Python files, so the leftover scan is not tie 2's: a nets kept entry (used by
        the commit's own scan) is not refused there as naming no occurrence."""
        before = py_net("    return pending(items)\n", "    return pending(items[1:])\n", False)
        after = py_net("    return waiting(items)\n", "    return waiting(items[1:])\n", True)
        kept = rename_map.KeptString(rename_nets.NETS_FILE, net="G5-9", field="guards", context="every")
        edits = (py_edit("find", "pending", "waiting"), py_edit("replace", "pending", "waiting"))
        rmap = dataclasses.replace(py_map(*edits), kept=(kept,))
        self.assertEqual(py_compare(before, after, rmap), ([], []))

    def test_net_mutant_that_does_not_parse_is_refused(self) -> None:
        before = py_net("    return pending(items)\n", "    return pending(items[1:]\n", False)
        after = py_net("    return waiting(items)\n", "    return waiting(items[1:]\n", True)
        rmap = py_map(py_edit("find", "pending", "waiting"), py_edit("replace", "pending", "waiting"))
        self.assertEqual(
            py_compare(before, after, rmap),
            (
                [],
                [
                    "net G5-9: the mutant does not parse at before; prove it by nets-anchors and list it for the "
                    "reviewers"
                ],
            ),
        )

    def test_net_mutant_that_does_not_parse_after_is_refused_at_after(self) -> None:
        """The before mutant parses, the after one does not: refused at the after side, the compare not run."""
        mutants = rename_nets.python_mutants(py_map(), {}, {}, refusing_python_compare)
        self.assertEqual(
            mutants("G5-9", {PY_PATH: PY_SOURCE_BEFORE}, {PY_PATH: "def waiting(items:\n"}),
            (
                "",
                [
                    "net G5-9: the mutant does not parse at after; prove it by nets-anchors and list it for the "
                    "reviewers"
                ],
            ),
        )

    def test_net_mutant_compare_refused_names_its_refusal(self) -> None:
        """Both mutants parse, and the compare refuses under the untyped x.old rule (the before mutant reads
        items.pending, a receiver the proof cannot type): the rule's own line under the net's id, not "does not
        parse" (W2's G5-83 and G5-79)."""
        before = py_net("    return pending(items)\n", "    return items.pending(items)\n", False)
        after = py_net("    return waiting(items)\n", "    return items.waiting(items)\n", True)
        rmap = py_map(py_edit("find", "pending", "waiting"), py_edit("replace", "pending", "waiting"))
        self.assertEqual(
            py_compare(before, after, rmap),
            (
                [],
                [
                    "net G5-9: the mutant compare refused: py[0]: gate.plan.drain:pending: x.pending at "
                    "gate/plan/drain.py:6 has a receiver the proof cannot type; it may be this object"
                ],
            ),
        )

    def test_net_mutant_compare_refused_reports_each_line(self) -> None:
        """Every refusal line of the compare, in its order, each under the net's id; a difference beside them is
        not reported."""
        before = py_net("    return pending(items)\n", "    return pending(items[1:])\n", False)
        after = py_net("    return waiting(items)\n", "    return waiting(items[1:])\n", True)
        rmap = py_map(py_edit("find", "pending", "waiting"), py_edit("replace", "pending", "waiting"))
        self.assertEqual(
            py_compare(before, after, rmap, refusing_python_compare),
            (
                [],
                [
                    "net G5-9: the mutant compare refused: first inner refusal",
                    "net G5-9: the mutant compare refused: second inner refusal",
                ],
            ),
        )

    def test_go_net_under_python_map_is_refused(self) -> None:
        mutants = rename_nets.python_mutants(py_map(), {}, {}, renamecheck.compare_mutant_sides)
        self.assertEqual(
            mutants("G5-58", {DRAIN_SOURCE_PATH: DRAIN_SOURCE_BEFORE}, {DRAIN_SOURCE_PATH: DRAIN_SOURCE_AFTER}),
            ("", ["net G5-58: a Go net under a Python map; the Go proof judges it"]),
        )


class PathFormsTest(unittest.TestCase):
    def test_path_forms_not_built_refused(self) -> None:
        """A map moving a file needs the path forms; without them every net is refused, never skipped."""
        move = rename_map.PathMove("gate/plan/drain.py", "gate/plan/settle.py")
        rmap = RenameMap(schema=1, commit="", files=(move,))
        text = nets_text(DRAIN_RETIRED, drain_net())
        sources = NetsSources(before={}, after={}, path_forms=None)
        self.assertEqual(
            rename_nets.compare_rule_n(text, text, rmap, sources, same_mutants_renamed),
            ([], ["net G5-58: the path forms are not built yet"]),
        )

    def test_pkg_takes_bare_package_form(self) -> None:
        """A packages move rewrites a net's bare pkg (the nets schema's repo-relative directory)."""
        move = rename_map.PathMove("internal/plan", "internal/planner")
        rmap = RenameMap(schema=1, commit="", packages=(move,))
        before = nets_text(DRAIN_RETIRED, drain_net({"file": "internal/plan/state.go"}))
        after = nets_text(DRAIN_RETIRED, drain_net({"pkg": "internal/planner"}))
        sources = NetsSources(before={}, after={}, path_forms=lambda value: value)
        differ, refused = rename_nets.compare_rule_n(before, after, rmap, sources, same_mutants_renamed)
        self.assertEqual(refused, [])
        self.assertEqual(differ, ["net G5-58: a mutation field changed and reanchored is not set"])


class CommittedNetsTest(unittest.TestCase):
    def test_committed_nets_equal_to_themselves(self) -> None:
        """The committed gate/nets.json, which the code parses, compares equal to itself under an empty map."""
        root = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
        with open(os.path.join(root, rename_nets.NETS_FILE), "rb") as f:
            data = f.read()
        self.assertIn(b'"nets"', data)
        rmap = RenameMap(schema=1, commit="")
        self.assertEqual(
            rename_nets.compare_rule_n(data, data, rmap, NetsSources(before={}, after={}), same_mutants_renamed),
            ([], []),
        )


if __name__ == "__main__":
    unittest.main()


def wired_verdict(before_net: str, after_net: str, rmap: RenameMap, after_source: str = PY_SOURCE_AFTER):
    """renamecheck's whole compare on a commit renaming pending in gate/plan/drain.py and re-anchoring net G5-9."""
    before = {PY_PATH: PY_SOURCE_BEFORE, rename_nets.NETS_FILE: nets_text("[]", before_net).decode()}
    after = {PY_PATH: after_source, rename_nets.NETS_FILE: nets_text("[]", after_net).decode()}
    return renamecheck.compare(before, after, rmap, frozenset({PY_PATH, rename_nets.NETS_FILE}))


class RuleNWiredTest(unittest.TestCase):
    """Rule N reached through renamecheck.compare: gate/nets.json is judged, not refused, under a Python map."""

    def test_reanchored_python_net_is_equal(self) -> None:
        before = py_net("    return pending(items)\n", "    return pending(items[1:])\n", False)
        after = py_net("    return waiting(items)\n", "    return waiting(items[1:])\n", True)
        rmap = py_map(py_edit("find", "pending", "waiting"), py_edit("replace", "pending", "waiting"))
        verdict = wired_verdict(before, after, rmap)
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))
        self.assertEqual(verdict.renamed, 1)

    def test_mutant_onto_same_spelled_object_differs(self) -> None:
        find = "    return [pending for pending in items]\n"
        before = py_net(find, "    return [pending for pending in items[1:]]\n", False)
        after = py_net(find, "    return [waiting for waiting in items[1:]]\n", True)
        rmap = py_map(py_edit("replace", "pending for pending", "waiting for waiting"))
        verdict = wired_verdict(before, after, rmap)
        self.assertEqual(verdict.refused, ())
        self.assertEqual(len(verdict.differ), 1, verdict.differ)
        self.assertTrue(
            verdict.differ[0].startswith(
                "net G5-9: the after mutant is not the before mutant renamed (gate.plan.drain: "
            ),
            verdict.differ,
        )

    def test_net_source_not_loaded_is_refused(self) -> None:
        """The after net names a file the after side does not hold: refused before rule N runs (Go's text)."""
        before = py_net("    return pending(items)\n", "    return pending(items[1:])\n", False)
        after = py_net("    return waiting(items)\n", "    return waiting(items[1:])\n", True)
        after = after.replace(json.dumps(PY_PATH), json.dumps("gate/plan/gone.py"))
        rmap = py_map(py_edit("find", "pending", "waiting"), py_edit("replace", "pending", "waiting"))
        verdict = wired_verdict(before, after, rmap)
        self.assertIn("gate/plan/gone.py changed but its bytes were not loaded at the after side", verdict.refused)

    def test_source_line_map_follows_a_moved_block(self) -> None:
        """Two lines inserted above: every kept line moves down two; the line after the last maps too."""
        before = "a\nb\nc\n"
        after = "x\ny\na\nb\nc\n"
        self.assertEqual(rename_nets.source_line_map(before, after), {1: 3, 2: 4, 3: 5, 4: 6})

    def test_source_line_map_renamed_in_place_and_rewrapped(self) -> None:
        """A changed block of equal length maps line by line; of another length, only its first line."""
        self.assertEqual(rename_nets.source_line_map("a\nb\nc\n", "a\nB\nc\n"), {1: 1, 2: 2, 3: 3, 4: 4})
        self.assertEqual(rename_nets.source_line_map("a\nb\nc\n", "a\nb1\nb2\nc\n"), {1: 1, 2: 2, 3: 4, 4: 5})
