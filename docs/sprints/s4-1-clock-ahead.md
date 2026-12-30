# The live clock: three questions before S4.1b

*Decided by the owner on 2026-12-30, each as recommended ([decisions](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 13 to 15), and built in S4.1a: the first in #140, the third in #139. The text below is the question as it was asked. The first question is decision 11 of the same day; the reviews of S4.1a's combined build raised the other two. The reviews of the first one's build raised a fourth, the alert limit, which is decision 20 (#141). The clock's rules are in [SEMANTICS §2.1](../language/SEMANTICS.md) and [ADR-0004](../architecture/adr/ADR-0004-clock-service.md).*

## 1. How far may one record move the clock?

An agent reads a secret at 10:00 and sends it out at 10:04. At 10:01 another record of the same stream arrives, wrongly dated 10:21. Its date moves the stream's clock to 10:21. When the send of 10:04 arrives, on time, it counts as late and is dropped, and **the kill switch stays silent**. This goes on for about 20 minutes.

Since S4.1a a live record dated more than one hour ahead is refused. A record dated less than an hour ahead is still believed.

### The options

`d` is the stream's watermark bound, how late a record may arrive. "Ahead by e" means that a sender's own clock runs e fast.

| | Rule | The send above | Good records lost, one record 50 s / 10 min / 59 min ahead | Price |
|---|---|---|---|---|
| **1** | **A record moves the clock at most to its own arrival time** | alert | **0 / 0 / 0** | alerts of a sender that runs e ahead come up to e later, and its records wait in memory that long |
| 2 | The same, with an allowance of 5 s | alert | 2 / 2 / 2 | the delay is e − 5 s; a record that uses all of `d` can be lost |
| 3 | At most `d` past its arrival | alert | 9 / 9 / 9 | the delay is e − `d`; a record that uses all of `d` can be lost |
| 4 | Refuse a record more than 1 min ahead, not 1 h | alert | 39 / 0 / 0 | every record of a sender 90 s ahead is refused |
| 5 | As today | **lost** | 39 / 589 / 3,529 | none |

*Measured on a small model of one stream: one record a second, each on its way for up to 20 s, and `d` = 20 s.*

### Recommendation: option 1

It gives a guarantee that fits in one sentence, and none of the others does:

> **A record that arrives within `d` of its own time is never late, whatever date any other record carries.**

- **It is the rule the quiet clock already follows** (decision 9): the clock never runs ahead of real time less `d`. One rule for both.
- **The price is small.** Senders with synchronised clocks are milliseconds ahead. For any other, an alert comes later by the sender's own lead, and nothing is lost. The limit of one hour (`Config.MaxAhead`) bounds both the delay and the records held in memory; a deployment can lower it.
- **It is a small change:** a few lines in `internal/clock`, the texts, and the reference. A throw-away version ran with the architecture reviewer's pattern body: 300 random runs, live against replay, gave equal alerts and counters, 1,363 alerts where today's rule gives 414 on the same inputs, many of them dated ahead.

### How it works

For an event dated `ts` that arrives at `arrival`:

1. Late is judged as today: `ts` before the stream's watermark.
2. `reached = min(ts, arrival)`. If `reached` is not greater than the stream's largest so far, the event moves nothing, and the quiet period runs on.
3. Otherwise the watermark becomes `reached − d`, and the quiet period starts again from `arrival`.

What follows from it:

- **Step 2 compares `reached`, not `ts`.** Compared by `ts`, the good records after a wrong one would count as "nothing moved" for 20 minutes; the stream would go quiet, and a source that is always a little late would lose records.
- **The wrong record itself** waits until the clock passes its date, and then goes to its rules. It is not lost, and it does no harm before that.
- **At `Stop`** the engine still runs its clock past the largest date it accepted, so a record dated ahead can make a waiting absence fire at `Stop`. That is so today, and stays.
- **A replay of a recording gives the live result:** a recording holds each record's arrival. A recording made before the change can give other results where it holds a record dated ahead.
- **A hand-written log and an `expect` block do not change:** they have no arrivals, and a record's date stands for it.
- **If the engine's own clock is slow or is set back,** every sender looks ahead by that much, and alerts come later by it. Nothing is lost while it is less than `Config.MaxAhead`, an hour by default; past that, every record is refused and counted. *(Added after the break-it: one case loses records, before this change and after it. A stream that has sent nothing yet runs on the engine's clock alone; if that clock is fast and is then set right, the stream's records are late until real time has caught up.)*

## 2. Sources with coarse timestamps

The architecture review of S4.1a found a cost of decision 1 of 2026-12-30. A source that stamps whole minutes and sends every ten seconds repeats each timestamp six times. A repeat does not keep a stream awake, so with both `d` and `idle after` under a minute, 20 of 60 good records came late in the reviewer's run.

| | Rule | Good | Bad |
|---|---|---|---|
| **A** | **Keep the rule. The texts say that the larger of `d` and `idle after` must be at least the step of the timestamps** (done in S4.1a) | a source stuck on one timestamp cannot hold back an alert | the author must know the source; a wrong choice shows only in the count of late records |
| B | A repeat keeps the stream awake | no setting to think of | a source stuck on one timestamp holds back every absence alert for ever, the fault that decision 1 removed |

**Recommendation: A.** A lost alert that nobody sees is worse than a setting to get right, and the late count shows a wrong setting.

## 3. The clock's tick is off by default

`idle after` needs a tick: with no records coming in, only a tick moves the clock. `Config.TickEvery` is how often it comes, and its default is **no tick at all**. A program that starts the engine with the default settings and deploys "alert if no approval comes within 5 minutes" gets **no alert** when the stream then falls quiet, and nothing says so. The break-it review ran it: after an hour of silence, nothing; with a tick, the alert.

| | Rule | Good | Bad |
|---|---|---|---|
| **A** | **No setting means one tick a second; a negative value turns ticks off** | the default is safe; `MaxAhead` already works this way, 0 being its default | one line a second in a recording |
| B | Refuse to deploy a rule that needs ticks when they are off | nothing happens unseen | the first try of every new user fails, until they set it |
| C | As today, and say it in the documents | no change | a silent miss for whoever does not read them |

**Recommendation: A.**

## What it takes

- **Size:** about 1.25 points (1 for the first question, 0.25 for the third), in S4.1a ([decisions](decisions.md#owner-decisions-2026-12-30--after-the-blind-panel-on-s41s-design), 16).
- **Tests, red first:** the guarantee above, on random records with wrong dates; the kill switch's clock with one record 20 minutes ahead; a sender always ahead loses nothing; a source that lags gives the same clock as before; live equals replay with records dated ahead; a default engine whose stream falls quiet lets a timer fire.
- **Tests that change:** about ten in `internal/clock`, `internal/runtime` and `internal/playback` send records dated ahead of a wall clock that they hold still. They get arrivals that fit their dates.
- **Texts:** SEMANTICS §2.1, SPEC's change log, ADR-0004, one named check in the Python reference, `Config`'s comments.
