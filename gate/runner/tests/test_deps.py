"""The deps rule (ADR-0009 §1; ADR-0001 §1), pure, on fixtures: the allowlist's every fault, the SPDX parts, the five
licence fingerprints, the `go list -m -json` stream, the module graph's nodes, and compare's every failure text in
its order.

Every expected text is written by hand, never from a run of the code.
"""

import json
import unittest
from datetime import date

from gate.runner import allowlists, deps, sprintid
from gate.runner.tests.support_deps import REF, SPRINT, entry, listing

ALLOWLIST = "tools/deps-allowlist.json"
ALLOWED_TEXT = "(allowed: Apache-2.0, MIT, BSD-2-Clause, BSD-3-Clause, ISC)"
GOMODS = ["go.mod", "gate/proofs/go.mod"]
APACHE = "                                 Apache License\n                           Version 2.0, January 2004\n"
MIT = (
    "MIT License\n\nCopyright (c) 2026 a fixture\n\nPermission is hereby granted, free of charge, to any person "
    "obtaining a copy of this software\n"
)
BSD2 = (
    "Redistribution and use in source and binary forms, with or without modification, are permitted provided "
    "that the following conditions are met:\n1. Redistributions of source code must retain the above notice.\n"
)
BSD3 = BSD2 + "3. Neither the name of the holder nor the names of its contributors may be used to endorse or promote\n"
ISC = "ISC License\n\nPermission to use, copy, modify, and/or distribute this software for any purpose\n"
GPL3 = "                    GNU GENERAL PUBLIC LICENSE\n                       Version 3, 29 June 2007\n"
CTX = allowlists.EntryContext(  # every entry's sprint and ref pass; RegisterSprintAndRef holds their faults
    today=date(2026, 11, 12),
    tier="T2",
    order=sprintid.Order((sprintid.Row("S1.1c", False),)),
    current=sprintid.parse("S1.1c-2"),
    issues=frozenset(),
    resolve=lambda ref: "" if ref == REF else f"unresolved {ref}",
)


def allowlist_entry(module: str, version: str = "v1.0.0", license: str = "MIT") -> deps.Entry:
    return deps.Entry(module, version, "runtime", license, "2026-11-11", "a fixture", sprint=SPRINT, ref=REF)


def build_module(path: str, version: str = "v1.0.0", dir: str = "", *, imported: bool = False) -> deps.Module:
    return deps.Module(path, version, dir, imported)


def reader(files: dict[str, str]):
    return lambda dir: files.get(dir)


