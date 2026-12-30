"""Writes the oracle fixtures that internal/playback/oracle_test.go compares the engine against.

Run from anywhere with the pinned interpreter: python3.15 -I -B -X utf8 gen_oracle.py
It loads docs/language/checks/executor.py by path (playback mode: an instant is finalized only once the watermark
is past it) and writes, next to itself:

- oracle1.jsonl + oracle1.want.json: a fixed-seed corpus over three streams through run_pattern_multi with a spec
  that opens no partials (its one step matches no event type). Want: the stream-late and construct-late lines.
- oracle2.jsonl + oracle2.want.json: the pattern `A, not X for D` (X never occurs) over streams A and B (B is
  filler). Want: the lateness lines and every completion as (line of the walk that emitted it, key, due).
- oracle3.jsonl + oracle3.want.json: `a -> b -> c` on one stream; oracle4.jsonl + oracle4.want.json: `a -> b` over two
  streams with different delays. Want: the lateness lines and, under "every" and "once", the matches in the order they
  fired, each with its key, the times of its first and last event and the lines it caught; and how the started matches
  ended: fired, skipped, expired, or open when their key was purged (purged_open; purged counts the keys).

Before it writes anything it proves the two sequence logs. The reference must agree with small logs worked out by hand.
In each of the four runs some matches must fire, some be skipped, some expire and some be open when their key is purged;
in each log one match of `every` must end exactly at `within`; and with two streams some event must be construct-late.
Last, the reference gets one mistake planted at a time, and each must change some match. If any of this fails, no file
is written and the message names it.

In the sequence logs a key's time to live is as long as `within`, so both can end at the same instant, and the purge
goes first: a match open then counts as open at a purge, not as expired. No check runs this generator: when the
reference changes, run it again by hand and commit what it writes.

Lines are 1-based file lines: the oracle's arrival index i is line i + 1 (one record per line, no blank lines);
the end of input is line len(log) + 1. Comparisons use lines, never Seq: the oracle numbers only buffered events.
Times are int milliseconds since the Unix epoch; the log writes them as RFC 3339 UTC with milliseconds.
"""

from __future__ import annotations

import dataclasses
import datetime
import json
import math
import pathlib
import random
import sys
import types

HERE = pathlib.Path(__file__).resolve().parent
EXECUTOR = HERE.parents[3] / "docs" / "language" / "checks" / "executor.py"

T0 = int(datetime.datetime(2026, 1, 1, 10, 0, 0, tzinfo=datetime.UTC).timestamp() * 1000)


def load_executor(name: str = "cep_oracle_executor", replacements=()):
    """The reference as a module of its own, each (old, new) replaced in its text. A text that is not there exactly
    once is an error: the replacement would plant nothing, or more than it says."""
    source = EXECUTOR.read_text(encoding="utf-8")
    for old, new in replacements:
        found = source.count(old)
        assert found == 1, f"{name}: {found} places in {EXECUTOR.name} read {old!r}, want exactly one"
        source = source.replace(old, new)
    mod = types.ModuleType(name)
    sys.modules[name] = mod  # its dataclasses look the module up by name
    exec(compile(source, str(EXECUTOR), "exec", dont_inherit=True), mod.__dict__)
    return mod


X = load_executor()


def rfc(ms: int) -> str:
    d = datetime.datetime.fromtimestamp(ms / 1000, tz=datetime.UTC)
    return d.strftime("%Y-%m-%dT%H:%M:%S.") + f"{ms % 1000:03d}Z"


def line(stream: str, ts: int, k: str, v: str | None = None, n: int | None = None) -> str:
    """One record: the lateness and absence logs carry a key only, the sequence logs also a value and a line number."""
    attrs = {"ts": rfc(ts), "k": k}
    if v is not None:
        attrs |= {"v": v, "n": n}
    return json.dumps({"stream": stream, "attrs": attrs}, separators=(",", ":"))


def arrivals_of(events):
    return [(s, {"type": s, "ts": ts, "k": k}) for s, ts, k in events]


def sequence_arrivals_of(events):
    return [(s, {"type": s, "ts": ts, "k": k, "v": v, "n": n}) for s, ts, k, v, n in events]


def lateness(spec, events, delays):
    _, sl, cl = X.run_pattern_multi(spec, arrivals_of(events), delays, mode="playback")
    return [i + 1 for i in sl], [i + 1 for i in cl]


def never_spec():
    # One step on a type no event has: no partial ever opens, so only the clock's lateness is observable.
    return X.PatternSpec(steps=[X.Step("n", "NEVER")], within=1000, key=lambda ev: ev["k"])


