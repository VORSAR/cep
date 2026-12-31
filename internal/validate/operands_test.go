package validate

import (
	"reflect"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/model"
)

// expectRule is a rule over from with the expect sections sections and a then over Out that matches its select.
func expectRule(from, sections string) string {
	return "rule R intent 'x' from " + from + " expect " + sections + " then Out [ {k: 'a', ts: " + givenTs +
		"} ] select k insert into Out;\n"
}

// TestEachConditionOperandDecides gives each operand of each compound condition in the validator's check functions a
// case where it alone decides the result: each row's findings are the codes, in check's
// sorted order, and msg (when set) is in one of the messages.
func TestEachConditionOperandDecides(t *testing.T) {
	t.Parallel()
	negative := Options{Overrides: map[string]model.Literal{"w": {Kind: model.LitDuration, Ms: -60_000}}}
	cases := []struct {
		name, rules, want, msg string
		not                    string // a text no message may hold
		opts                   Options
	}{
		// partition: the part of a grouped key that is an object (bounds.go's E-PART-008 at the part).
		{name: "a grouped key has an object part", rules: "stream Q (k string, o object, ts timestamp)" + idleTimeClause +
			"rule P intent 'x' partition by (k, o) of Q ttl 1 hour from every a = Q" + patternTail + "a.k insert into Out;\n",
			want: "E-PART-008", msg: "part 2 of the partition key: o of Q is an object"},
		// zeroDurations: skipDur, a negative value, a written zero, an absent slot.
		{name: "within comes from an undeclared param", rules: "rule P intent 'x' partition by k of S ttl 1 hour from every a = S" +
			" within ${nope} after match skip past last late events drop select a.k insert into Out;\n", want: "E-PARAM-001"},
		{name: "an override makes within negative", rules: "param w duration = 5 min;\nrule P intent 'x' partition by k of S ttl 1 hour" +
			" from every a = S within ${w} after match skip past last late events drop select a.k insert into Out;\n",
			want: "E-DUR-003", msg: "negative (-60000 ms)", opts: negative},
		{name: "within is written as zero", rules: "rule P intent 'x' partition by k of S ttl 1 hour from every a = S within 0 ms" +
			" after match skip past last late events drop select a.k insert into Out;\n", want: "E-DUR-003", msg: "is zero"},
		{name: "every duration is positive or left out", rules: "rule P intent 'x' partition by k of S ttl 1 hour from every a = S" +
			patternTail + "a.k insert into Out;\n"},
		// ttl: no partition, a ttl from an undeclared param, a ttl below a bound, a bound from an undeclared param.
		{name: "a rule with no partition limits its output rate", rules: "rule P intent 'x' from S select k output first every 5 min insert into Out;\n"},
		{name: "the ttl comes from an undeclared param", rules: "rule P intent 'x' partition by k of S ttl ${nope} from every a = S" +
			patternTail + "a.k insert into Out;\n", want: "E-PARAM-001"},
		{name: "the ttl is below within", rules: "rule P intent 'x' partition by k of S ttl 1 min from every a = S" +
			patternTail + "a.k insert into Out;\n", want: "E-TTL-002"},
		{name: "the ttl's bound comes from an undeclared param", rules: "rule P intent 'x' partition by k of S ttl 1 min from every a = S" +
			" within ${nope} after match skip past last late events drop select a.k insert into Out;\n", want: "E-PARAM-001"},
		// clauses: batch over a stream with no @source, and over a punctuating one.
		{name: "a batch window reads a stream with no @source", rules: "rule P intent 'x' partition by k of S ttl 1 hour from S window batch()" +
			" emit on batch end late events drop select k insert into Out;\n"},
		{name: "a batch window reads a stream whose source punctuates", rules: "@source(type = 'stdin') stream Q (k string, ts timestamp)" + idleTimeClause +
			"rule P intent 'x' partition by k of Q ttl 1 hour from Q window batch() emit on batch end late events drop" +
			" select k insert into Out;\n"},
		// annotations: no type item, an unknown type (keys unchecked), a known type with an unknown key.
		{name: "an @source has no type", rules: "@source(path = '/x') stream Q (k string, ts timestamp)" + idleTimeClause + plainRuleIntoOut},
		{name: "an @source has an unknown type", rules: "@source(type = 'nope', pth = '/x') stream Q (k string, ts timestamp)" +
			idleTimeClause + plainRuleIntoOut, want: "E-NAME-001", msg: "unknown @source type 'nope'"},
		{name: "an @source has an unknown key", rules: "@source(type = 'http', pth = '/x') stream Q (k string, ts timestamp)" +
			idleTimeClause + plainRuleIntoOut, want: "E-NAME-001", msg: "did you mean path?"},
		// givenRecord: text_invisibles in a table and in a stream; optional attributes given null or left out.
		{name: "a given table row sets text_invisibles", rules: "table TI (k string, text_invisibles bool) primary key (k);\n" +
			expectRule("S[k not in TI]", "given table TI [ {k: 'a', text_invisibles: true} ] given S [ {k: 'a', n: 1, ts: "+
				givenTs+"} ]")},
		{name: "a given table row leaves out text_invisibles", rules: "table TI (k string, text_invisibles bool) primary key (k);\n" +
			expectRule("S[k not in TI]", "given table TI [ {k: 'a'} ] given S [ {k: 'a', n: 1, ts: "+givenTs+"} ]"),
			want: "E-EXP-002", msg: "TI.text_invisibles is required; the block leaves it out"},
		{name: "a given event sets text_invisibles", rules: "stream SI (k string, text_invisibles bool, ts timestamp)" + idleTimeClause +
			expectRule("SI", "given SI [ {k: 'a', text_invisibles: true, ts: "+givenTs+"} ]"),
			want: "E-EXP-002", msg: "SI.text_invisibles is computed by the engine"},
		{name: "a given event sets an optional attribute to null", rules: expectRule("S", "given S [ {k: 'a', n: 1, note: null, ts: "+givenTs+"} ]")},
		{name: "a given event sets an optional time attribute to null", rules: "stream SO (k string, ts timestamp optional)" + idleTimeClause +
			expectRule("SO", "given SO [ {k: 'a', ts: null} ]"), want: "E-TIME-003 E-EXP-002",
			msg: "SO.ts is required; the block gives it null"},
		{name: "a given event leaves out an optional time attribute", rules: "stream SO (k string, ts timestamp optional)" + idleTimeClause +
			expectRule("SO", "given SO [ {k: 'a'} ]"), want: "E-TIME-003 E-EXP-002",
			msg: "SO.ts is required; the block leaves it out"},
		// before: an unknown and a one-column table; count() in a window select; chain() in a pattern select.
		{name: "a filter looks in an unknown table", rules: "rule P intent 'x' from S[k in Nope] select k insert into Out;\n",
			want: "E-NAME-001", msg: "unknown table Nope"},
		{name: "a filter looks in a one-column table", rules: "rule P intent 'x' from S[k in T] select k insert into Out;\n"},
		{name: "a text operator names an unknown table", rules: "rule P intent 'x' from S[k has_any_ci(Nope)] select k insert into Out;\n",
			want: "E-NAME-001", msg: "unknown table Nope"},
		{name: "a window select calls count", rules: "stream W (k string, n int, ts timestamp);\n" +
			"rule P intent 'x' partition by k of S ttl 1 hour from S window batch() emit on batch end late events drop" +
			" select k, count() as n insert into W;\n" + plainRuleIntoOut},
		{name: "a pattern select calls chain", rules: "stream E (k string, e object, ts timestamp);\n" +
			"rule P intent 'x' partition by k of S ttl 1 hour from every a = S" + patternTail + "a.k, chain(a) as e insert into E;\n" +
			plainRuleIntoOut},
		// build: a bare unknown name in a plain rule; a bare name no capture has in a pattern select.
		{name: "a plain select names an unknown attribute", rules: "rule P intent 'x' from S select kk as k insert into Out;\n",
			want: "E-NAME-001", msg: "did you mean k?"},
		{name: "a pattern select names a capture's attribute without the capture", rules: "rule P intent 'x' partition by k of S ttl 1 hour from every a = S" +
			patternTail + "k insert into Out;\n", want: "E-NAME-001",
			msg: "unknown attribute k; a pattern select names a capture's: did you mean a.k?"},
		{name: "a step filter names an attribute its stream lacks", rules: "rule P intent 'x' partition by k of S, k of R ttl 1 hour from every a = S" +
			" -> b = R[n > 1]" + patternTail + "a.k insert into Out;\n", want: "E-NAME-001", msg: "unknown attribute n",
			not: "a pattern select names"},
		{name: "a pattern select names an attribute no capture has", rules: "rule P intent 'x' partition by k of S ttl 1 hour from every a = S" +
			patternTail + "zz as k insert into Out;\n", want: "E-NAME-001", msg: "unknown attribute zz"},
		// nulls: is null over a non-attribute; != and < outside an absence; < inside one; a required attribute.
		{name: "is null tests a coalesce call", rules: "rule P intent 'x' from S[coalesce(note, 'x') is null] select k insert into Out;\n"},
		{name: "is null tests a call named like an attribute", rules: "stream Q (k string, abs int optional, ts timestamp)" +
			idleTimeClause + "rule P intent 'x' from Q[abs(abs) is null or abs != 1] select k insert into Out;\n", want: "E-NULL-002"},
		{name: "a text operator in an absence reads an optional attribute", rules: "rule P intent 'x' partition by k of S, k of R ttl 1 hour from every a = R" +
			" and not S[note has_ci 'x'] for 1 min" + patternTail + "a.k insert into Out;\n", want: "E-NULL-001",
			msg: "text operator has_ci over the optional attribute note inside an absence"},
		{name: "!= outside an absence reads an optional attribute", rules: "rule P intent 'x' from S[note != 'x'] select k insert into Out;\n",
			want: "E-NULL-002"},
		{name: "< outside an absence reads an optional attribute", rules: "rule P intent 'x' from S[note < 'x'] select k insert into Out;\n"},
		{name: "< in an absence reads an optional attribute", rules: "rule P intent 'x' partition by k of S, k of R ttl 1 hour from every a = R" +
			" and not S[note < 'x'] for 1 min" + patternTail + "a.k insert into Out;\n", want: "E-NULL-001"},
		{name: "!= reads a required attribute", rules: "rule P intent 'x' from S[k != 'x'] select k insert into Out;\n"},
		// selects: an aliased attribute; an optional target; aggregating and non-aggregating windows; the ts check's
		// four operands; the sink check's four operands.
		{name: "a select aliases an attribute", rules: "stream O2 (k string, m int, ts timestamp);\n" +
			"rule P intent 'x' from S select k, n as m insert into O2;\n" + plainRuleIntoOut},
		{name: "a select gives a call no alias", rules: "rule P intent 'x' from S select k, abs(n) insert into Out;\n", want: "E-SEL-001",
			msg: "select item 2 binds no attribute of Out"},
		{name: "an optional attribute fills an optional one", rules: "stream O2 (k string, note string optional, ts timestamp);\n" +
			"rule P intent 'x' from S select k, note insert into O2;\n" + plainRuleIntoOut},
		{name: "an optional attribute fills a required one", rules: "stream O2 (k string, note string, ts timestamp);\n" +
			"rule P intent 'x' from S select k, note insert into O2;\n" + plainRuleIntoOut, want: "E-NULL-003"},
		{name: "a batch window selects a value of a single event", rules: "stream W (k string, m int, ts timestamp);\n" +
			"rule P intent 'x' partition by k of S ttl 1 hour from S window batch() emit on batch end late events drop" +
			" select k, n as m insert into W;\n" + plainRuleIntoOut, want: "E-SEL-002"},
		{name: "a sort window selects a value of a single event", rules: "stream W (k string, n int, ts timestamp);\n" +
			"rule P intent 'x' partition by k of S ttl 1 hour from S window sort(3, n, desc) emit on change late events drop" +
			" select k, n insert into W;\n" + plainRuleIntoOut},
		{name: "the target has no ts", rules: "stream N (k string);\nrule P intent 'x' from S select k insert into N;\n" + plainRuleIntoOut},
		{name: "a target with a time clause has a string ts", rules: "stream TT (k string, ts string, at timestamp)" +
			" time at watermark bounded 1 min idle after 1 min;\nrule P intent 'x' from S select k, ts as at insert into TT;\n" +
			plainRuleIntoOut, want: "E-TIME-002"},
		{name: "two rules fill a target with a string ts", rules: "stream B (k string, ts string);\n" +
			"rule A intent 'x' from S select k insert into B;\nrule C intent 'x' from R select k insert into B;\n" + plainRuleIntoOut,
			want: "E-TYPE-001 E-GRAPH-003"},
		{name: "a plain rule feeds an http sink", rules: "@sink(type = 'http', url = 'u') stream H (k string, ts timestamp);\n" +
			"rule P intent 'x' from S select k insert into H;\n" + plainRuleIntoOut},
		{name: "a batch window feeds an http sink", rules: "@sink(type = 'http', url = 'u') stream H (k string, ts timestamp);\n" +
			"rule P intent 'x' partition by k of S ttl 1 hour from S window batch() emit on batch end late events drop" +
			" select k insert into H;\n" + plainRuleIntoOut},
		{name: "a sort window feeds an http sink", rules: "@sink(type = 'http', url = 'u') stream H (k string, ts timestamp);\n" +
			"rule P intent 'x' partition by k of S ttl 1 hour from S window sort(3, n, desc) emit on change late events drop" +
			" select k insert into H;\n" + plainRuleIntoOut, want: "E-SINK-001"},
		// mayBeNull: the engine's flag; the rule's own partition key against another stream's key of the same name.
		// raw() reads the declared attribute, not the engine's flag: declared optional (itself E-TYPE-001), it can be null.
		{name: "raw reads a text_invisibles declared optional", rules: "stream Q (k string, text_invisibles bool optional, ts timestamp)" +
			idleTimeClause + "stream F (k string, f bool, ts timestamp);\n" +
			"rule P intent 'x' from Q select k, raw(text_invisibles) as f insert into F;\n" + plainRuleIntoOut,
			want: "E-TYPE-001 E-NULL-003", msg: "text_invisibles can be null and F.f is not optional"},
		// the flag is never null, whatever its declaration says: no null finding beside the declaration's
		{name: "an absence reads a text_invisibles declared optional", rules: "stream Q (k string, text_invisibles bool optional, ts timestamp)" +
			idleTimeClause + "rule P intent 'x' partition by k of S, k of Q ttl 1 hour from every a = S and not Q[text_invisibles] for 1 min" +
			patternTail + "a.k insert into Out;\n", want: "E-TYPE-001"},
		{name: "a select reads a text_invisibles declared optional", rules: "stream Q (k string, text_invisibles bool optional, ts timestamp)" +
			idleTimeClause + "stream F (k string, f bool, ts timestamp);\n" +
			"rule P intent 'x' from Q select k, text_invisibles as f insert into F;\n" + plainRuleIntoOut, want: "E-TYPE-001"},
		{name: "a select reads a text_invisibles its stream does not declare", rules: "stream F (k string, f bool, ts timestamp);\n" +
			"rule P intent 'x' from S select k, text_invisibles as f insert into F;\n" + plainRuleIntoOut},
		{name: "a select reads a stream's own optional key", rules: "stream A (u string optional, ts timestamp)" + idleTimeClause +
			"stream B (u string optional, v string, ts timestamp)" + idleTimeClause +
			"rule P intent 'x' partition by u of A, v of B ttl 1 hour from every a = A -> b = B" + patternTail +
			"a.u as k insert into Out;\n"},
		{name: "a select reads an optional attribute named like another stream's key", rules: "stream A (u string optional, ts timestamp)" + idleTimeClause +
			"stream B (u string optional, v string, ts timestamp)" + idleTimeClause +
			"rule P intent 'x' partition by u of A, v of B ttl 1 hour from every a = A -> b = B" + patternTail +
			"b.u as k insert into Out;\n", want: "E-NULL-003"},
		// graph: the time clause and the producers, in seven combinations; a derived read.
		{name: "a stream with no time clause has no producer", rules: "stream U (k string);\n" + plainRuleIntoOut, want: "E-TIME-001"},
		{name: "a stream with no time clause has one producer", rules: plainRuleIntoOut},
		{name: "a stream with no time clause has two producers", rules: "stream D (k string, ts timestamp);\n" +
			"rule A intent 'x' from S select k insert into D;\nrule B intent 'x' from R select k insert into D;\n" + plainRuleIntoOut,
			want: "E-GRAPH-003"},
		{name: "a stream with a time clause has no producer", rules: "stream Q (k string, ts timestamp)" + idleTimeClause + plainRuleIntoOut},
		{name: "a stream with a time clause is written and read", rules: "stream Q (k string, ts timestamp)" + idleTimeClause +
			"rule A intent 'x' from S select k insert into Q;\nrule B intent 'x' from Q select k insert into Out;\n",
			want: "E-GRAPH-002"},
		{name: "an @source stream is written and not read", rules: "@source(type = 'stdin') stream Q (k string, ts timestamp)" +
			idleTimeClause + "rule A intent 'x' from S select k insert into Q;\n" + plainRuleIntoOut, want: "E-GRAPH-002"},
		{name: "an @sink stream with a time clause is written and not read", rules: "@sink(type = 'log') stream Q (k string, ts timestamp)" +
			idleTimeClause + "rule A intent 'x' from S select k insert into Q;\n" + plainRuleIntoOut, want: "E-TIME-002"},
		{name: "a rule reads a stream with no time clause and no producer", rules: "stream U (k string);\n" +
			"rule P intent 'x' from U select k insert into Out;\n", want: "E-TIME-001"},
		{name: "two steps of a pattern read a derived stream", rules: "stream D (k string, ts timestamp);\nrule A intent 'x' from S select k insert into D;\n" +
			"rule B intent 'x' partition by k of D ttl 1 hour from every a = D -> b = D" + patternTail + "a.k insert into Out;\n",
			want: "E-GRAPH-004"},
		// idle: a plain rule needs none; a pattern does, with an absence or without, of one step or more, over one stream
		// or two, once per stream; a stream that declares it is accepted, and a written zero is E-DUR-003 alone; two
		// timer rules on one stream.
		{name: "a plain rule reads a stream with no idle after", rules: "stream Q (k string, ts timestamp) time ts watermark bounded 1 min;\n" +
			"rule P intent 'x' from Q select k insert into Out;\n"},
		{name: "a two-step pattern reads a stream with no idle after", rules: "stream Q (k string, ts timestamp) time ts watermark bounded 1 min;\n" +
			"rule P intent 'x' partition by k of Q ttl 1 hour from every a = Q -> b = Q" + patternTail + "a.k insert into Out;\n",
			want: "E-IDLE-001", msg: "Q feeds rule P, which holds timers (a pattern), and declares no `idle after`"},
		{name: "a one-step pattern reads a stream with no idle after", rules: "stream Q (k string, ts timestamp) time ts watermark bounded 1 min;\n" +
			"rule P intent 'x' partition by k of Q ttl 1 hour from every a = Q" + patternTail + "a.k insert into Out;\n",
			want: "E-IDLE-001", msg: "Q feeds rule P, which holds timers (a pattern), and declares no `idle after`"},
		{name: "two patterns read one stream with no idle after", rules: "stream Q (k string, ts timestamp) time ts watermark bounded 1 min;\n" +
			"stream O2 (k string, ts timestamp);\n" +
			"rule P intent 'x' partition by k of Q ttl 1 hour from every a = Q -> b = Q" + patternTail + "a.k insert into Out;\n" +
			"rule V intent 'x' partition by k of Q ttl 1 hour from every a = Q -> b = Q" + patternTail + "a.k insert into O2;\n",
			want: "E-IDLE-001", msg: "Q feeds rule P, which holds timers (a pattern)"},
		{name: "a pattern reads a stream with idle after", rules: "stream Q (k string, ts timestamp)" + idleTimeClause +
			"rule P intent 'x' partition by k of Q ttl 1 hour from every a = Q -> b = Q" + patternTail + "a.k insert into Out;\n"},
		{name: "a pattern reads a stream whose idle after is zero", rules: "stream Q (k string, ts timestamp) time ts watermark bounded 1 min" +
			" idle after 0 ms;\nrule P intent 'x' partition by k of Q ttl 1 hour from every a = Q -> b = Q" + patternTail +
			"a.k insert into Out;\n", want: "E-DUR-003"},
		{name: "a pattern reads two streams, one with no idle after", rules: "stream Q (k string, ts timestamp)" +
			" time ts watermark bounded 1 min;\nrule P intent 'x' partition by k of S, k of Q ttl 1 hour" +
			" from every a = S -> b = Q" + patternTail + "a.k insert into Out;\n", want: "E-IDLE-001",
			msg: "Q feeds rule P, which holds timers (it reads S and Q), and declares no `idle after`"},
		{name: "an absence reads a stream with no idle after", rules: "stream Q (k string, ts timestamp) time ts watermark bounded 1 min;\n" +
			"rule P intent 'x' partition by k of Q ttl 1 hour from every a = Q and not Q[k == 'z'] for 1 min" + patternTail +
			"a.k insert into Out;\n", want: "E-IDLE-001",
			msg: "Q feeds rule P, which holds timers (an absence), and declares no `idle after`"},
		{name: "a sort window reads a stream whose idle after is zero", rules: "stream Q (k string, ts timestamp) time ts watermark bounded 1 min idle after 0 ms;\n" +
			"rule P intent 'x' partition by k of Q ttl 1 hour from Q window sort(3, k, desc) emit on change late events drop" +
			" select k insert into Out;\n", want: "E-DUR-003"},
		{name: "two sort windows read one stream with no idle after", rules: "stream Q (k string, ts timestamp) time ts watermark bounded 1 min;\n" +
			"stream O2 (k string, ts timestamp);\n" +
			"rule W intent 'x' partition by k of Q ttl 1 hour from Q window sort(3, k, desc) emit on change late events drop" +
			" select k insert into Out;\n" +
			"rule V intent 'x' partition by k of Q ttl 1 hour from Q window sort(3, k, desc) emit on change late events drop" +
			" select k insert into O2;\n", want: "E-IDLE-001",
			msg: "Q feeds rule W, which holds timers (a window), and declares no `idle after`"},
		// names: a sort window over an unknown stream is one finding, not a second for its sort attribute.
		{name: "a sort window reads an unknown stream", rules: "rule P intent 'x' partition by k of S ttl 1 hour from Nope" +
			" window sort(3, k, desc) emit on change late events drop select k insert into Out;\n",
			want: "E-NAME-001", msg: "unknown stream Nope"},
		// resolveExpr: a literal that is no param; a text operand that is no param.
		{name: "a filter compares with a number literal", rules: "rule P intent 'x' from S[n > 1] select k insert into Out;\n"},
		{name: "a text operator takes a string literal", rules: "rule P intent 'x' from S[k has_ci 'x'] select k insert into Out;\n"},
		// resolveExpr: a keyword list with two empty items is one finding, at the first.
		{name: "a keyword list has two empty items", rules: "param kw string = 'a,,b,';\n" +
			"rule P intent 'x' from S[k has_any_ci(${kw})] select k insert into Out;\n", want: "E-PARAM-001",
			msg: "${kw} = \"a,,b,\": item 2 of the comma-separated list is empty", not: "item 4"},
		// Statements no other test watched: each row fails if its statement is removed.
		// keyColumn: an optional or object column that is not a key column is no E-TBL-002.
		{name: "a table has an optional and an object column outside its key", rules: "table O (k string, v string optional, o object) primary key (k);\n" +
			plainRuleIntoOut},
		// producersAndReaders: a partition key reads its stream, so a timed stream a rule writes and another keys is a
		// source written (E-GRAPH-002), not a derived stream with a time clause (E-TIME-002).
		{name: "only a partition key reads a written stream with a time clause", rules: "stream Q (k string, ts timestamp)" + idleTimeClause +
			"rule A intent 'x' from S select k insert into Q;\nrule B intent 'x' partition by k of S, k of Q ttl 1 hour" +
			" from every a = S" + patternTail + "a.k insert into Out;\n", want: "E-GRAPH-002",
			msg: "rule A inserts into Q, a source stream"},
		// streamRefs: a partition key naming a derived stream the body does not read is E-GRAPH-004.
		{name: "only a partition key reads a derived stream", rules: "stream D (k string, ts timestamp);\n" +
			"rule A intent 'x' from S select k insert into D;\nrule B intent 'x' partition by k of S, k of D ttl 1 hour" +
			" from every a = S" + patternTail + "a.k insert into Out;\n", want: "E-GRAPH-004",
			msg: "rule B reads D, the output of rule A"},
		// repeatedAttrs, repeatedStreams: the key they report leaves the live keys, so its parts' types are not compared.
		{name: "a grouped key names one attribute twice", rules: "rule P intent 'x' partition by (k, k) of S, (k, m) of R" +
			" ttl 1 hour from every a = S -> b = R" + patternTail + "a.k insert into Out;\n", want: "E-PART-006"},
		{name: "a stream is given two keys", rules: "rule P intent 'x' partition by k of S, n of S, k of R ttl 1 hour" +
			" from every a = S -> b = R" + patternTail + "a.k insert into Out;\n", want: "E-PART-004"},
		// boundSlots: the ttl is a bound slot; ttlBounds: the ttl covers `output first every`.
		{name: "the ttl is written as zero", rules: "rule P intent 'x' partition by k of S ttl 0 ms from every a = S" + patternTail +
			"a.k insert into Out;\n", want: "E-DUR-003", msg: "is zero"},
		{name: "the ttl is below the output's rate-limit interval", rules: "rule P intent 'x' partition by k of S ttl 1 min from every a = S" +
			" within 1 min after match skip past last late events drop select a.k output first every 5 min insert into Out;\n",
			want: "E-TTL-002", msg: "below its rate-limit interval `output first every` 5 min"},
		// lateness: a window's own late-events clause.
		{name: "a window allows late events", rules: "rule P intent 'x' partition by k of S ttl 1 hour from S window" +
			" sort(3, n, desc) emit on change late events allow 0 ms select k insert into Out;\n", want: "E-LATE-002"},
		// givenRecord: a field it reports is not checked further, though its value would be a second finding.
		{name: "a given event sets text_invisibles to a string", rules: "stream SI (k string, text_invisibles bool, ts timestamp)" +
			idleTimeClause + expectRule("SI", "given SI [ {k: 'a', text_invisibles: 'x', ts: "+givenTs+"} ]"),
			want: "E-EXP-002", msg: "SI.text_invisibles is computed by the engine"},
		{name: "a given event writes one field twice, the second time as a string", rules: expectRule("S", "given S [ {k: 'a', n: 1, n: 'x', ts: "+givenTs+"} ]"),
			want: "E-EXP-002", msg: "field n is written twice in one record"},
		// callName: a call's registry name keeps its namespace, so nope:count is unknown, not the aggregate count.
		{name: "a call names a function in an unknown namespace", rules: "rule P intent 'x' from S[nope:count() > 1] select k insert into Out;\n",
			want: "E-NAME-001", msg: "unknown function nope:count", not: "aggregate"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fs := findings(t, "unit.cep", base+c.rules, c.opts)
			codes := make([]string, 0, len(fs))
			msgs := make([]string, 0, len(fs))
			for _, f := range fs {
				codes = append(codes, f.Code)
				msgs = append(msgs, f.Msg)
			}
			if strings.Join(codes, " ") != c.want {
				t.Fatalf("got %v, want [%s]", fs, c.want)
			}
			if c.msg != "" && !strings.Contains(strings.Join(msgs, "\n"), c.msg) {
				t.Fatalf("messages %q lack %q", msgs, c.msg)
			}
			if c.not != "" && strings.Contains(strings.Join(msgs, "\n"), c.not) {
				t.Fatalf("messages %q hold %q", msgs, c.not)
			}
		})
	}
	// idle: a model built in Go has no positions, so `idle after` is known by its value alone.
	// ttl: a model built in Go may carry a ttl with no partition key; with no key there is no ttl to check.
	t.Run("a model built in Go has a ttl and no partition key", func(t *testing.T) {
		t.Parallel()
		app := parse(t, base+"rule P intent 'x' from S select k output first every 5 min insert into Out;\n")
		app.Rules[0].Partition.TTL = model.DurationOrParam{Ms: 60_000}
		if _, diags := Check(app, Options{}); len(diags) != 0 {
			t.Fatalf("got %v, want none", diags)
		}
	})
	t.Run("a model built in Go has no positions", func(t *testing.T) {
		t.Parallel()
		app := parse(t, base+"rule P intent 'x' partition by k of S ttl 1 hour from S window sort(3, n, desc) emit on change"+
			" late events drop select k insert into Out;\n")
		clearPositions(reflect.ValueOf(app).Elem())
		if _, diags := Check(app, Options{}); len(diags) != 0 {
			t.Fatalf("got %v, want none", diags)
		}
	})
	// derivedReads: a rule a name finding poisoned still reads source streams only, so its read of its own output is
	// E-GRAPH-004 at its first read in the body (not at its partition key), and no E-GRAPH-001 (SPEC §3.3).
	t.Run("a rule with an unknown name reads its own output", func(t *testing.T) {
		t.Parallel()
		src := base + "stream X (k string, ts timestamp);\nrule A intent 'x' partition by k of X ttl 1 hour from X window" +
			" sort(3, nope, desc) emit on change late events drop select k insert into X;\n" + plainRuleIntoOut
		want := []string{"E-GRAPH-004@" + posOf(t, src, "from X", 1, 5), "E-NAME-001@" + posOf(t, src, "nope", 1, 0)}
		_, diags := Check(parse(t, src), Options{})
		if got := codesAt(diags); strings.Join(got, " ") != strings.Join(want, " ") {
			t.Fatalf("got %v, want %v\n%v", got, want, diags)
		}
		if msg := "rule A reads X, the output of rule A: v0.1 rules read source streams only"; diags[0].Msg != msg {
			t.Fatalf("message %q, want %q", diags[0].Msg, msg)
		}
	})
	// unexplainedCycle: a cycle through an undeclared stream passes through rules with a name finding (an unknown
	// source, an unknown target), so it is those E-NAME-001 findings alone, never E-GRAPH-001 (SPEC §3.3).
	type findingAt struct {
		code, tok string
	}
	undeclared := []struct {
		name, rules string
		want        []findingAt
	}{
		{name: "one rule reads and writes an undeclared stream", rules: "rule A intent 'x' from X select k insert into X;\n" + plainRuleIntoOut,
			want: []findingAt{{"E-NAME-001", "from X"}, {"E-NAME-001", "into X"}}},
		{name: "two rules form a cycle through undeclared streams", rules: "rule A intent 'x' from X select k insert into Y;\n" +
			"rule B intent 'x' from Y select k insert into X;\n" + plainRuleIntoOut,
			want: []findingAt{{"E-NAME-001", "from X"}, {"E-NAME-001", "into Y"}, {"E-NAME-001", "from Y"}, {"E-NAME-001", "into X"}}},
	}
	for _, u := range undeclared {
		t.Run(u.name, func(t *testing.T) {
			t.Parallel()
			src := base + u.rules
			want := make([]string, 0, len(u.want))
			for _, w := range u.want {
				want = append(want, w.code+"@"+posOf(t, src, w.tok, 1, 5)) // the stream name, after `from ` or `into `
			}
			_, diags := Check(parse(t, src), Options{})
			if got := codesAt(diags); strings.Join(got, " ") != strings.Join(want, " ") {
				t.Fatalf("got %v, want %v\n%v", got, want, diags)
			}
		})
	}
}