class LoadAllowlist(unittest.TestCase):
    def test_a_listing_loads_in_file_order(self):
        text = listing(entry("example.com/b"), entry("example.com/a", "v2.0.0", "MIT AND Apache-2.0"))
        self.assertEqual(
            deps.load_allowlist(text),
            (allowlist_entry("example.com/b"), allowlist_entry("example.com/a", "v2.0.0", "MIT AND Apache-2.0")),
        )

    def assertFault(self, text: str, message: str) -> None:
        with self.assertRaises(ValueError) as cm:
            deps.load_allowlist(text)
        self.assertEqual(str(cm.exception), message)

    def test_not_json(self):
        with self.assertRaises(ValueError) as cm:
            deps.load_allowlist("{")
        self.assertTrue(str(cm.exception).startswith(f"{ALLOWLIST}: "), str(cm.exception))

    def test_not_an_object(self):
        self.assertFault("[]", f"{ALLOWLIST}: not an object")

    def test_the_top_level_keys_are_exactly_three(self):
        self.assertFault(
            listing(entry("example.com/a"), note=None),
            f"{ALLOWLIST}: keys ['modules', 'schema'], missing ['note'], unexpected []",
        )
        self.assertFault(
            json.dumps({"schema": 1, "note": "x", "modules": [entry("example.com/a")], "extra": 1}),
            f"{ALLOWLIST}: keys ['extra', 'modules', 'note', 'schema'], missing [], unexpected ['extra']",
        )

    def test_schema_must_be_1(self):
        self.assertFault(listing(entry("example.com/a"), schema=2), f"{ALLOWLIST}: schema 2, not 1")

    def test_note_must_be_a_string(self):
        self.assertFault(
            json.dumps({"schema": 1, "note": 3, "modules": [entry("example.com/a")]}),
            f"{ALLOWLIST}: note is not a string",
        )

    def test_modules_must_be_a_non_empty_list(self):
        self.assertFault(json.dumps({"schema": 1, "note": "x", "modules": {}}), f"{ALLOWLIST}: modules is not a list")
        self.assertFault(listing(), f"{ALLOWLIST}: modules is empty")

    def test_an_entry_must_be_an_object_with_exactly_the_entry_keys(self):
        self.assertFault(
            json.dumps({"schema": 1, "note": "x", "modules": ["a"]}), f"{ALLOWLIST}: modules[0]: not an object"
        )
        short = {k: v for k, v in entry("example.com/a").items() if k != "why"}
        self.assertFault(
            listing(entry("example.com/b"), short),
            f"{ALLOWLIST}: modules[1]: keys ['approved', 'license', 'module', 'ref', 'scope', 'sprint', 'version'], "
            "missing ['why'], unexpected []",
        )
        self.assertFault(
            listing({**entry("example.com/a"), "licence": "MIT"}),
            f"{ALLOWLIST}: modules[0]: keys ['approved', 'licence', 'license', 'module', 'ref', 'scope', 'sprint',"
            " 'version', 'why'], missing [], unexpected ['licence']",
        )

    def test_an_optional_replace_key_is_accepted(self):
        # An entry may approve exactly one replace target.
        entries = deps.load_allowlist(listing({**entry("example.com/a"), "replace": "../a"}))
        self.assertEqual(entries[0].replace, "../a")
        self.assertEqual(deps.load_allowlist(listing(entry("example.com/a")))[0].replace, "")
        self.assertFault(
            listing({**entry("example.com/a"), "replace": ""}), f"{ALLOWLIST}: modules[0]: replace is empty"
        )

    def test_every_field_is_a_non_empty_string(self):
        self.assertFault(
            listing({**entry("example.com/a"), "version": ""}),
            f"{ALLOWLIST}: modules[0]: version is not a non-empty string",
        )
        self.assertFault(
            listing({**entry("example.com/a"), "approved": 20261111}),
            f"{ALLOWLIST}: modules[0]: approved is not a non-empty string",
        )

    def test_modules_are_unique(self):
        self.assertFault(
            listing(entry("example.com/a"), entry("example.com/b"), entry("example.com/a", "v2.0.0")),
            f"{ALLOWLIST}: modules[2]: duplicate module example.com/a",
        )


class SpdxParts(unittest.TestCase):
    def test_one_part(self):
        self.assertEqual(deps.spdx_parts("MIT"), frozenset({"MIT"}))

    def test_and_splits_and_strips(self):
        self.assertEqual(deps.spdx_parts("MIT AND Apache-2.0"), frozenset({"MIT", "Apache-2.0"}))
        self.assertEqual(deps.spdx_parts(" MIT AND  Apache-2.0 "), frozenset({"MIT", "Apache-2.0"}))

    def test_an_empty_part_is_an_error(self):
        for field in ("", "MIT AND ", " AND MIT", "MIT AND  AND ISC"):
            with self.subTest(field=field), self.assertRaises(ValueError) as cm:
                deps.spdx_parts(field)
            self.assertEqual(str(cm.exception), f"license field {field!r}: empty part")


class ClassifyLicense(unittest.TestCase):
    def test_the_five_fingerprints(self):
        for text, tag in (
            (APACHE, "Apache-2.0"),
            (MIT, "MIT"),
            (BSD2, "BSD-2-Clause"),
            (BSD3, "BSD-3-Clause"),
            (ISC, "ISC"),
        ):
            with self.subTest(tag=tag):
                self.assertEqual(deps.classify_license(text), tag)

    def test_case_does_not_matter(self):
        self.assertEqual(deps.classify_license(MIT.upper()), "MIT")
        self.assertEqual(deps.classify_license(APACHE.lower()), "Apache-2.0")

    def test_gpl_and_empty_are_none(self):
        self.assertIsNone(deps.classify_license(GPL3))
        self.assertIsNone(deps.classify_license(""))

    def test_gpl_citing_apache_is_none(self):
        # A GPL text that mentions "the Apache License, Version 2.0" is not Apache-2.0: the negatives come first.
        self.assertIsNone(deps.classify_license(GPL3 + "\nSee also the Apache License, Version 2.0.\n"))
        self.assertIsNone(deps.classify_license("Mozilla Public License\n" + MIT))

    def test_apache_needs_both_phrases(self):
        self.assertIsNone(deps.classify_license("Apache License\n"))
        self.assertIsNone(deps.classify_license("Version 2.0\n"))