def absence_spec(d: int):
    return X.PatternSpec(
        steps=[X.Step("a", "A"), X.Step("x", "X", negated=True, bound=d)], within=d, key=lambda ev: ev["k"]
    )


def completions(spec, events, delays):
    """Each match as {at, key, due}: at = the line whose drain emitted it (a prefix replay without the end), or
    len(events) + 1 for the end of input. due = match_end = t_first + D."""
    arr = arrivals_of(events)
    out = []
    seen = 0
    for n in range(1, len(arr) + 1):
        ms, _, _ = X.run_pattern_multi(spec, arr[:n], delays, mode="playback", eos=False)
        for m in ms[seen:]:
            out.append({"at": n, "key": m["key"], "due": int(m["match_end"])})
        seen = len(ms)
    ms, _, _ = X.run_pattern_multi(spec, arr, delays, mode="playback", eos=True)
    for m in ms[seen:]:
        out.append({"at": len(arr) + 1, "key": m["key"], "due": int(m["match_end"])})
    return out


def check_tiny_by_hand():
    """The tiny cases, derived by hand (SEMANTICS §2.1: construct-late iff ts < wm; a deadline fires once
    wm is past it). Streams A and B, d = 0; seconds after 10:00.

    Lateness: L1 A@0 (wm min(0, vfloor 0) = 0; buffered); L2 B@5 (wm 5); L3 A@-2: A's admission 0 > -2 →
    stream-late; L4 A@2: A's admission 0 ≤ 2 (admitted by A), wm 5 > 2 → construct-late.
    Absence, D = 5 s: L1 A@0 k=a; L2 B@5 k=b (wm 5: A@0 released, its completion due 5 is not below 5);
    L3 B@6 k=b (wm 6: B@5 released, then the completion at 5 fires) → one completion (line 3, a, 10:00:05).
    """
    s = 1000
    delays = {"A": 0, "B": 0}
    tiny1 = [("A", T0, "a"), ("B", T0 + 5 * s, "b"), ("A", T0 - 2 * s, "a"), ("A", T0 + 2 * s, "c")]
    assert lateness(never_spec(), tiny1, delays) == ([3], [4]), lateness(never_spec(), tiny1, delays)
    tiny2 = [("A", T0, "a"), ("B", T0 + 5 * s, "b"), ("B", T0 + 6 * s, "b")]
    got = completions(absence_spec(5 * s), tiny2, delays)
    assert got == [{"at": 3, "key": "a", "due": T0 + 5 * s}], got


@dataclasses.dataclass(frozen=True)
class SequenceRule:
    """A sequence and its inputs. The order of `delays` is the declaration order, so at one instant the events of its
    first stream go first."""

    delays: dict[str, int]
    steps: list


def same_value_as_first(ev, caps):
    return ev["v"] == caps["a"]["v"]


# `a -> b -> c` on one stream, b any event and c's value equal to a's. Every event can start a match, extend the open
# ones and end one, so skips and expiries happen among the events of one input. An event that is b often fits c too, and
# b's value often differs from a's: only so can the matches show an event used for two steps, or c compared with b.
THREE_STEPS = SequenceRule(
    delays={"A": 2000},
    steps=[X.Step("a", "A"), X.Step("b", "A"), X.Step("c", "A", same_value_as_first)],
)
# `a = A -> b = B`, b's value equal to a's. B is declared first and has the longer delay: at one instant a B goes before
# an A, whatever their order of arrival, and an A can be too late for the rule while its own stream still admits it.
TWO_STREAMS = SequenceRule(
    delays={"B": 3000, "A": 1000},
    steps=[X.Step("a", "A"), X.Step("b", "B", same_value_as_first)],
)
SEQUENCE_WITHIN_MS = 6000
# Equal to `within`, so that a quiet key is purged, and lives again, several times in one log.
SEQUENCE_TTL_MS = 6000
DATE_GRID_MS = 500

