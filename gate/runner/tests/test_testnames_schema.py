"""gate/testtopics.json pinned: the topics a test file may be named for, held to the naming tool's rules.

The file-name rule licenses `<topic>_test.go` and `test_<topic>.py` for each listed word. Each word is a snake_case
run of the tokens gate/runner/testnames.py splits a name into, and no rule of its word list (gate/testnames.json)
reads it as a sprint, review, lane, wave, decision or finding id; each why is one line holding none of those ids and
no date. The count is the approved index's.

Every planted document and every expected fault line below is written by hand from these rules, never read from the
file the pin checks.
"""

import json
import os
import re
import unittest
from collections.abc import Sequence

from gate.runner import testnames
from gate.runner.tests import support

TOPICS = os.path.join(support.GATE, "testtopics.json")
# The number of words in the approved index.
APPROVED_COUNT = 136
# The token form of a word, as the file-name rule reads it.
WORD = re.compile(r"[a-z][a-z0-9]*(?:_[a-z0-9]+)*")
# A dated note; the word list's rules hold the other history ids.
DATE = re.compile(r"\b20\d\d-\d\d-\d\d\b")
# The rule judging a whole name; in a why's prose "fix" and "review" are plain words.
WHOLE_NAME_RULE = "review word alone"
# A why splits into words at anything but the characters testnames.tokens splits on itself.
PROSE_SPLIT = re.compile(r"[^\w.\-]+")


def _unique_keys(pairs: list[tuple[str, object]]) -> dict[str, object]:
    seen: set[str] = set()
    for key, _ in pairs:
        if key in seen:
            raise ValueError(f"the key {key!r} repeats")
        seen.add(key)
    return dict(pairs)


def faults(text: str, rules: Sequence[testnames.Rule]) -> list[str]:
    """The faults of a topics document, in document order; [] for a well-formed one."""
    try:
        data = json.loads(text, object_pairs_hook=_unique_keys)
    except ValueError as e:
        return [f"not a topics document: {e}"]
    if not isinstance(data, dict) or set(data) != {"schema", "topics"}:
        return ["the keys must be exactly schema and topics"]
    found: list[str] = []
    if data["schema"] != 1 or isinstance(data["schema"], bool):
        found.append(f"schema must be 1, not {data['schema']!r}")
    if not isinstance(data["topics"], list):
        return [*found, "topics must be a list"]
    prose_rules = [rule for rule in rules if rule.id != WHOLE_NAME_RULE]
    seen: set[str] = set()
    previous = ""
    for i, entry in enumerate(data["topics"]):
        if not isinstance(entry, dict) or set(entry) != {"word", "why"}:
            found.append(f"topic {i}: the keys must be exactly word and why")
            continue
        word, why = entry["word"], entry["why"]
        if not isinstance(word, str) or not WORD.fullmatch(word) or testnames.tokens(word) != word:
            found.append(f"topic {i}: {word!r} is not a snake_case token run")
            continue
        hits = testnames.match(rules, word, "file")  # the word is a file's name, so the rules for file names hold
        if hits:
            found.append(f"topic {i}: {word} matches the naming rule's {', '.join(hits)}")
        if word in seen:
            found.append(f"topic {i}: {word} is listed twice")
        elif word < previous:
            found.append(f"topic {i}: {word} is out of order after {previous}")
        seen.add(word)
        previous = word
        if not isinstance(why, str) or why != why.strip() or len(why.splitlines()) != 1:
            found.append(f"topic {i} ({word}): why must be one non-empty line")
            continue
        for part in PROSE_SPLIT.split(why):
            hits = testnames.match(prose_rules, part) if part else ()
            if hits:
                found.append(f"topic {i} ({word}): why holds {part} ({', '.join(hits)})")
        found.extend(f"topic {i} ({word}): why holds the date {date}" for date in DATE.findall(why))
    return found


def document(*topics: dict[str, object]) -> str:
    return json.dumps({"schema": 1, "topics": list(topics)})


def topic(word: object, why: object) -> dict[str, object]:
    return {"word": word, "why": why}