class TwoVersionsLine(unittest.TestCase):
    def test_the_two_versions_line_names_the_cure(self):
        self.assertEqual(
            deps.two_versions_line("golang.org/x/mod", "v0.41.0", "v0.42.0"),
            "deps: golang.org/x/mod: go.mod has v0.41.0, gate/proofs/go.mod has v0.42.0;"
            " one version across both modules:"
            " restore the pins in go.mod (see its comment)",
        )

    def test_objects_back_to_back(self):
        text = '{\n\t"Path": "a",\n\t"Main": true\n}\n{\n\t"Path": "b",\n\t"Version": "v1"\n}\n'
        self.assertEqual(deps.decode_json_stream(text), [{"Path": "a", "Main": True}, {"Path": "b", "Version": "v1"}])

    def test_empty_and_blank(self):
        self.assertEqual(deps.decode_json_stream(""), [])
        self.assertEqual(deps.decode_json_stream(" \n"), [])

    def test_trailing_garbage_is_an_error(self):
        with self.assertRaises(ValueError):
            deps.decode_json_stream('{"Path": "a"} x')


class GraphNodes(unittest.TestCase):
    GRAPH = (
        "github.com/vorsar/cep go@1.27.0\n"
        "github.com/vorsar/cep go.uber.org/goleak@v1.3.0\n"
        "github.com/vorsar/cep toolchain@go1.27.3\n"
        "go@1.27.0 toolchain@go1.27.0\n"
        "go.uber.org/goleak@v1.3.0 github.com/kr/pretty@v0.1.0\n"
        "go.uber.org/goleak@v1.3.0 gopkg.in/check.v1@v1.0.0-20180628173108-788fd7840127\n"
    )

    def test_both_ends_the_suffix_cut_go_and_toolchain_and_the_main_module_dropped(self):
        self.assertEqual(
            deps.graph_nodes(self.GRAPH, ["github.com/vorsar/cep"]),
            frozenset({"go.uber.org/goleak", "github.com/kr/pretty", "gopkg.in/check.v1"}),
        )

    def test_empty(self):
        self.assertEqual(deps.graph_nodes("", ["github.com/vorsar/cep"]), frozenset())


