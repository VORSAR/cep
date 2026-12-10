"""The testnames row: no test file, test module or support module is named for a sprint, review, lane, wave,
decision or finding id.

The row lists every `*_test.go`, `test_*.py`, `support.py` and `support_<topic>.py` outside `testdata`, and judges
them with gate/runner/testnames.py and its word list gate/testnames.json. Each hit is a failure line in the tool's
form `<path>:<line>: <kind> <name>: <rule ids>`, in the tool's order (by path, then by line); the tool's count line
is not a failure. A listed file that cannot be opened is a failure line `<path>: cannot be read: <why>`, placed first,
and the other files are judged still. Anything the tool cannot judge (a Python file that does not parse, a file that is
not UTF-8, a word list it refuses) is one failure line, the tool's own message, and nothing is covered: the tool
stops at it, so no file was judged. GATE_COVERED counts the files the tool read.
"""

import os
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))))

from gate.runner import rows, testnames


def main(argv: list[str]) -> int:
    rows.start()
    unreadable: list[str] = []
    readable: list[str] = []
    for path in sorted(rows.show(p) for p in rows.read_list(argv[1])):
        try:
            with open(path, "rb"):
                pass
        except OSError as e:
            unreadable.append(f"{path}: cannot be read: {e.strerror}")
            continue
        readable.append(path)
    try:
        lines, _ = testnames.report(readable, testnames.load_rules(testnames.WORDS))
    except (testnames.Fault, OSError, ValueError) as e:
        rows.covered(0)
        return rows.finish([*unreadable, str(e)])
    rows.covered(len(readable))
    return rows.finish([*unreadable, *lines[:-1]])  # the hits, without the count line


if __name__ == "__main__":
    sys.exit(main(sys.argv))
