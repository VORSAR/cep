"""The Python rename proof's other changed files (S1.1c-12 design note v4 §2.9, §3.8): every path git diff names that
the canonical compare does not read is judged by exactly one row of §2.9's table, with the Go proof's texts
(tools/astequal/others.go). A Python map changes no Go-owned file (one language per map); gate/nets.json goes to rule
N (rename_nets), the law files to rule J (rename_lawfiles); anything else is rule T.
The adapter decodes git's output with replacement, so a changed non-.py path holding U+FFFD on a side is refused,
never compared."""

import dataclasses
import re

from gate.bench import rename_lawfiles, rename_nets, rename_pairing, rename_strings, renamecheck

MAP_DIR = "docs/sprints/s1-1c-12-renames/"
MAP_NAME = re.compile(r"(TG|TP|L[1-6]|X)-[1-9][0-9]*\.json")
NETS_FILE = "gate/nets.json"
LAW_FILES = ("gate/law.json", "gate/registry.json", "tools/importcheck/rules.json")
EXPORTS_GOLDEN = "api/exports.golden"
GO_MODULE_PATH = "github.com/vorsar/cep"
REPLACEMENT_CHARACTER = "\ufffd"

# The kinds of §2.9's table a Python map meets.
THE_MAP = "the map"
COMPARED = "compared"
PYTHON_OWNED = "python-owned"
GO_OWNED = "go-owned"
RULE_N = "N"
RULE_J = "J"
READ_BY_REVIEWERS = "read"
RULE_T = "T"


@dataclasses.dataclass(frozen=True)
class OtherFilesJudgement:
    """The exit-2 lines, the differing lines (exit 1) and the "read by the reviewers" lines of the other files."""

    refused: tuple[str, ...]
    differ: tuple[str, ...]
    read: tuple[str, ...]


def judge_other_files(
    before: dict[str, str], after: dict[str, str], rmap: renamecheck.RenameMap, changed: frozenset[str]
) -> OtherFilesJudgement:
    """Each changed path by the one rule changed_file_rule picks, in path order, after the unpaired added or deleted
    paths (sorted). A path on one side only is judged by its kind's refusal or read line, never compared."""
    paths = sorted(changed)
    map_path = next((p for p in paths if p.startswith(MAP_DIR) and MAP_NAME.fullmatch(p.removeprefix(MAP_DIR))), "")
    refused = unpaired_paths(before, after, rmap, paths, map_path)
    differ: list[str] = []
    read: list[str] = []
    anchor = rename_lawfiles.PathFormsAnchor(GO_MODULE_PATH, frozenset(before))
    for path in paths:
        kind = changed_file_rule(path, map_path)
        if kind != COMPARED and (not_utf8 := not_utf8_refusals(path, before, after)):
            refused += not_utf8
        elif kind == READ_BY_REVIEWERS:
            read.append(f"read by the reviewers: {path}")
        elif kind == PYTHON_OWNED:
            refused.append(f"{path} is Python-owned; no Python test regenerates a file")
        elif kind == GO_OWNED:
            refused.append(f"{path}: a Python map cannot change it")
        elif kind == RULE_N and path in before and path in after:  # one side only: refused by unpaired_paths
            rule_differ, rule_refused = rename_nets.judge_nets(
                before[path].encode(), after[path].encode(), before, after, rmap, GO_MODULE_PATH
            )
            differ += rule_differ
            refused += rule_refused
        elif kind == RULE_J and path in before and path in after:  # one side only: refused by unpaired_paths
            rule_differ, rule_refused = rename_lawfiles.compare_rule_j(
                path, before[path].encode(), after[path].encode(), rmap, anchor
            )
            differ += rule_differ
            refused += rule_refused
        elif kind == RULE_T and path in before and path in after:  # one side only: refused by unpaired_paths
            rule_differ, rule_refused = compare_rule_t(path, before[path], after[path], rmap)
            differ += rule_differ
            refused += rule_refused
    return OtherFilesJudgement(tuple(refused), tuple(differ), tuple(read))


def changed_file_rule(path: str, map_path: str) -> str:
    """The one row of §2.9's table that examines path under a Python map: a .py file is the canonical compare's; a
    golden or testdata file of the gate is Python-owned before any file kind; a Go-owned golden or testdata file,
    api/exports.golden and a .go file belong to a Go map."""
    golden_or_testdata = path.endswith(".golden") or "testdata" in path.split("/")
    if path == map_path:
        return THE_MAP
    if path.endswith(".py"):
        return COMPARED
    if path.startswith("gate/") and golden_or_testdata:
        return PYTHON_OWNED
    if golden_or_testdata or path == EXPORTS_GOLDEN or path.endswith(".go"):
        return GO_OWNED
    if path == NETS_FILE:
        return RULE_N
    if path in LAW_FILES:
        return RULE_J
    if path.endswith(".md"):
        return READ_BY_REVIEWERS
    return RULE_T