LIFECYCLE = topic("lifecycle", "Deploy, Start and Close interleavings")
REAL_CLOCK = topic("real_clock", "a real timer kills the one row capped to time out")
# Each plant breaks one rule of a well-formed document, with the lines it must give.
PLANTS: tuple[tuple[str, str, list[str]], ...] = (
    (
        "a key repeated",
        '{"schema": 1, "topics": [{"word": "a", "word": "b", "why": "c"}]}',
        ["not a topics document: the key 'word' repeats"],
    ),
    (
        "another top-level key",
        json.dumps({"schema": 1, "topics": [], "note": "n"}),
        ["the keys must be exactly schema and topics"],
    ),
    ("schema 2", json.dumps({"schema": 2, "topics": [LIFECYCLE]}), ["schema must be 1, not 2"]),
    ("schema true", json.dumps({"schema": True, "topics": [LIFECYCLE]}), ["schema must be 1, not True"]),
    ("topics not a list", json.dumps({"schema": 1, "topics": {}}), ["topics must be a list"]),
    (
        "a topic with another key",
        json.dumps({"schema": 1, "topics": [{**LIFECYCLE, "lane": "x"}]}),
        ["topic 0: the keys must be exactly word and why"],
    ),
    ("an upper-case word", document(topic("RealClock", "r")), ["topic 0: 'RealClock' is not a snake_case token run"]),
    ("a hyphenated word", document(topic("real-clock", "r")), ["topic 0: 'real-clock' is not a snake_case token run"]),
    (
        "a doubled underscore",
        document(topic("real__clock", "r")),
        ["topic 0: 'real__clock' is not a snake_case token run"],
    ),
    ("a leading digit", document(topic("0day", "r")), ["topic 0: '0day' is not a snake_case token run"]),
    ("a word not a string", document(topic(7, "r")), ["topic 0: 7 is not a snake_case token run"]),
    (
        "a word the naming rule reads as a review step",
        document(topic("breakit", "r")),
        ["topic 0: breakit matches the naming rule's review step"],
    ),
    (
        "a word the naming rule reads as a wave",
        document(topic("wave2", "r")),
        ["topic 0: wave2 matches the naming rule's lane or wave"],
    ),
    (
        "a word the naming rule refuses in a file name",
        document(topic("kinds_review", "r")),
        ["topic 0: kinds_review matches the naming rule's review word in a file name"],
    ),
    ("a word listed twice", document(LIFECYCLE, REAL_CLOCK, LIFECYCLE), ["topic 2: lifecycle is listed twice"]),
    ("a word out of order", document(REAL_CLOCK, LIFECYCLE), ["topic 1: lifecycle is out of order after real_clock"]),
    ("an empty why", document(topic("lifecycle", "")), ["topic 0 (lifecycle): why must be one non-empty line"]),
    ("a blank why", document(topic("lifecycle", "  ")), ["topic 0 (lifecycle): why must be one non-empty line"]),
    (
        "a why padded with a space",
        document(topic("lifecycle", " starts ")),
        ["topic 0 (lifecycle): why must be one non-empty line"],
    ),
    (
        "a why of two lines",
        document(topic("lifecycle", "starts\nstops")),
        ["topic 0 (lifecycle): why must be one non-empty line"],
    ),
    ("a why not a string", document(topic("lifecycle", None)), ["topic 0 (lifecycle): why must be one non-empty line"]),
    (
        "a sprint id in a why",
        document(topic("lifecycle", "the S1.1c-12 rename map")),
        ["topic 0 (lifecycle): why holds S1.1c-12 (sprint id)"],
    ),
    (
        "a finding id in a why",
        document(topic("lifecycle", "kept as G3-164 asked")),
        ["topic 0 (lifecycle): why holds G3-164 (review id with a digit)"],
    ),
    (
        "a decision id in a why",
        document(topic("lifecycle", "the interleavings (D13)")),
        ["topic 0 (lifecycle): why holds D13 (decision id)"],
    ),
    (
        "a lane in a why",
        document(topic("lifecycle", "built by lane_b")),
        ["topic 0 (lifecycle): why holds lane_b (lane or wave)"],
    ),
    (
        "a date in a why",
        document(topic("lifecycle", "decided 2026-12-04")),
        ["topic 0 (lifecycle): why holds the date 2026-12-04"],
    ),
    (
        "two faults in two topics",
        document(topic("breakit", "r"), topic("lifecycle", "W3s only")),
        [
            "topic 0: breakit matches the naming rule's review step",
            "topic 1 (lifecycle): why holds W3s (review id with a digit)",
        ],
    ),
)
# Documents that look near a fault and hold none: the green twins.
CLEAN: tuple[tuple[str, str], ...] = (
    ("two topics in order", document(LIFECYCLE, REAL_CLOCK)),
    ("no topics", document()),
    ("a word with a digit", document(topic("t0", "tier T0 in place"))),
    ("a why with the plain words fix and review", document(topic("fixtext", "each code's fix text, in review order"))),
    ("a why with an error code and a SPEC section", document(topic("expect", "E-DUR-003 and SPEC 6.8, in place"))),
)


def rules() -> tuple[testnames.Rule, ...]:
    return testnames.load_rules(testnames.WORDS)


class TopicsFile(unittest.TestCase):
    def setUp(self) -> None:
        with open(TOPICS, encoding="utf-8") as f:
            self.text = f.read()

    def test_the_topics_file_holds_the_approved_count(self) -> None:
        self.assertEqual(len(json.loads(self.text)["topics"]), APPROVED_COUNT)

    def test_the_topics_file_is_well_formed(self) -> None:
        self.assertTrue(json.loads(self.text)["topics"])  # the witness: there are topics to judge
        self.assertEqual(faults(self.text, rules()), [])


class Faults(unittest.TestCase):
    def test_each_planted_fault_is_named(self) -> None:
        loaded = rules()
        for name, text, expected in PLANTS:
            with self.subTest(plant=name):
                self.assertEqual(faults(text, loaded), expected)

    def test_a_document_near_a_fault_has_none(self) -> None:
        loaded = rules()
        for name, text in CLEAN:
            with self.subTest(document=name):
                self.assertEqual(faults(text, loaded), [])

    def test_the_rule_left_out_for_prose_is_in_the_word_list(self) -> None:
        self.assertIn(WHOLE_NAME_RULE, [rule.id for rule in rules()])


if __name__ == "__main__":
    unittest.main()