LIMIT_CHECK = 'if ev["ts"] - p.first_ts > spec.within:'
LIMIT_TIMER = "items.append((p.first_ts + self.spec.within, 1,"
AFTER_THE_WINNER = "if q.first_ord > p.last_pos_ord]"
INSTANT_ORDER = 'eng.buffer.append((ev["ts"], (decl[name], stream_seq[name]), ev))'
# Mistakes an engine could make in a sequence, each as the replacements that plant it in the reference's text. The
# generated logs are good only if every one of them changes some match. When a log misses one, change the log or its
# rule, never this list.
FAULTS = {
    "`within` excludes its end": [(LIMIT_CHECK, 'if ev["ts"] - p.first_ts >= spec.within:')],
    "`within` is 1 ms too long": [
        (LIMIT_CHECK, 'if ev["ts"] - p.first_ts > spec.within + 1:'),
        (LIMIT_TIMER, "items.append((p.first_ts + self.spec.within + 1, 1,"),
    ],
    "`within` counts from the last capture": [
        (LIMIT_CHECK, 'if ev["ts"] - p.last_pos_ts > spec.within:'),
        (LIMIT_TIMER, "items.append((p.last_pos_ts + self.spec.within, 1,"),
    ],
    "the ttl ends 1 ms early": [
        ("items.append((self.last_act[k] + self.spec.ttl, 1,", "items.append((self.last_act[k] + self.spec.ttl - 1, 1,")
    ],
    "at one instant, the last declared stream goes first": [
        (INSTANT_ORDER, 'eng.buffer.append((ev["ts"], (-decl[name], stream_seq[name]), ev))')
    ],
    "at one instant, the order of arrival counts": [(INSTANT_ORDER, 'eng.buffer.append((ev["ts"], (0, i), ev))')],
    "at one instant, a stream's last event goes first": [
        (INSTANT_ORDER, 'eng.buffer.append((ev["ts"], (decl[name], -stream_seq[name]), ev))')
    ],
    "the latest start wins": [
        ("completed.sort(key=lambda q: (q.first_ts, q.seq))", "completed.sort(key=lambda q: (-q.first_ts, -q.seq))")
    ],
    "the skip drops only the winner": [(AFTER_THE_WINNER, "if q is not p]")],
    "the skip stops at the winner's start": [(AFTER_THE_WINNER, "if q.first_ord > p.first_ord]")],
    "an event that completes a match also starts one": [("consumed = True", "consumed = False")],
    "a construct-late event is processed": [('if ev["ts"] < wm_c:   # 2.1 construct-late', "if False:   #")],
    "one event fills two steps of a match": [
        (
            "for p in list(ps):\n            if p.pos_idx >= len(self.pos):",
            "for p in [q for q in ps for _ in range(2)]:\n            if p.pos_idx >= len(self.pos):",
        )
    ],
    "a condition reads the capture before it, not the one it names": [
        (
            'if ev["type"] == st.etype and st.pred(ev, p.caps):',
            'if ev["type"] == st.etype and st.pred(ev, dict.fromkeys(p.caps, p.caps[self.pos[p.pos_idx - 1].name])):',
        )
    ],
    "an instant is closed for events when the clock reaches it": [
        ("self.buffer[0][0] < wm or", "self.buffer[0][0] <= wm or")
    ],
}


def count_outcomes(reference):
    """Makes the reference's matcher count how each started match ended. The matcher itself is unchanged: the counts
    are taken around its steps."""

    class CountingEngine(reference._PatternEngine):
        newest = None

        def __init__(self, spec):
            super().__init__(spec)
            self.open_before_event = 0
            self.skipped = 0
            self.expired = 0
            self.purged = 0
            self.purged_open = 0
            CountingEngine.newest = self

        def _process(self, ev, ordk):
            self.open_before_event = len(self.partials.get(self.spec.key(ev), []))
            super()._process(ev, ordk)

        def _emit(self, k, p):
            # The matches this event completed have left the key already; all but the winner are skipped.
            open_now = len(self.partials[k])
            completed = self.open_before_event - open_now
            super()._emit(k, p)
            self.skipped += completed - 1 + open_now - len(self.partials[k])

        def _next_timer(self, upto):
            timer = super()._next_timer(upto)
            if timer is not None:  # the walk acts on every timer it is given
                action, k, _ = timer[6]
                if action == "discard":
                    self.expired += 1
                elif action == "purge":
                    self.purged += 1
                    self.purged_open += len(self.partials.get(k, []))
            return timer

    reference._PatternEngine = CountingEngine
    return reference


COUNTED = count_outcomes(load_executor("cep_oracle_executor_counted"))