def not_utf8_refusals(path: str, before: dict[str, str], after: dict[str, str]) -> list[str]:
    """A refusal for each side whose text of path holds U+FFFD: the adapter decoded it with replacement, so two
    different byte strings may read as one text and the proof cannot compare them (fail closed)."""
    return [
        f"{path}: not UTF-8 at the {side} side; the proof cannot compare it"
        for side, texts in (("before", before), ("after", after))
        if REPLACEMENT_CHARACTER in texts.get(path, "")
    ]


def unpaired_paths(
    before: dict[str, str], after: dict[str, str], rmap: renamecheck.RenameMap, paths: list[str], map_path: str
) -> list[str]:
    """Each changed path on one side only that no files or packages entry pairs (a deleted path by an entry's from, an
    added one by its to); the map itself is excepted. Sorted."""
    refused: list[str] = []
    for path in paths:
        if path == map_path or (path in before) == (path in after):
            continue
        sides = [(move.from_ if path in before else move.to) for move in rmap.files]
        packages = [(move.from_ if path in before else move.to) for move in rmap.packages]
        if path not in sides and not any(path.startswith(p + "/") for p in packages):
            refused.append(f"{path} is added or deleted and no files or packages entry pairs it")
    return sorted(refused)


def compare_rule_t(path: str, before: str, after: str, rmap: renamecheck.RenameMap) -> tuple[list[str], list[str]]:
    """Rule T (§2.9, §2.8 "Other-language files"): after must be before with path's literals entries applied, each
    located by its line or found once, each passing the token rule on the text between its quotes. Returns (the
    first differing after-side line, the exit-2 lines), as others.go's compareRuleT."""
    pairs = rename_pairing.rename_pairs(rmap)
    located: list[tuple[int, int, renamecheck.LiteralEdit]] = []
    refused: list[str] = []
    for i, literal in enumerate(rmap.literals):
        if literal.file != path:
            continue
        offset, refusal = rename_strings.locate_literal(i, literal, before)
        if refusal:
            refused.append(refusal)
            continue
        located.append((offset, i, literal))
        between = rename_strings.between_quotes
        reason, ok = rename_pairing.token_rule(between(literal.from_), between(literal.to), pairs)
        if not ok:
            refused.append(
                f'literals[{i}]: "{literal.from_}" → "{literal.to}" is not a rename under this map ({reason})'
            )
    if refused:
        return [], refused
    if not located and before != after:
        return [], [f"{path} changed and is neither compared nor listed"]
    projected, refusal = _apply_literals(before, located)
    if refusal:
        return [], [refusal]
    line = _first_differing_line(projected, after)
    if line:
        return [f"{path}:{line}: differs from the before side with its literals applied"], []
    return [], []


def _apply_literals(before: str, located: list[tuple[int, int, renamecheck.LiteralEdit]]) -> tuple[str, str]:
    """before with each located literal replaced; two entries on overlapping text are refused."""
    pieces: list[str] = []
    last = 0
    previous = -1
    for offset, i, literal in sorted(located, key=lambda entry: entry[0]):
        if offset < last:
            return "", f'literals[{i}]: "{literal.from_}" overlaps literals[{previous}]'
        pieces += [before[last:offset], literal.to]
        last, previous = offset + len(literal.from_), i
    return "".join(pieces) + before[last:], ""


def _lines_after_newlines(text: str) -> list[str]:
    """text split after each "\\n" only (Go's bytes.SplitAfter), so the last element may be empty."""
    parts = text.split("\n")
    return [part + "\n" for part in parts[:-1]] + [parts[-1]]


def _first_differing_line(projected: str, after: str) -> int:
    """The 1-based after-side line where projected and after first differ; 0 when they are equal."""
    if projected == after:
        return 0
    projected_lines, after_lines = _lines_after_newlines(projected), _lines_after_newlines(after)
    for k in range(min(len(projected_lines), len(after_lines))):
        if projected_lines[k] != after_lines[k]:
            return k + 1
    return min(len(projected_lines), len(after_lines)) + 1
