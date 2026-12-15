"""The testreach row: test code reads a test or support module only by importing it, and loading one only binds names.

The rule is gate/runner/testreach.py's; the row gives it every listed file at once, since what a name stands for is
read from the other files. Each finding is a failure line `<path>:<line>: <what is wrong>`. A lookup the rule refuses
is allowed where tools/allowlists/testreach.json lists its function, and a listed site that waives nothing is
`tools/allowlists/testreach.json: <site>: waives nothing (an unused target)`.

A file that does not parse (`<path>: does not parse: <msg> (line <n>)`), one that cannot be read (`<path>: cannot be
read: <why>`) and a list that does not load are the whole answer: without them the rest cannot be judged. The lines
are sorted by path and line; GATE_COVERED counts the files read.
"""

import ast
import os
import sys
import warnings

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))))

from gate.runner import rows, testreach


def read_files(listed: list[str]) -> tuple[dict[str, str], list[str]]:
    """(path -> text of each file read, one line per file that cannot be)."""
    texts, faults = {}, []
    for path in listed:
        try:
            texts[path] = rows.read_text(path)
        except OSError as e:
            faults.append(f"{path}: cannot be read: {e.strerror}")
    return texts, faults


def parse_fault(path: str, text: str) -> str:
    """The line for a file that does not parse; "" for one that does."""
    with warnings.catch_warnings():
        warnings.simplefilter("ignore", SyntaxWarning)
        try:
            ast.parse(text, filename=path)
        except SyntaxError as e:
            return f"{path}: does not parse: {e.msg} (line {e.lineno or 0})"
    return ""


def judge(texts: dict[str, str], allowed: str) -> list[str]:
    """The rule's lines over `texts`, `allowed` the text of the list of allowed lookups."""
    try:
        listed = testreach.sites(allowed)
    except ValueError as e:
        return [str(e)]
    try:
        found = testreach.findings(texts)
    except SyntaxError:
        return [fault for path in sorted(texts) if (fault := parse_fault(path, texts[path]))]
    live, unused = testreach.waived(found, listed)
    return [
        *(str(f) for f in live),
        *(f"{testreach.LIST}: {site}: waives nothing (an unused target)" for site in unused),
    ]


def main(argv: list[str]) -> int:
    rows.start()
    texts, faults = read_files(sorted(rows.show(p) for p in rows.read_list(argv[1])))
    allowed, unread = read_files([testreach.LIST])
    faults += unread
    rows.covered(len(texts))
    return rows.finish(faults or judge(texts, allowed[testreach.LIST]))


if __name__ == "__main__":
    sys.exit(main(sys.argv))