def run_sequence(reference, rule: SequenceRule, events, every: bool):
    """The rule over the log, with `every` or with `once`: its matches and counts, the stream-late and the
    construct-late lines. Every match the rule started must have ended in one of the counted ways."""
    spec = X.PatternSpec(
        steps=rule.steps, within=SEQUENCE_WITHIN_MS, key=lambda ev: ev["k"], for_each=every, ttl=SEQUENCE_TTL_MS
    )
    matches, sl, cl = reference.run_pattern_multi(spec, sequence_arrivals_of(events), rule.delays, mode="playback")
    engine = reference._PatternEngine.newest
    run = {
        "matches": [
            {"key": m["key"], "start": m["match_start"], "end": m["match_end"], "lines": [e["n"] for e in m["chain"]]}
            for m in matches
        ],
        "fired": len(matches),
        "skipped": engine.skipped,
        "expired": engine.expired,
        "purged": engine.purged,
        "purged_open": engine.purged_open,
    }
    ended = run["fired"] + run["skipped"] + run["expired"] + run["purged_open"]
    assert engine._spawn == ended, f"{engine._spawn} matches started, {ended} ended: {run | {'matches': '...'}}"
    return run, [i + 1 for i in sl], [i + 1 for i in cl]


def check_sequences_by_hand():
    """One small log per rule, its matches and counts derived by hand from SEMANTICS §2.1, §2.2, §6.3, §6.5 and §9.
    One key; seconds after 10:00; L1 is the first line; L1's match is the one L1 starts.

    THREE_STEPS, delay 2 s.
    L1 x@0, L2 x@1, L3 x@3, L4 y@2: L4 is 1 s behind L3, inside the delay, and goes before it. L2 is b of L1's match and
      cannot be its c too. L4 is not its c, a y; it is b of L2's. L3 ends both: the earlier start fires (L1 L2 L3) and
      the other is skipped, as is L4's match, open and begun before L3. L3 ends a match, so it starts none.
    L5 y@4, L6 x@6, L7 x@7, L8 y@10: L6 is b of L5's match. L7 is not its c, for L5 is a y, though L6 is an x like L7.
      L8 is its c, exactly 6 s after its start: it fires (L5 L6 L8), and L6's and L7's matches are skipped.
    L9 y@7: A's time is 10 s and its delay 2 s, so 7 is stream-late.
    L10 x@11, L11 y@14: L11 is b of L10's match, which expires at 17. The key's last event is at 14, so at 20 the key
      is purged; L11's match, whose limit is 20 too, is still open then, for at one instant the purge goes first.
    With `once`, the match L1 to L3 is the key's only one: L2's and L4's are skipped, and nothing starts after it.

    TWO_STREAMS, delays 3 s for B and 1 s for A. The rule's clock is 3 s behind the latest date of any stream.
    L1 A x@0, L2 A y@1, L3 B x@3: L3 is b of L1's match: it fires (L1 L3) and L2's is skipped.
    L4 A y@5, L5 B y@5: B goes first at one instant, so L5 finds no match open; then L4 starts one.
    L6 B y@11: b of L4's match exactly 6 s after its start: it fires (L4 L6).
    L7 A x@7: A's own time is 5 s, so A admits it; the rule's clock is 8 s, so it is construct-late.
    L8 A x@18: the key's last event is at 11, so it was purged at 17; L8 starts afresh. L9 B x@20 ends it (L8 L9).
    L10 A y@21, L11 A y@22: L10's match expires at 27; at 28 the key is purged with L11's open.
    With `once`, L1's match is the key's only one until the purge at 17; then L8's is the only one until 28.
    """

    def log(*events):
        return [(s, T0 + sec * 1000, "a", v, i + 1) for i, (s, sec, v) in enumerate(events)]

    def match(start, end, *lines):
        return {"key": "a", "start": T0 + start * 1000, "end": T0 + end * 1000, "lines": list(lines)}

    three = log(
        *[("A", 0, "x"), ("A", 1, "x"), ("A", 3, "x"), ("A", 2, "y"), ("A", 4, "y"), ("A", 6, "x")],
        *[("A", 7, "x"), ("A", 10, "y"), ("A", 7, "y"), ("A", 11, "x"), ("A", 14, "y")],
    )
    two = log(
        *[("A", 0, "x"), ("A", 1, "y"), ("B", 3, "x"), ("A", 5, "y"), ("B", 5, "y"), ("B", 11, "y")],
        *[("A", 7, "x"), ("A", 18, "x"), ("B", 20, "x"), ("A", 21, "y"), ("A", 22, "y")],
    )
    for name, rule, events, every, sl, cl, matches, counts in (
        (
            "three steps, every",
            THREE_STEPS,
            three,
            True,
            [9],
            [],
            [match(0, 3, 1, 2, 3), match(4, 10, 5, 6, 8)],
            {"skipped": 4, "expired": 1, "purged": 1, "purged_open": 1},
        ),
        (
            "three steps, once",
            THREE_STEPS,
            three,
            False,
            [9],
            [],
            [match(0, 3, 1, 2, 3)],
            {"skipped": 2, "expired": 0, "purged": 1, "purged_open": 0},
        ),
        (
            "two streams, every",
            TWO_STREAMS,
            two,
            True,
            [],
            [7],
            [match(0, 3, 1, 3), match(5, 11, 4, 6), match(18, 20, 8, 9)],
            {"skipped": 1, "expired": 1, "purged": 2, "purged_open": 1},
        ),
        (
            "two streams, once",
            TWO_STREAMS,
            two,
            False,
            [],
            [7],
            [match(0, 3, 1, 3), match(18, 20, 8, 9)],
            {"skipped": 1, "expired": 0, "purged": 2, "purged_open": 0},
        ),
    ):
        want = ({"matches": matches, "fired": len(matches)} | counts, sl, cl)
        got = run_sequence(COUNTED, rule, events, every)
        assert got == want, f"{name}, by hand:\n got {got}\nwant {want}"