class Compare(unittest.TestCase):
    def compare(self, modules, graph, entries, gomods=GOMODS, files=None):
        return deps.compare(modules, frozenset(graph), entries, gomods, reader(files or {}), CTX)

    def test_green(self):
        modules = [build_module("example.com/a", dir="/d/a", imported=True), build_module("example.com/g")]
        entries = [allowlist_entry("example.com/a"), allowlist_entry("example.com/g", license="BSD-3-Clause")]
        self.assertEqual(self.compare(modules, ["example.com/a", "example.com/g"], entries, files={"/d/a": MIT}), [])

    def test_a_third_tracked_go_mod(self):
        self.assertEqual(
            self.compare([], [], [], gomods=["go.mod", "internal/x/go.mod", "gate/proofs/go.mod", "go.mod"]),
            [
                "deps: tracked go.mod files: gate/proofs/go.mod, go.mod, internal/x/go.mod; "
                "ADR-0001 §1 allows two: go.mod, gate/proofs/go.mod"
            ],
        )
        self.assertEqual(
            self.compare([], [], [], gomods=["go.mod"]),
            ["deps: tracked go.mod files: go.mod; ADR-0001 §1 allows two: go.mod, gate/proofs/go.mod"],
        )

    def test_a_module_without_an_entry(self):
        self.assertEqual(
            self.compare([build_module("example.com/planted")], ["example.com/planted"], []),
            [f"deps: example.com/planted v1.0.0 is not in {ALLOWLIST}"],
        )

    def test_a_graph_node_without_an_entry(self):
        self.assertEqual(
            self.compare([], ["golang.org/x/sys"], []),
            [
                f"deps: golang.org/x/sys is in the module graph and not in {ALLOWLIST}",
                "deps: golang.org/x/sys is in the module graph and selected by neither module's build list",
            ],
        )

    def test_a_graph_node_that_is_also_a_module_is_named_once(self):
        self.assertEqual(
            self.compare([build_module("golang.org/x/sys", "v0.49.0")], ["golang.org/x/sys"], []),
            [f"deps: golang.org/x/sys v0.49.0 is not in {ALLOWLIST}"],
        )

    def test_a_stale_entry(self):
        self.assertEqual(
            self.compare([], [], [allowlist_entry("example.com/gone")]),
            ["deps: stale entry example.com/gone: not in the module graph of go.mod or gate/proofs/go.mod"],
        )

    def test_a_graph_only_entry_is_live_by_the_graph_and_red_by_the_guard(self):
        # A node neither build list selects is red; its entry is not stale.
        self.assertEqual(
            self.compare([], ["example.com/g"], [allowlist_entry("example.com/g")]),
            ["deps: example.com/g is in the module graph and selected by neither module's build list"],
        )

    def test_a_version_mismatch(self):
        self.assertEqual(
            self.compare(
                [build_module("example.com/a", "v1.0.0")],
                ["example.com/a"],
                [allowlist_entry("example.com/a", "v1.0.1")],
            ),
            ["deps: example.com/a: the allowlist says v1.0.1, the graph has v1.0.0"],
        )

    def test_a_licence_part_outside_the_allowed_set(self):
        self.assertEqual(
            self.compare(
                [build_module("example.com/a")],
                ["example.com/a"],
                [allowlist_entry("example.com/a", license="GPL-3.0")],
            ),
            [f"deps: example.com/a: license GPL-3.0 is not Apache-2 compatible {ALLOWED_TEXT}"],
        )
        self.assertEqual(
            self.compare(
                [build_module("example.com/a")],
                ["example.com/a"],
                [allowlist_entry("example.com/a", license="MIT AND LGPL-2.1")],
            ),
            [f"deps: example.com/a: license LGPL-2.1 is not Apache-2 compatible {ALLOWED_TEXT}"],
        )

    def test_an_empty_licence_part_is_a_line_not_a_crash(self):
        self.assertEqual(
            self.compare(
                [build_module("example.com/a")],
                ["example.com/a"],
                [allowlist_entry("example.com/a", license="MIT AND ")],
            ),
            ["deps: example.com/a: license field 'MIT AND ': empty part"],
        )

    def test_an_imported_module_with_no_source_on_disk(self):
        self.assertEqual(
            self.compare(
                [build_module("example.com/a", imported=True)], ["example.com/a"], [allowlist_entry("example.com/a")]
            ),
            ["deps: example.com/a: no source on disk; run: go mod download example.com/a"],
        )

    def test_an_imported_module_with_no_licence_file(self):
        self.assertEqual(
            self.compare(
                [build_module("example.com/a", dir="/d/a", imported=True)],
                ["example.com/a"],
                [allowlist_entry("example.com/a")],
            ),
            ["deps: example.com/a: no LICENSE file in /d/a"],
        )

    def test_an_imported_module_with_an_unknown_licence_text(self):
        self.assertEqual(
            self.compare(
                [build_module("example.com/a", dir="/d/a", imported=True)],
                ["example.com/a"],
                [allowlist_entry("example.com/a")],
                files={"/d/a": GPL3},
            ),
            ["deps: example.com/a: unknown licence text in /d/a"],
        )

    def test_a_field_disagreeing_with_the_file(self):
        self.assertEqual(
            self.compare(
                [build_module("example.com/a", dir="/d/a", imported=True)],
                ["example.com/a"],
                [allowlist_entry("example.com/a")],
                files={"/d/a": BSD3},
            ),
            ["deps: example.com/a: license field MIT, file reads BSD-3-Clause"],
        )

    def test_a_compound_field_agrees_when_the_file_reads_one_part(self):
        modules = [build_module("gopkg.in/yaml.v3", "v3.0.1", "/d/yaml", imported=True)]
        entries = [allowlist_entry("gopkg.in/yaml.v3", "v3.0.1", "MIT AND Apache-2.0")]
        self.assertEqual(self.compare(modules, ["gopkg.in/yaml.v3"], entries, files={"/d/yaml": MIT}), [])
        self.assertEqual(self.compare(modules, ["gopkg.in/yaml.v3"], entries, files={"/d/yaml": APACHE}), [])
        self.assertEqual(
            self.compare(modules, ["gopkg.in/yaml.v3"], entries, files={"/d/yaml": ISC}),
            ["deps: gopkg.in/yaml.v3: license field MIT AND Apache-2.0, file reads ISC"],
        )

    def test_a_graph_only_module_is_never_read_from_disk(self):
        modules = [build_module("example.com/g", dir="/d/g")]
        self.assertEqual(
            self.compare(modules, ["example.com/g"], [allowlist_entry("example.com/g")], files={"/d/g": GPL3}), []
        )

    def test_the_failures_come_in_the_designs_order_sorted_within_a_kind(self):
        modules = [
            build_module("example.com/z", imported=True),
            build_module("example.com/b", "v1.0.0", "/d/b", imported=True),
            build_module("example.com/a", dir="/d/a", imported=True),
            build_module("example.com/u"),
        ]
        graph = ["example.com/z", "example.com/b", "example.com/a", "example.com/u", "example.com/n", "example.com/m"]
        entries = [
            allowlist_entry("example.com/z"),
            allowlist_entry("example.com/b", "v1.0.1", "GPL-3.0"),
            allowlist_entry("example.com/a"),
            allowlist_entry("example.com/gone"),
        ]
        self.assertEqual(
            self.compare(modules, graph, entries, gomods=["go.mod"], files={"/d/b": GPL3}),
            [
                "deps: tracked go.mod files: go.mod; ADR-0001 §1 allows two: go.mod, gate/proofs/go.mod",
                f"deps: example.com/u v1.0.0 is not in {ALLOWLIST}",
                f"deps: example.com/m is in the module graph and not in {ALLOWLIST}",
                f"deps: example.com/n is in the module graph and not in {ALLOWLIST}",
                "deps: example.com/m is in the module graph and selected by neither module's build list",
                "deps: example.com/n is in the module graph and selected by neither module's build list",
                "deps: stale entry example.com/gone: not in the module graph of go.mod or gate/proofs/go.mod",
                "deps: example.com/b: the allowlist says v1.0.1, the graph has v1.0.0",
                f"deps: example.com/b: license GPL-3.0 is not Apache-2 compatible {ALLOWED_TEXT}",
                "deps: example.com/a: no LICENSE file in /d/a",
                "deps: example.com/b: unknown licence text in /d/b",
                "deps: example.com/z: no source on disk; run: go mod download example.com/z",
            ],
        )


