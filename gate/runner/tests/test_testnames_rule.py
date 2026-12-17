"""The naming rule's word list, pinned to the rule: gate/testnames.json matches a sample of every token the rule names
(sprint ids and numbers, review steps, lane and wave words, review ids with a digit, and the review-role and
sprint-shorthand prefixes as whole tokens), of each name the list was widened for and of each word it refuses in a
file's name, and a list that drops a prefix misses its sample.

Every sample and every expected miss was written by hand from the rule, never read from the list it checks.
"""

import json
import os
import unittest
from collections.abc import Sequence

from gate.runner import testnames
from gate.runner.tests import support

WORDS = os.path.join(support.GATE, "testnames.json")
PREFIX = "review-role or sprint-shorthand prefix"
# The rule's review-role and sprint-shorthand prefixes.
PREFIXES = ("bk", "qa", "qb", "pq", "pa", "cv", "cvi", "cn", "pb")
NAMING_RULE_SAMPLES = (
    "s1_1c_7",
    "S3_2b_1",
    "breakit",
    "fix_round",
    "lane_a",
    "wave2",
    "qb3",
    "bk2",
    *(f"{prefix}_world" for prefix in PREFIXES),
    "BkWorld",
    # The names the list was widened for: a sprint's number, a decision id, review ids with a digit, the vsc prefix,
    # the review word.
    "TestSprint4Rows",
    "sprint_4_rows",
    "TestRuleClock_D1_X",
    "TestVSCF1X",
    "test_pr3_case",
    "test_f1_feeds",
    "test_f1b_feeds",
    "TestF3Holds",
    "test_r2_holds",
    "TestH1Holds",
    "vscRule",
    "Fix",
)
# A file's own names, without the suffix: each word refused in a file's name, beside a word that is not.
FILE_NAME_SAMPLES = ("nfa_fix", "nfa_fixes", "test_review", "test_reviews", "nfa_round2", "nfa_round_2")
# What a list without each prefix misses: its own sample, and BkWorld too once bk is gone (bk2 stays a review id).
MISSED_WITHOUT = {prefix: [f"{prefix}_world"] for prefix in PREFIXES} | {"bk": ["bk_world", "BkWorld"]}


def unmatched(rules: Sequence[testnames.Rule]) -> list[str]:
    """The samples no rule of `rules` matches, in the samples' order, the file names' last."""
    missed = [sample for sample in NAMING_RULE_SAMPLES if not testnames.match(rules, sample)]
    return missed + [sample for sample in FILE_NAME_SAMPLES if not testnames.match(rules, sample, "file")]


class WordList(support.GateTest):
    def test_every_token_of_the_naming_rule_is_matched(self) -> None:
        self.assertEqual(unmatched(testnames.load_rules(WORDS)), [])

    def test_a_word_list_without_one_prefix_misses_its_sample(self) -> None:
        with open(WORDS, encoding="utf-8") as f:
            committed = json.load(f)
        rule = next(r for r in committed["rules"] if r["id"] == PREFIX)
        alternatives = rule["pattern"].split("|")
        for prefix in PREFIXES:
            with self.subTest(prefix=prefix):
                self.assertIn(prefix, alternatives)  # the witness: the committed list names it
                rest = [a for a in alternatives if a != prefix]
                rules = [{**r, "pattern": "|".join(rest)} if r is rule else r for r in committed["rules"]]
                path = os.path.join(self.root, f"without-{prefix}.json")
                with open(path, "w", encoding="utf-8") as f:
                    json.dump({**committed, "rules": rules}, f)
                self.assertEqual(unmatched(testnames.load_rules(path)), MISSED_WITHOUT[prefix])


if __name__ == "__main__":
    unittest.main()