def corpus(seed: int, streams, n: int, keys: str, late_p: float, late_ms: int):
    """n arrivals: a cursor rising by 0–1500 ms; each event jitters behind it by 0–1500 ms, or with probability
    late_p by 0–late_ms ms (so stream-late and construct-late events occur)."""
    rng = random.Random(seed)
    cursor = T0
    out = []
    for _ in range(n):
        cursor += rng.randint(0, 1500)
        jitter = rng.randint(0, late_ms) if rng.random() < late_p else rng.randint(0, 1500)
        out.append((rng.choice(streams), cursor - jitter, rng.choice(keys)))
    return out


def sequence_corpus(seed: int, streams, n: int, keys: str):
    """n arrivals, each up to 1.5 s after the one before and dated up to 1.5 s before it arrives, 15 % of them up to
    10 s before.

    The dates lie on a grid of 500 ms, and one in seven is 1 ms later. On dates free to the millisecond hardly two
    events of a key share an instant and no match ends exactly at `within`, so a rule with a wrong limit or a wrong
    order at one instant would give the same matches."""
    rng = random.Random(seed)
    cursor = T0
    out = []
    for _ in range(n):
        cursor += rng.randint(0, 1500)
        behind = rng.randint(0, 10000) if rng.random() < 0.15 else rng.randint(0, 1500)
        stream = rng.choice(streams)
        ts = (cursor - behind) // DATE_GRID_MS * DATE_GRID_MS + (1 if rng.random() < 1 / 7 else 0)
        out.append((stream, ts, rng.choice(keys), rng.choice("xy")))
    return out


def thin_and_delay(events, stream: str, other: str, by_ms: int):
    """Every second event of `stream` becomes one of `other`; the rest are dated `by_ms` earlier."""
    out = []
    seen = 0
    for s, ts, k, v in events:
        if s == stream:
            seen += 1
            s, ts = (s, ts - by_ms) if seen % 2 == 0 else (other, ts)
        out.append((s, ts, k, v))
    return out


def numbered(events):
    """Each event with the number of its line, so that a match names the very records it caught."""
    return [(*e, i + 1) for i, e in enumerate(events)]


def matches_by_key(run):
    """What a comparison with an engine sees: each key's matches in order, with their times and the lines they caught.
    The order between keys, and the counts, are left out."""
    out = {}
    for m in run["matches"]:
        out.setdefault(m["key"], []).append((m["start"], m["end"], m["lines"]))
    return out


def runs_that_catch_each_fault(fixtures, rules):
    """For each planted fault, the runs in which it changes a match."""
    caught = {}
    for fault, replacements in FAULTS.items():
        faulty = count_outcomes(load_executor(f"cep_oracle_executor: {fault}", replacements))
        caught[fault] = []
        for (name, events, want), rule in zip(fixtures, rules, strict=True):
            for mode in ("every", "once"):
                try:
                    run, _, _ = run_sequence(faulty, rule, events, every=mode == "every")
                except Exception as err:
                    err.add_note(f"{name} {mode}, with a planted fault: {fault}")
                    raise
                if matches_by_key(run) != matches_by_key(want[mode]):
                    caught[fault].append(f"{name} {mode}")
    return caught