class ReplaceApproval(unittest.TestCase):
    """A replace directive is red unless the allowlist entry approves exactly its target."""

    compare = Compare.compare  # Compare's call of deps.compare: no licence text read, the two tracked go.mod files

    def module(self, replace: str = "") -> deps.Module:
        return deps.Module("example.com/a", "v1.0.0", "/cache/a", False, replace)

    def entry(self, replace: str = "") -> deps.Entry:
        return deps.Entry("example.com/a", "v1.0.0", "runtime", "MIT", "2026-11-11", "why", replace, SPRINT, REF)

    def test_an_unapproved_replace_is_red(self):
        out = self.compare([self.module("../a")], ["example.com/a"], [self.entry()])
        self.assertEqual(
            out, ["deps: example.com/a: replaced in go.mod by ../a; not approved in tools/deps-allowlist.json"]
        )

    def test_an_approved_replace_passes(self):
        out = self.compare([self.module("../a")], ["example.com/a"], [self.entry("../a")])
        self.assertEqual(out, [])

    def test_an_approval_without_a_replace_is_red(self):
        out = self.compare([self.module()], ["example.com/a"], [self.entry("../a")])
        self.assertEqual(out, ["deps: example.com/a: the allowlist approves a replace by ../a, go.mod has none"])

    def test_a_different_target_is_red(self):
        out = self.compare([self.module("example.com/a v0.9.0")], ["example.com/a"], [self.entry("../a")])
        self.assertEqual(
            out,
            [
                "deps: example.com/a: replaced in go.mod by example.com/a v0.9.0;"
                " not approved in tools/deps-allowlist.json"
            ],
        )


class BuiltMark(unittest.TestCase):
    """The register's optional `"built": false`."""

    def test_built_false_is_accepted(self):
        loaded = deps.load_allowlist(listing({**entry("golang.org/x/net"), "built": False}))
        self.assertEqual([e.module for e in loaded], ["golang.org/x/net"])
        self.assertIs(loaded[0].built, False)

    def test_built_true_is_refused_as_the_default(self):
        with self.assertRaisesRegex(ValueError, r'deps: golang.org/x/net: "built": true is the default: remove it'):
            deps.load_allowlist(listing({**entry("golang.org/x/net"), "built": True}))

    def test_built_of_any_other_value_is_refused(self):
        for bad in ("false", 0, None, [], {}):
            with (
                self.subTest(repr(bad)),
                self.assertRaisesRegex(ValueError, r"deps: golang.org/x/net: built must be false"),
            ):
                deps.load_allowlist(listing({**entry("golang.org/x/net"), "built": bad}))

    def test_a_marked_module_that_a_package_compiles_is_red(self):
        entries = deps.load_allowlist(listing({**entry("golang.org/x/net"), "built": False}))
        modules = [deps.Module("golang.org/x/net", "v1.0.0", "", True)]
        failed = deps.compare(modules, frozenset(), entries, list(deps.GOMODS), lambda d: None, CTX)
        self.assertIn(
            'deps: golang.org/x/net is marked never built, but a package compiles it: remove "built": false', failed
        )


