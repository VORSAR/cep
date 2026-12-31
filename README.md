# Vorsar CEP

[![build](https://github.com/VORSAR/cep/actions/workflows/gate.yml/badge.svg?branch=main)](https://github.com/VORSAR/cep/actions/workflows/gate.yml?query=branch%3Amain)
[![coverage](https://img.shields.io/badge/coverage%20floor-90%25%20per%20package-brightgreen)](docs/development/testing.md)

When an AI agent is attacked or starts behaving badly, it's usually found hours,
days or even weeks later. By then the data has left and the damage is done.
cep is built to catch it while it's happening, so you can stop the agent in
time.

## The gap

Companies now run AI agents at scale, and their guardrails check one request at
a time. That misses attacks made of steps that each look harmless: an agent
reads a sensitive file, then minutes later sends data somewhere nobody
approved. The logs that would show it land in a SIEM, where someone reads them
after the fact. **Nothing watches what agents do as a sequence, live, close
enough to step in.**

cep does. It's an event processing engine written in Go that matches patterns
like "this, then that, within five minutes, and nobody had allowed it" as the
events arrive, so you can respond right away: pause the agent, revoke its
token, or have your gateway block what it does next.

cep is the correlation core of Vorsar's detection and response platform for AI
agents. The engine itself stays general purpose, and it's Apache-2 licensed.
It's also early: [Where it stands](#where-it-stands) says what runs today.

## A worked example: an app nobody registered

**The threat.** Consent phishing. An attacker gets someone in your company to
click "Allow" on an OAuth prompt for an app that looks legitimate but isn't.
From then on the attacker's app can read the tenant's data, and no password was
ever stolen. One thing gives it away early: the app receiving consent isn't one
you've registered.

**The rule.** Every consent grant gets checked against a table of registered
apps. A grant to anything else raises an alert.

```
language cep/0.1;

stream ConsentGrants (tenantId string, appId string optional, grantedBy string,
                      ts timestamp)
  time ts watermark bounded 1 min;

table RegisteredApps (appId string) primary key (appId);

stream ConsentAlerts (tenantId string, appId string, ts timestamp);

rule UnknownAppConsent
  intent 'A consent grant to an app identity not in the registered-apps table.'
  partition by tenantId of ConsentGrants ttl 10 min
  from ConsentGrants[coalesce(appId, 'missing') not in RegisteredApps]
  expect given table RegisteredApps [ {appId: 'crm'} ]
         given ConsentGrants [ {tenantId: 't1', appId: 'crm', grantedBy: 'alice', ts: timestamp '2026-01-01T10:00:00Z'},
                               {tenantId: 't1', appId: 'rogue', grantedBy: 'alice', ts: timestamp '2026-01-01T10:01:00Z'},
                               {tenantId: 't2', appId: 'rogue', grantedBy: 'bob', ts: timestamp '2026-01-01T10:02:00Z'},
                               {tenantId: 't1', appId: 'rogue', grantedBy: 'alice', ts: timestamp '2026-01-01T10:03:00Z'} ]
         then ConsentAlerts [ {tenantId: 't1', appId: 'rogue', ts: timestamp '2026-01-01T10:01:00Z'},
                              {tenantId: 't2', appId: 'rogue', ts: timestamp '2026-01-01T10:02:00Z'} ]
  select tenantId, coalesce(appId, 'missing') as appId
  output first every 5 min
  insert into ConsentAlerts;
```

Reading it line by line:

- `time ts watermark bounded 1 min` means the event's own timestamp is the
  clock, and events may arrive up to a minute out of order.
- `partition by tenantId` gives each tenant its own state. `ttl 10 min` lets cep
  forget a tenant that has gone quiet.
- `coalesce(appId, 'missing') not in RegisteredApps` is the check itself. A
  grant with no app id at all counts as `missing`, which isn't registered
  either, so it alerts too.
- `output first every 5 min` sends at most one alert per tenant every five
  minutes, so a burst of grants doesn't flood whoever is on call.

**What happens.** The `expect` block is a test that lives inside the rule. With
`crm` registered, these four grants come in:

| Time  | Tenant | App   | What cep does                                            |
|-------|--------|-------|----------------------------------------------------------|
| 10:00 | t1     | crm   | Nothing. `crm` is registered.                            |
| 10:01 | t1     | rogue | **Alert** for t1.                                        |
| 10:02 | t2     | rogue | **Alert** for t2. Each tenant has its own limit.         |
| 10:03 | t1     | rogue | Nothing new. t1 already got an alert in the last 5 min.  |

Two alerts come out, and they're exactly the two the test lists. cep runs every
`expect` block when you deploy the file. If the rule ever stops doing what its
tests say, the deploy is refused and the error points at the line that
disagrees.

The same rule, with six tests covering a few more corners, is
[docs/language/examples/07-consent-gate.cep](docs/language/examples/07-consent-gate.cep).
To deploy it and run its tests yourself:

```
go test ./conformance -run TestCorpus/07-consent-gate -v
```

To embed a rule in your own Go program, the shortest working example is
[example_test.go](example_test.go): it loads a rule file, deploys it, sends two
events and prints the alert that comes out.

## Where it's heading: the Agent Kill Switch

The consent check above looks at one event at a time. The rule the first
milestone is built around looks at a sequence. An agent reads something
sensitive. Within five minutes, in the same session, it sends data to a
destination that isn't approved, and nobody has allowed that one send. The
alert carries the time of the send, with both events as evidence. With the
example's settings it comes out about two minutes after that send, because cep
waits that long for records that arrive late; you can shorten the wait. That
first send has already gone out; the point is to stop the ones after the alert.
So the plan is for cep to disable the agent through an IAM webhook and email the
security team.

Whether a send was allowed is a field your gateway sets on the send itself,
`hasSendGrant`: `true` means somebody had allowed exactly that one. So the rule
needs no second stream of approvals, and doesn't wait for one.

```
rule AgentKillSwitch
  partition by agentId of AgentActions ttl 15 min
  from every read = AgentActions[action == 'read' and resource in SensitiveResources]
    -> egress = AgentActions[action == 'send' and sessionId == read.sessionId
                             and (destination is null or destination not in ApprovedDestinations)
                             and hasSendGrant == false]
  within ${kill_window}
  ...
```

The rule runs today; the webhook doesn't exist yet. The file asks for one with
`@sink(type = 'http')`, which isn't available in this release, so cep refuses
the deploy unless you bring a sink of your own, written in Go.

The rule also has to know what is sensitive. The table `SensitiveResources`
starts empty, and without a row in it the rule never fires, and no counter tells
you why. So give the deploy both, the sink and the rows:

```go
app, err := rt.Deploy(ctx, "kill-switch", src,
	cep.WithSink("AgentKillSwitch", yourSink),
	cep.WithTableRows("SensitiveResources", func(w cepio.RowWriter) error {
		w.SetString(w.AttrIndex("resource"), "vault")
		return nil
	}))
```

Here `src` is the text of the rule file, `cepio` is the package
`github.com/vorsar/cep/io`, and each further row is one more function. The rest
of the program is as in [example_test.go](example_test.go).
`ApprovedDestinations` starts empty too: until you fill it, no destination is
approved.

A restart forgets half-finished sequences: if the read came before it and the
send comes after it, there is no alert.

One very busy agent can slow down all the others, because each new event of an
agent is checked against every sequence that agent has open. In a test, one agent
sent 45,000 reads at once. The engine was busy for about 20 seconds, and alerts
of other agents were lost, because their events came through too late. A limit
for this comes before v0.1.0.

A receiver of alerts that hangs can cost alerts too. While your sink waits for
it, the queue of alerts fills up, and then the engine waits as well. If several
sources feed one stream, some of the events that pile up meanwhile can come
through too late for their rule. In a test with 12 sources and a receiver that
hung for five minutes, 556 of 2,460 alerts were lost. So give your sink a timeout
well below the time the stream waits for late records, two minutes in this
example. The webhook that comes with cep will have to solve this before it ships.

The full file is
[docs/language/examples/01-agent-kill-switch.cep](docs/language/examples/01-agent-kill-switch.cep),
with four tests in it. To run them:

```
go test ./conformance -run TestCorpus/01-agent-kill-switch -v
```

## What you get

It runs right next to your agents. To act in milliseconds, the check has to sit where
agent traffic already flows: inside the gateway, sidecar or collector, in the
same process, with no extra hop. You can import cep as a Go library, or run it
as its own small service right beside your agents. Go has stream processors, but we couldn't find a maintained one
that can say "A followed by B within T, and no C", which is why cep exists.

- **Inside your program, or on its own.** Import the library and cep runs in
  your process: deploy rules, push events, get detections back, with no server
  and no network hop. Or run it as a separate deployment: a single small binary
  that takes your rule files and a config file, and fits in a sidecar, a
  container or a plain server. You don't need to write any Go for that. The
  library works today; the standalone binary is coming in the first release.
- **Correct before fast or feature-rich.** Event time, late events and
  out-of-order input are handled on purpose, and replay is deterministic: the
  same input gives the same output, every time. A security engine that gets a
  pattern wrong once doesn't get trusted again.
- **A rule language that reads like SQL.** It follows Siddhi's streaming SQL,
  tidied up, with its known gaps fixed. Anything cep can't run is rejected when
  you deploy it, rather than quietly doing the wrong thing. A mistake in a rule
  comes with its line and column. Something that isn't built yet is named, with
  the rule or stream it's in, but without a position.
- **LLMs are optional.** The plan is to let a model judge the few matches the
  rules have already narrowed down. Everything works without one, and the hot
  path never waits on a model call.

## Where it stands

Early. Phase 1 is under way. The only version so far is a preview,
[v0.1.0-alpha.1](docs/releases/v0.1.0-alpha.1.md).

Working today: the Go library and version 0.1 of the rule language, covering
rules that filter and reshape single events, sequences of events (`->` and
`within`; newer than the preview), table lookups, per-key partitions,
rate-limited output, parameters and built-in `expect` tests. There's also an
in-memory source and sink, and playback mode, which replays recorded events on
a virtual clock.

Not built yet: patterns that wait for something not to happen (`not ... for`) or
take two events in any order (`and`), windows, the standalone binary and CLI, the
HTTP, email and other connectors, the Go rule builder, the detection pack and
anything involving LLMs. The first release spots attacks one agent at a time.
Correlating across a whole fleet of agents comes in a later phase.

The first milestone is the Agent Kill Switch, end to end: detect the pattern,
disable the agent, email the security team, and have all of it running from a
quickstart in under 15 minutes.

The current status is kept in one place:
[the sprint plan's status line](docs/sprints/sprint-plan.md#status).

## Building and testing

You need Go 1.27 (the exact toolchain is pinned in `go.mod`) and a `python3`
of 3.12 or newer, which is only used to start the gate's own pinned tools.

```
go test ./...       # quick run of the Go tests
make check          # build, vet, lint, tests, conformance suite, coverage floor
make strict-gate    # the full gate CI runs
```

The first `make` run downloads the pinned tools it needs. Every package must
keep at least 90% statement coverage or the gate fails; that's what the
coverage badge refers to.

## Docs

[docs/README.md](docs/README.md) is the map. Good places to start are the
[objectives](docs/product/01-objectives.md), the
[roadmap](docs/product/02-roadmap.md) and the
[language spec](docs/language/SPEC.md).

## License

Apache-2.0. See [LICENSE](LICENSE).