def sequence_fixtures():
    """The generated sequence logs and what the reference gives for them, as (name, events, want), once the logs have
    shown that they hold what they are for; and the runs that catch each planted fault."""
    seed3, seed4 = 20261307, 20261231
    ev3 = numbered(sequence_corpus(seed3, ["A"], 400, "ab"))
    ev4 = numbered(thin_and_delay(sequence_corpus(seed4, ["A", "B"], 600, "abc"), "B", "A", 1500))
    logs = [("oracle3", seed3, THREE_STEPS, ev3), ("oracle4", seed4, TWO_STREAMS, ev4)]

    out = []
    for name, seed, rule, events in logs:
        every, sl, cl = run_sequence(COUNTED, rule, events, every=True)
        once, sl_once, cl_once = run_sequence(COUNTED, rule, events, every=False)
        assert (sl, cl) == (sl_once, cl_once), f"{name}: lateness depends on the rule"
        for mode, run in (("every", every), ("once", once)):
            for count in ("fired", "skipped", "expired", "purged_open"):
                assert run[count] > 0, f"{name} {mode}: {count} is 0"
        exact = sum(m["end"] - m["start"] == SEQUENCE_WITHIN_MS for m in every["matches"])
        assert exact > 0, f"{name}: no match ends exactly at `within`"
        # One input is never construct-late in playback: its own clock is the rule's.
        assert (len(cl) > 0) == (len(rule.delays) > 1), f"{name}: {len(cl)} construct-late"
        want = {
            "seed": seed,
            "streams": [{"name": k, "delay": v} for k, v in rule.delays.items()],
            "events": len(events),
            "within": SEQUENCE_WITHIN_MS,
            "ttl": SEQUENCE_TTL_MS,
            "stream_late": sl,
            "construct_late": cl,
            "every": every,
            "once": once,
        }
        out.append((name, events, want))

    caught = runs_that_catch_each_fault(out, [rule for _, _, rule, _ in logs])
    missed = [fault for fault, runs in caught.items() if not runs]
    assert not missed, f"the logs cannot tell the reference from one in which {'; or '.join(missed)}"
    return out, caught


def write(name: str, events, want: dict):
    (HERE / f"{name}.jsonl").write_text("".join(line(*e) + "\n" for e in events), encoding="utf-8")
    (HERE / f"{name}.want.json").write_text(json.dumps(want, indent=1, sort_keys=True) + "\n", encoding="utf-8")


def main():
    check_tiny_by_hand()
    check_sequences_by_hand()
    sequences, caught = sequence_fixtures()  # proven before anything is written

    seed1, delays1 = 20261105, {"A": 2000, "B": 0, "C": 5000}
    ev1 = corpus(seed1, list(delays1), 300, "abcd", 0.2, 12000)
    sl1, cl1 = lateness(never_spec(), ev1, delays1)
    assert sl1 and cl1, "the corpus must exercise both lateness kinds"
    write(
        "oracle1",
        ev1,
        {
            "seed": seed1,
            "streams": [{"name": k, "delay": v} for k, v in delays1.items()],
            "events": len(ev1),
            "stream_late": sl1,
            "construct_late": cl1,
        },
    )

    seed2, delays2, d2 = 20261106, {"A": 1000, "B": 3000}, 5000
    ev2 = corpus(seed2, list(delays2), 200, "abc", 0.15, 10000)
    sl2, cl2 = lateness(absence_spec(d2), ev2, delays2)
    comp = completions(absence_spec(d2), ev2, delays2)
    assert sl2 and cl2 and comp, "the corpus must exercise lateness and completions"
    assert all(c["due"] != math.inf for c in comp)
    write(
        "oracle2",
        ev2,
        {
            "seed": seed2,
            "streams": [{"name": k, "delay": v} for k, v in delays2.items()],
            "events": len(ev2),
            "d": d2,
            "stream_late": sl2,
            "construct_late": cl2,
            "completions": comp,
        },
    )
    print(f"oracle1: {len(ev1)} events, {len(sl1)} stream-late, {len(cl1)} construct-late")
    print(f"oracle2: {len(ev2)} events, {len(sl2)} stream-late, {len(cl2)} construct-late, {len(comp)} completions")

    for name, events, want in sequences:
        write(name, events, want)
        for mode in ("every", "once"):
            counts = ", ".join(f"{v} {k}" for k, v in want[mode].items() if k != "matches")
            print(f"{name} {mode}: {len(events)} events, {len(want['construct_late'])} construct-late, {counts}")
    for fault, runs in caught.items():
        print(f"caught by {', '.join(runs)}: {fault}")


if __name__ == "__main__":
    main()