ORDER = sprintid.Order(tuple(sprintid.Row(id, closed) for id, closed in (("S1.1a-1", True), ("S1.1c", False))))


def resolve(ref: str) -> str:
    return "" if ref == REF else f"{ref.split('#')[0]} has no heading #{ref.split('#')[-1]}"


SPRINT_AND_REF_CTX = allowlists.EntryContext(
    today=date(2026, 11, 12),
    tier="T2",
    order=ORDER,
    current=sprintid.parse("S1.1c-2"),
    issues=frozenset(),
    resolve=resolve,
)


def approved_entry(module: str, sprint: str = "S1.1c-1", ref: str = REF) -> deps.Entry:
    return deps.Entry(
        module=module,
        version="v1.0.0",
        scope="runtime",
        license="MIT",
        approved="2026-11-11",
        why="a fixture",
        sprint=sprint,
        ref=ref,
    )


def register_faults(modules, graph, entries):
    return deps.compare(modules, frozenset(graph), entries, list(deps.GOMODS), lambda d: None, SPRINT_AND_REF_CTX)


def entry_json(**over: str) -> dict:
    e = {
        "module": "example.com/a",
        "version": "v1.0.0",
        "scope": "runtime",
        "license": "MIT",
        "approved": "2026-11-11",
        "why": "a fixture",
        "sprint": "S1.1c-1",
        "ref": REF,
    }
    e.update(over)
    return e


class RegisterSprintAndRef(unittest.TestCase):
    """Every register entry carries `sprint` and `ref`, checked by `allowlists.sprint_fault` and `allowlists.ref_fault`
    in the injected context, each fault `deps: <module>: <why>`; a graph node that neither build list selects is red."""

    def test_a_good_entry_passes(self):
        self.assertEqual(
            register_faults(
                [deps.Module("example.com/a", "v1.0.0", "", False)],
                ["example.com/a"],
                [approved_entry("example.com/a")],
            ),
            [],
        )

    def test_a_graph_node_selected_by_neither_build_list_is_red(self):
        self.assertEqual(
            register_faults([], ["example.com/g"], [approved_entry("example.com/g")]),
            ["deps: example.com/g is in the module graph and selected by neither module's build list"],
        )

    def test_a_sprint_after_the_marker_is_red(self):
        self.assertEqual(
            register_faults(
                [deps.Module("example.com/a", "v1.0.0", "", False)],
                ["example.com/a"],
                [approved_entry("example.com/a", sprint="S1.1c-9")],
            ),
            ["deps: example.com/a: sprint S1.1c-9 is after the current sprint S1.1c-2"],
        )

    def test_an_unresolved_ref_is_red(self):
        bad = "docs/sprints/decisions.md#gone"
        self.assertEqual(
            register_faults(
                [deps.Module("example.com/a", "v1.0.0", "", False)],
                ["example.com/a"],
                [approved_entry("example.com/a", ref=bad)],
            ),
            ["deps: example.com/a: docs/sprints/decisions.md has no heading #gone"],
        )

    def test_the_loader_reads_sprint_and_ref(self):
        text = json.dumps({"schema": 1, "note": "n", "modules": [entry_json()]})
        self.assertEqual(deps.load_allowlist(text), (approved_entry("example.com/a"),))

    def test_an_entry_missing_sprint_or_ref_is_refused(self):
        for key in ("sprint", "ref"):
            with self.subTest(key=key):
                e = entry_json()
                del e[key]
                with self.assertRaises(ValueError) as cm:
                    deps.load_allowlist(json.dumps({"schema": 1, "note": "n", "modules": [e]}))
                self.assertIn(f"missing ['{key}']", str(cm.exception))


if __name__ == "__main__":
    unittest.main()
